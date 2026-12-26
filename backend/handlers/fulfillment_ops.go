package handlers

// Operasi lanjutan alur picking PBF:
//   - Tolak item oleh checker (hanya item salah yang kembali ke picker)
//   - Batal item oleh Admin (pelanggan mengubah pesanan) + konfirmasi baca picker + scan kembali ke rak
//   - Grup Kirim (gabung invoice pelanggan sama yang belum dikirim)
//   - Data cetak surat jalan / label untuk menu Pengiriman (alurnya di delivery_handler.go)

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ==========================================
// Tolak item (checker)
// ==========================================

// POST /fulfillment/:id/reject-item {sale_item_id, note} — tandai satu item salah (kurang qty / salah batch / rusak).
// Hasil cek item itu dihapus; item lain tidak terpengaruh. Kirim ke picker lewat "Kirim Revisi" (POST /reject).
func (h *SalesHandler) RejectFulfillmentItem(c *gin.Context) {
	h.ffMarkItem(c, true)
}

// DELETE /fulfillment/:id/reject-item/:itemId — batalkan tanda tolak.
func (h *SalesHandler) UnrejectFulfillmentItem(c *gin.Context) {
	h.ffMarkItem(c, false)
}

func (h *SalesHandler) ffMarkItem(c *gin.Context, reject bool) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		SaleItemID uuid.UUID `json:"sale_item_id"`
		Note       string    `json:"note"`
	}
	if reject {
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Note) == "" {
			utils.SendError(c, http.StatusBadRequest, "Pilih item dan tulis catatan (mis. kurang 2 pcs / salah batch)", nil)
			return
		}
	} else if req.SaleItemID, err = uuid.Parse(c.Param("itemId")); err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID item tidak valid", nil)
		return
	}
	if !ffCanStage(c, "CHECK") {
		utils.SendError(c, http.StatusForbidden, "Tolak item hanya untuk Checker", nil)
		return
	}
	tx := database.DB.Begin()
	if _, st, msg := lockOwnSale(tx, c, id, "CHECK"); st != 0 {
		tx.Rollback()
		utils.SendError(c, st, msg, nil)
		return
	}
	var item models.SaleItem
	if err := tx.Where("id = ? AND sale_id = ?", req.SaleItemID, id).First(&item).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Item tidak ada di nota ini", nil)
		return
	}
	var pname string
	tx.Raw("SELECT name FROM products WHERE id = ?", item.ProductID).Scan(&pname)
	note := strings.TrimSpace(req.Note)
	if reject {
		tx.Model(&item).Updates(map[string]interface{}{"check_status": "DITOLAK", "check_note": note})
		tx.Where("sale_item_id = ? AND stage = 'CHECK'", item.ID).Delete(&models.SalePick{})
		ffLog(tx, companyID, id, &item.ID, "CHECK", "REJECT_ITEM", pname, item.BatchNumber, item.Qty, note, userID)
	} else {
		tx.Model(&item).Updates(map[string]interface{}{"check_status": "", "check_note": ""})
		ffLog(tx, companyID, id, &item.ID, "CHECK", "UNREJECT_ITEM", pname, "", 0, "Tanda tolak dibatalkan", userID)
	}
	if !commitTx(c, tx) {
		return
	}
	d, _, _ := loadFulfillmentDetail(database.DB, companyID, id, false)
	msg := "Item ditandai DITOLAK. Tekan Kirim Revisi untuk mengembalikan ke picker."
	if !reject {
		msg = "Tanda tolak dibatalkan"
	}
	utils.SendSuccess(c, msg, d)
}

// ==========================================
// Batal item (pelanggan mengubah pesanan)
// ==========================================

type ffPickedBatch struct {
	Batch       string     `json:"batch"`
	ExpiredDate *time.Time `json:"expired_date"`
	Qty         float64    `json:"qty"`      // satuan baris nota
	BaseQty     float64    `json:"base_qty"` // satuan dasar
	CostBase    float64    `json:"cost_base"`
	Returned    bool       `json:"returned"`
}

// POST /fulfillment/:id/cancel-items {sale_item_ids:[...], reason}
// Boleh sampai sebelum dikirim. Setelah lulus cek (stok & jurnal sudah dibukukan), nilai faktur & jurnal
// dikoreksi otomatis; stok kembali saat picker scan "Kembalikan ke Rak".
func (h *SalesHandler) CancelFulfillmentItems(c *gin.Context) {
	if !isFulfillmentAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Batal item hanya oleh Admin", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		SaleItemIDs []uuid.UUID `json:"sale_item_ids"`
		Reason      string      `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.SaleItemIDs) == 0 || strings.TrimSpace(req.Reason) == "" {
		utils.SendError(c, http.StatusBadRequest, "Pilih item yang dibatalkan dan tulis alasan dari pelanggan", nil)
		return
	}
	reason := strings.TrimSpace(req.Reason)

	tx := database.DB.Begin()
	var sale models.Sale
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if sale.FulfillmentStatus == "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Nota ini tidak melalui alur picking. Gunakan edit faktur / retur.", nil)
		return
	}
	switch strings.ToUpper(sale.Status) {
	case "DIKIRIM", "SELESAI", "DITERIMA", "CANCELLED":
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Nota sudah dikirim. Pembatalan setelah dikirim lewat Retur Penjualan.", nil)
		return
	}
	posted := sale.FulfillmentStatus == ffReady || sale.FulfillmentStatus == ffWaitPrint
	prevFF, prevChecker, prevAssigned := sale.FulfillmentStatus, sale.CheckerID, sale.AssignedPickerID

	var items []models.SaleItem
	tx.Where("sale_id = ?", sale.ID).Find(&items)
	chosen := map[uuid.UUID]bool{}
	for _, sid := range req.SaleItemIDs {
		chosen[sid] = true
	}
	var cancelItems, keepItems []models.SaleItem
	for _, it := range items {
		if chosen[it.ID] {
			cancelItems = append(cancelItems, it)
		} else {
			keepItems = append(keepItems, it)
		}
	}
	if len(cancelItems) == 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Item tidak ditemukan di nota ini", nil)
		return
	}
	// Semua item dibatalkan = pelanggan membatalkan seluruh pesanan: nota ditutup BATAL dengan alur yang sama
	// (picker diberi tahu, barang yang sudah diambil wajib dikembalikan ke rak, jurnal dibalik penuh).
	cancelAll := len(keepItems) == 0

	who := ffUserName(userID)
	var names []string
	var cancelDisc float64
	for _, it := range cancelItems {
		var info struct {
			Code, Name, Unit string
		}
		tx.Raw(`SELECT p.code, p.name, COALESCE(u.name, '') AS unit FROM products p LEFT JOIN units u ON u.id = ?
			WHERE p.id = ?`, it.UnitID, it.ProductID).Scan(&info)
		mult := ffUnitMultiplier(tx, it.ProductID, it.UnitID)
		var picked []ffPickedBatch
		var pickedQty float64
		if posted {
			picked = []ffPickedBatch{{Batch: it.BatchNumber, ExpiredDate: it.ExpiredDate, Qty: it.Qty, BaseQty: it.Qty * mult, CostBase: it.CostPrice / mult}}
			pickedQty = it.Qty
		} else {
			var picks []models.SalePick
			tx.Where("sale_item_id = ? AND stage = 'PICK'", it.ID).Find(&picks)
			for _, p := range picks {
				picked = append(picked, ffPickedBatch{Batch: p.BatchNumber, ExpiredDate: p.ExpiredDate, Qty: p.Qty, BaseQty: p.BaseQty})
				pickedQty += p.Qty
			}
		}
		raw, _ := json.Marshal(picked)
		status := "MENUNGGU_BACA"
		if sale.PickerID == nil && pickedQty <= qtyEps {
			status = "SELESAI" // belum ada picker & belum diambil: tidak ada yang perlu diberi tahu
		}
		rec := models.SaleItemCancel{
			CompanyID: companyID, SaleID: sale.ID, InvoiceNo: sale.InvoiceNo, SaleItemID: it.ID, ProductID: it.ProductID,
			ProductCode: info.Code, ProductName: info.Name, UnitName: info.Unit, Qty: it.Qty, Reason: reason,
			PickedQty: pickedQty, PickedInfo: string(raw), Posted: posted, Status: status, PickerID: sale.PickerID,
			CancelledBy: userID, CancelledByName: who,
			NeedCheckerAck: prevFF == ffWaitChk || prevFF == ffChecking || prevFF == ffWaitPrint, CheckerID: prevChecker,
		}
		if err := tx.Create(&rec).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat pembatalan", err.Error())
			return
		}
		tx.Where("sale_item_id = ?", it.ID).Delete(&models.SalePick{})
		tx.Delete(&it)
		cancelDisc += it.Discount
		ffLog(tx, companyID, sale.ID, &it.ID, "", "CANCEL_ITEM", info.Name, it.BatchNumber, it.Qty, reason, userID)
		names = append(names, fmt.Sprintf("%s %.0f %s", info.Name, it.Qty, info.Unit))
		// SO ikut dikurangi
		if sale.SalesOrderID != nil {
			var soi models.SalesOrderItem
			if tx.Where("sales_order_id = ? AND product_id = ?", *sale.SalesOrderID, it.ProductID).First(&soi).Error == nil {
				left := soi.Qty - it.Qty
				if left <= qtyEps {
					tx.Delete(&soi)
				} else {
					d := soi.Discount * left / soi.Qty
					tx.Model(&soi).Updates(map[string]interface{}{"qty": left, "discount": d, "total_amount": left*soi.UnitPrice - d})
				}
			}
		}
	}

	// Hitung ulang total faktur
	r2 := func(v float64) float64 { return math.Round(v*100) / 100 }
	var subtotal float64
	for _, it := range keepItems {
		subtotal += it.TotalAmount
	}
	discount := sale.Discount
	if sale.Subtotal > 0 {
		discount = sale.Discount * subtotal / sale.Subtotal
	}
	tax, taxAddOn := salesTax(subtotal-discount, sale.TaxPercent, sale.TaxInclude)
	total := r2(subtotal - discount + taxAddOn + sale.ShippingFee)
	if cancelAll {
		discount, tax, total = 0, 0, 0 // ongkir ikut batal
	}
	deltaTotal := r2(sale.TotalAmount - total)
	if posted && deltaTotal > sale.RemainingAmount+0.01 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Faktur sudah dibayar (sisa piutang %s lebih kecil dari nilai batal %s). Gunakan Retur Penjualan.",
			formatRp(sale.RemainingAmount), formatRp(deltaTotal)), nil)
		return
	}
	remaining := math.Max(0, total-sale.PaidAmount)
	payStatus := "UNPAID"
	if remaining <= 0.005 {
		payStatus = "PAID"
	} else if sale.PaidAmount > 0 {
		payStatus = "PARTIAL"
	}
	if err := tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(map[string]interface{}{
		"subtotal": r2(subtotal), "discount": r2(discount), "tax_amount": r2(tax), "total_amount": total,
		"remaining_amount": r2(remaining), "payment_status": payStatus, "updated_by": userID,
	}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui faktur", err.Error())
		return
	}
	if sale.SalesOrderID != nil {
		ffRecalcSalesOrderTx(tx, *sale.SalesOrderID)
		if cancelAll {
			tx.Model(&models.SalesOrder{}).Where("id = ?", *sale.SalesOrderID).Updates(map[string]interface{}{
				"status": "CANCELLED", "process_status": "Dibatalkan pelanggan: " + reason})
		}
	}
	if cancelAll {
		tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(map[string]interface{}{
			"status": "CANCELLED", "fulfillment_status": ffCancelled, "remaining_amount": 0, "ship_group_id": nil,
			"fulfillment_note": "Seluruh pesanan dibatalkan pelanggan: " + reason,
		})
		// keluarkan dari grup kirim; grup bubar bila tinggal 1 invoice
		if sale.ShipGroupID != nil {
			var left []uuid.UUID
			tx.Raw("SELECT id FROM sales WHERE ship_group_id = ? AND deleted_at IS NULL", *sale.ShipGroupID).Scan(&left)
			if len(left) < 2 {
				tx.Exec("UPDATE sales SET ship_group_id = NULL WHERE ship_group_id = ?", *sale.ShipGroupID)
				tx.Model(&models.ShipGroup{}).Where("id = ?", *sale.ShipGroupID).Update("status", "BATAL")
			}
		}
		ffLog(tx, companyID, sale.ID, nil, "", "CANCEL_ALL", "", "", 0, reason, userID)
	}

	// Setelah lulus cek: koreksi jurnal penjualan (stok & HPP dikoreksi saat barang kembali ke rak)
	if posted && deltaTotal > 0 {
		deltaDisc := r2(cancelDisc + (sale.Discount - discount))
		deltaTax := r2(sale.TaxAmount - tax)
		deltaIncome := r2(deltaTotal + deltaDisc - deltaTax)
		discAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
		incomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
		recvAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
		taxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")
		desc := fmt.Sprintf("Batal item faktur %s: %s", sale.InvoiceNo, strings.Join(names, ", "))
		e := []services.JournalEntryParam{{AccountCode: incomeAcc, Debit: deltaIncome, Description: desc}}
		if deltaTax > 0 {
			e = append(e, services.JournalEntryParam{AccountCode: taxAcc, Debit: deltaTax, Description: desc})
		}
		if deltaDisc > 0 {
			e = append(e, services.JournalEntryParam{AccountCode: discAcc, Credit: deltaDisc, Description: desc})
		}
		e = append(e, services.JournalEntryParam{AccountCode: recvAcc, Credit: deltaTotal, Description: desc})
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID: companyID, BranchID: sale.BranchID, Date: time.Now(), RefType: "SALE_CANCEL_ITEM", RefNo: sale.InvoiceNo,
			Description: desc, CreatedBy: userID, Entries: e,
		}); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal koreksi: "+err.Error(), nil)
			return
		}
	}
	tx.Create(&models.AuditLog{
		CompanyID: companyID, UserID: userID, Category: "TRANSAKSI", Action: "BATAL ITEM", Entity: "PENJUALAN",
		EntityID: sale.ID.String(), DocNo: sale.InvoiceNo, Status: "Sukses", IPAddress: c.ClientIP(), CreatedAt: time.Now(),
		Description: fmt.Sprintf("Batal %s %s oleh %s. Alasan: %s", map[bool]string{true: "SELURUH NOTA:", false: "item"}[cancelAll], strings.Join(names, ", "), who, reason),
	})
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	if sale.PickerID != nil || posted {
		pushFulfillment(sale.ID, "items_cancelled", userID, fmt.Sprintf("%d item DIBATALKAN, jangan diambil: %s. Alasan: %s", len(cancelItems), strings.Join(names, ", "), reason))
	} else {
		// Masih di antrian (belum ada picker): beri tahu HP gudang agar daftar langsung diperbarui.
		t := fmt.Sprintf("Invoice %s - %d Item Dibatalkan (belum diambil)", sale.InvoiceNo, len(cancelItems))
		if cancelAll {
			t = fmt.Sprintf("Invoice %s DIBATALKAN pelanggan — hapus dari antrian", sale.InvoiceNo)
		}
		var to []uuid.UUID
		if prevAssigned != nil {
			to = append(to, *prevAssigned)
		}
		pushFulfillment(sale.ID, "items_cancelled_info", userID, t+"\n"+strings.Join(names, ", ")+". Alasan: "+reason, to...)
	}
	// Checker: yang sedang/sudah mengecek nota ini, atau semua checker bila nota sedang menunggu cek.
	var checkers []uuid.UUID
	if prevChecker != nil {
		checkers = []uuid.UUID{*prevChecker}
	} else if prevFF == ffWaitChk {
		checkers = usersWithRole(companyID, "CHECKER")
	}
	if len(checkers) > 0 {
		t := fmt.Sprintf("⚠ Invoice %s - %d Item Dibatalkan, Keluarkan dari Paket", sale.InvoiceNo, len(cancelItems))
		if cancelAll {
			t = fmt.Sprintf("⛔ Invoice %s DIBATALKAN Pelanggan — Jangan Dikirim", sale.InvoiceNo)
		}
		pushFulfillment(sale.ID, "items_cancelled_check", userID, t+"\n"+strings.Join(names, ", ")+". Alasan: "+reason, checkers...)
	}
	msg := fmt.Sprintf("%d item dibatalkan.", len(cancelItems))
	if cancelAll {
		msg = fmt.Sprintf("Seluruh nota %s dibatalkan (%d item).", sale.InvoiceNo, len(cancelItems))
		if posted {
			msg += " Piutang & jurnal sudah dibalik; stok kembali setelah gudang scan Kembalikan ke Rak."
		}
	}
	if sale.PickerID != nil || posted {
		msg += " Notifikasi dikirim ke HP picker."
	}
	utils.SendSuccess(c, msg, gin.H{"total_amount": total})
}

func formatRp(v float64) string {
	s := fmt.Sprintf("%.0f", math.Round(v))
	n := len(s)
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (n-i)%3 == 0 && s[i-1] != '-' {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return "Rp " + b.String()
}

// ffRecalcSalesOrderTx menghitung ulang total SO dari itemnya (setelah item dibatalkan).
func ffRecalcSalesOrderTx(tx *gorm.DB, soID uuid.UUID) {
	var so models.SalesOrder
	if tx.First(&so, "id = ?", soID).Error != nil {
		return
	}
	var subtotal float64
	tx.Raw("SELECT COALESCE(SUM(total_amount), 0) FROM sales_order_items WHERE sales_order_id = ? AND deleted_at IS NULL", soID).Scan(&subtotal)
	discount := so.Discount
	if so.Subtotal > 0 {
		discount = so.Discount * subtotal / so.Subtotal
	}
	tax, taxAddOn := salesTax(subtotal-discount, so.TaxPercent, so.TaxInclude)
	total := subtotal - discount + taxAddOn + so.ShippingFee
	tx.Model(&so).Updates(map[string]interface{}{"subtotal": subtotal, "discount": discount, "tax_amount": tax,
		"total_amount": total, "remaining_amount": math.Max(0, total-so.PaidAmount)})
}

// GET /fulfillment/cancellations?mine=1|sale_id= — pembatalan yang belum selesai ditangani.
func (h *SalesHandler) GetFulfillmentCancellations(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	q := database.DB.Where("company_id = ?", companyID)
	if sc := salesScopeOf(c); sc != nil {
		q = q.Where("sale_id IN (SELECT x.id FROM sales x WHERE ?)", sc.sale("x"))
	}
	if sid := c.Query("sale_id"); sid != "" {
		q = q.Where("sale_id = ?", sid)
	} else {
		q = q.Where("status <> 'SELESAI'")
		if c.Query("mine") == "1" {
			// picker nota tsb; pembatalan tanpa picker (setelah lulus cek oleh Admin) boleh ditangani petugas gudang siapa saja
			q = q.Where("picker_id = ? OR picker_id IS NULL", userID)
		}
	}
	var rows []models.SaleItemCancel
	q.Order("created_at DESC").Limit(100).Find(&rows)
	utils.SendSuccess(c, "Pembatalan item", rows)
}

// POST /fulfillment/cancellations/ack {ids:[...]} — picker menekan "Mengerti". Jam baca tercatat.
func (h *SalesHandler) AckFulfillmentCancellations(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	now := time.Now()
	who := ffUserName(userID)
	var recs []models.SaleItemCancel
	database.DB.Where("company_id = ? AND id IN ? AND status = 'MENUNGGU_BACA'", companyID, req.IDs).Find(&recs)
	saleIDs := map[uuid.UUID]string{}
	for _, r := range recs {
		next := "SELESAI"
		if r.PickedQty > qtyEps {
			next = "KEMBALI_RAK"
		}
		database.DB.Model(&r).Updates(map[string]interface{}{"status": next, "ack_at": now, "ack_by_name": who})
		ffLog(database.DB, companyID, r.SaleID, &r.SaleItemID, "PICK", "CANCEL_ACK", r.ProductName, "", r.Qty, "Pembatalan dibaca picker", userID)
		saleIDs[r.SaleID] = r.ProductName
	}
	for sid := range saleIDs {
		pushFulfillmentWeb(sid, "cancel_ack", fmt.Sprintf("Pembatalan item sudah dibaca %s (%s)", who, now.Format("15:04")))
	}
	utils.SendSuccess(c, "Pembatalan dikonfirmasi", gin.H{"count": len(recs)})
}

// POST /fulfillment/:id/cancellations/checker-ack — checker konfirmasi item batal sudah dikeluarkan dari paket.
// Setelah dikonfirmasi item hilang dari daftar cek. Jam konfirmasi tercatat.
func (h *SalesHandler) CheckerAckCancellations(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	now := time.Now()
	who := ffUserName(userID)
	var recs []models.SaleItemCancel
	database.DB.Where("company_id = ? AND sale_id = ? AND need_checker_ack = true AND checker_ack_at IS NULL", companyID, id).Find(&recs)
	for _, r := range recs {
		database.DB.Model(&r).Updates(map[string]interface{}{"checker_ack_at": now, "checker_ack_by_name": who})
		ffLog(database.DB, companyID, r.SaleID, &r.SaleItemID, "CHECK", "CANCEL_ACK_CHECK", r.ProductName, "", r.Qty, "Item batal dikeluarkan dari paket (konfirmasi checker)", userID)
	}
	if len(recs) > 0 {
		pushFulfillmentWeb(id, "cancel_ack", fmt.Sprintf("Checker %s konfirmasi %d item batal sudah dikeluarkan (%s)", who, len(recs), now.Format("15:04")))
	}
	utils.SendSuccess(c, "Pembatalan dikonfirmasi checker", gin.H{"count": len(recs)})
}

// ffCheckerAckPending: jumlah item batal yang belum dikonfirmasi checker.
func ffCheckerAckPending(saleID uuid.UUID) int64 {
	var n int64
	database.DB.Model(&models.SaleItemCancel{}).Where("sale_id = ? AND need_checker_ack = true AND checker_ack_at IS NULL", saleID).Count(&n)
	return n
}

// POST /fulfillment/cancellations/:cid/return {product_barcode, expiry_barcode}
// "Kembalikan ke Rak": barang yang terlanjur diambil discan kembali. Bila stok sudah dibukukan keluar
// (setelah lulus cek), stok batch masuk lagi + jurnal HPP dibalik.
func (h *SalesHandler) ReturnCancelledToRack(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	cid, err := uuid.Parse(c.Param("cid"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		ProductBarcode string `json:"product_barcode"`
		ExpiryBarcode  string `json:"expiry_barcode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ProductBarcode) == "" || strings.TrimSpace(req.ExpiryBarcode) == "" {
		utils.SendError(c, http.StatusBadRequest, "Scan barcode obat dan barcode ED barang yang dikembalikan", nil)
		return
	}
	tx := database.DB.Begin()
	var rec models.SaleItemCancel
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", cid, companyID).First(&rec).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Data pembatalan tidak ditemukan", nil)
		return
	}
	if rec.Status == "MENUNGGU_BACA" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Tekan Mengerti pada pemberitahuan pembatalan dulu", nil)
		return
	}
	if rec.Status == "SELESAI" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Barang ini sudah dikembalikan ke rak", nil)
		return
	}
	match := false
	for _, pid := range resolveProductBarcode(tx, companyID, strings.TrimSpace(req.ProductBarcode)) {
		if pid == rec.ProductID {
			match = true
		}
	}
	if !match {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Barcode obat tidak sesuai. Yang harus dikembalikan: "+rec.ProductName, nil)
		return
	}
	var batches []ffPickedBatch
	_ = json.Unmarshal([]byte(rec.PickedInfo), &batches)
	ed := strings.ToUpper(strings.TrimSpace(req.ExpiryBarcode))
	var sale models.Sale
	tx.Select("id, warehouse_id, invoice_no, branch_id").First(&sale, "id = ?", rec.SaleID)
	idx := -1
	for i, b := range batches {
		if b.Returned {
			continue
		}
		exp := time.Now()
		if b.ExpiredDate != nil {
			exp = *b.ExpiredDate
		}
		var stored string
		tx.Raw("SELECT COALESCE(expiry_barcode, '') FROM product_batches WHERE warehouse_id = ? AND product_id = ? AND batch_number = ? LIMIT 1",
			sale.WarehouseID, rec.ProductID, b.Batch).Scan(&stored)
		if services.MatchExpiryBarcode(ed, stored, rec.ProductCode, b.Batch, exp) {
			idx = i
			break
		}
	}
	if idx < 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Label ED tidak sesuai batch yang diambil. Scan label ED barang yang dikembalikan.", nil)
		return
	}
	b := batches[idx]
	if rec.Posted && b.BaseQty > qtyEps {
		if _, _, err := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID: companyID, BranchID: branchID, WarehouseID: sale.WarehouseID, ProductID: rec.ProductID,
			DocType: "SALE_CANCEL_ITEM", DocNo: rec.InvoiceNo, MovementType: "IN", Qty: b.BaseQty, UnitCost: b.CostBase,
			BatchNumber: b.Batch, ExpiredDate: b.ExpiredDate, CreatedBy: userID,
			Notes: fmt.Sprintf("Batal item faktur %s dikembalikan ke rak", rec.InvoiceNo),
		}); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Gagal mengembalikan stok: "+err.Error(), nil)
			return
		}
		if cost := math.Round(b.BaseQty*b.CostBase*100) / 100; cost > 0 {
			hppAcc := services.ResolveSettingAccountCode(tx, companyID, "cogs", "5-1000", "HPP Penjualan", "EXPENSE", "COGS", "DEBIT")
			desc := fmt.Sprintf("Batal item faktur %s: %s batch %s kembali ke rak", rec.InvoiceNo, rec.ProductName, b.Batch)
			if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
				CompanyID: companyID, BranchID: sale.BranchID, Date: time.Now(), RefType: "SALE_CANCEL_ITEM", RefNo: rec.InvoiceNo,
				Description: desc, CreatedBy: userID, Entries: []services.JournalEntryParam{
					{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: cost, Description: desc},
					{AccountCode: hppAcc, Credit: cost, Description: desc},
				},
			}); err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal: "+err.Error(), nil)
				return
			}
		}
	}
	batches[idx].Returned = true
	allBack := true
	for _, x := range batches {
		if !x.Returned {
			allBack = false
		}
	}
	raw, _ := json.Marshal(batches)
	upd := map[string]interface{}{"picked_info": string(raw)}
	who := ffUserName(userID)
	if allBack {
		upd["status"], upd["returned_at"], upd["returned_by_name"] = "SELESAI", time.Now(), who
	}
	tx.Model(&rec).Updates(upd)
	ffLog(tx, companyID, rec.SaleID, &rec.SaleItemID, "PICK", "RETURN_RACK", rec.ProductName, b.Batch, b.Qty, "Dikembalikan ke rak", userID)
	if !commitTx(c, tx) {
		return
	}
	if allBack {
		pushFulfillmentWeb(rec.SaleID, "return_rack", fmt.Sprintf("%s sudah dikembalikan ke rak oleh %s", rec.ProductName, who))
	}
	msg := fmt.Sprintf("%s batch %s dikembalikan ke rak", rec.ProductName, b.Batch)
	if !allBack {
		msg += ". Masih ada batch lain yang harus dikembalikan."
	}
	utils.SendSuccess(c, msg, gin.H{"done": allBack})
}

// ==========================================
// Grup Kirim (gabung invoice)
// ==========================================

// DELETE /fulfillment/ship-groups/:gid/sales/:saleId — "Batal Gabung".
func (h *SalesHandler) RemoveFromShipGroup(c *gin.Context) {
	if !isFulfillmentAdmin(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Admin", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	gid, err1 := uuid.Parse(c.Param("gid"))
	sid, err2 := uuid.Parse(c.Param("saleId"))
	if err1 != nil || err2 != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ? AND ship_group_id = ?", sid, companyID, gid).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Invoice tidak ada di grup ini", nil)
		return
	}
	if strings.ToUpper(sale.Status) == "DIKIRIM" || strings.ToUpper(sale.Status) == "SELESAI" {
		utils.SendError(c, http.StatusBadRequest, "Grup sudah dikirim, tidak bisa dibatalkan", nil)
		return
	}
	tx := database.DB.Begin()
	tx.Model(&models.Sale{}).Where("id = ?", sid).Update("ship_group_id", nil)
	ffLog(tx, companyID, sid, nil, "", "SHIP_UNGROUP", "", "", 0, "Batal gabung pengiriman", userID)
	var left int64
	tx.Model(&models.Sale{}).Where("ship_group_id = ? AND deleted_at IS NULL", gid).Count(&left)
	if left < 2 {
		tx.Model(&models.Sale{}).Where("ship_group_id = ?", gid).Update("ship_group_id", nil)
		tx.Model(&models.ShipGroup{}).Where("id = ?", gid).Update("status", "BATAL")
	}
	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Invoice dikeluarkan dari grup kirim", nil)
}

// ==========================================
// Menu Pengiriman (alurnya di delivery_handler.go): data cetak
// ==========================================

// GET /fulfillment/shipping/label?sale_ids=a,b — data label box / DO gabungan untuk dicetak.
func (h *SalesHandler) GetShippingLabel(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var ids []uuid.UUID
	for _, p := range strings.Split(c.Query("sale_ids"), ",") {
		if id, err := uuid.Parse(strings.TrimSpace(p)); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih invoice", nil)
		return
	}
	var sales []models.Sale
	lq := database.DB.Preload("Customer").Preload("Items.Product").Preload("Items.Unit").Where("company_id = ? AND id IN ?", companyID, ids)
	if sc := salesScopeOf(c); sc != nil {
		lq = lq.Where(sc.sale("sales"))
	}
	lq.Order("invoice_no").Find(&sales)
	var company struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Phone   string `json:"phone"`
	}
	database.DB.Raw("SELECT name, COALESCE(address, '') AS address, COALESCE(phone, '') AS phone FROM companies WHERE id = ?", companyID).Scan(&company)
	groupNo := ""
	if len(sales) > 0 && sales[0].ShipGroupID != nil {
		database.DB.Raw("SELECT group_no FROM ship_groups WHERE id = ?", *sales[0].ShipGroupID).Scan(&groupNo)
	}
	// Berat hasil timbang per surat jalan (gram), kuncinya id nota
	weighed := map[uuid.UUID]float64{}
	weighRows := []struct {
		ID     uuid.UUID
		Weight float64
	}{}
	saleIDs := make([]uuid.UUID, 0, len(sales))
	for i := range sales {
		saleIDs = append(saleIDs, sales[i].ID)
	}
	if len(saleIDs) > 0 {
		database.DB.Raw(`SELECT s.id, sd.actual_weight AS weight FROM sales s JOIN sales_deliveries sd ON sd.company_id = s.company_id
			AND sd.delivery_no = s.delivery_order_no AND sd.deleted_at IS NULL WHERE s.id IN ? AND sd.actual_weight > 0`, saleIDs).Scan(&weighRows)
	}
	for _, w := range weighRows {
		weighed[w.ID] = w.Weight
	}
	utils.SendSuccess(c, "Label pengiriman", gin.H{"company": company, "sales": sales, "group_no": groupNo, "weighed": weighed})
}

// ==========================================
// SO di belakang faktur langsung
// ==========================================

// ffSyncBackingSOTx: faktur PBF yang disimpan langsung dari menu Faktur Penjualan otomatis dibuatkan SO
// (sumber FAKTUR) supaya semua order tercatat lewat SO. Dipanggil saat faktur dibuat & diedit.
func ffSyncBackingSOTx(tx *gorm.DB, sale *models.Sale, userID uuid.UUID) error {
	var items []models.SaleItem
	tx.Where("sale_id = ?", sale.ID).Find(&items)
	var so models.SalesOrder
	isNew := sale.SalesOrderID == nil
	if !isNew {
		if tx.First(&so, "id = ?", *sale.SalesOrderID).Error != nil || so.Source != "FAKTUR" {
			return nil // SO asli (marketplace / manual / sales): tidak disentuh
		}
	} else {
		soNo, err := services.GenerateDocNumber(tx, sale.CompanyID, "SO")
		if err != nil {
			return err
		}
		wh := sale.WarehouseID
		now := time.Now()
		so = models.SalesOrder{
			CompanyID: sale.CompanyID, BranchID: sale.BranchID, WarehouseID: &wh, CustomerID: sale.CustomerID, SalesRepID: sale.SalesRepID,
			OrderNo: soNo, Date: sale.Date, Status: "APPROVED", ProcessStatus: "Diproses dari Faktur Penjualan (" + sale.InvoiceNo + ")",
			Type: "BACKOFFICE", Source: "FAKTUR", MarketplaceStore: "Faktur Penjualan", CustomerSPNumber: sale.CustomerSPNumber,
			CustomerSPDate: sale.CustomerSPDate, CustomerSPType: sale.CustomerSPType, DeliveryMethod: sale.DeliveryMethod,
			DeliveryDate: sale.DeliveryDate, SaleInvoiceID: &sale.ID, AdminApprovedAt: &now, AdminApprovedBy: &userID,
			Notes: "Dibuat otomatis dari Faktur Penjualan " + sale.InvoiceNo, CreatedBy: userID, ComputerName: sale.ComputerName,
		}
	}
	so.Subtotal, so.TaxPercent, so.TaxAmount, so.Discount = sale.Subtotal, sale.TaxPercent, sale.TaxAmount, sale.Discount
	so.TaxInclude = sale.TaxInclude
	so.DiscountPercent, so.NotaDiscountPercent, so.ShippingFee, so.TotalAmount = sale.DiscountPercent, sale.NotaDiscountPercent, sale.ShippingFee, sale.TotalAmount
	so.PaidAmount, so.RemainingAmount, so.PaymentStatus = sale.PaidAmount, sale.RemainingAmount, sale.PaymentStatus
	if isNew {
		if err := tx.Create(&so).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Update("sales_order_id", so.ID).Error; err != nil {
			return err
		}
		sale.SalesOrderID = &so.ID
	} else {
		tx.Save(&so)
		tx.Where("sales_order_id = ?", so.ID).Delete(&models.SalesOrderItem{})
	}
	for _, it := range items {
		tx.Create(&models.SalesOrderItem{SalesOrderID: so.ID, ProductID: it.ProductID, UnitID: it.UnitID, Qty: it.Qty,
			UnitPrice: it.UnitPrice, Discount: it.Discount, TotalAmount: it.TotalAmount})
	}
	return nil
}

// ffIsBackingSO: SO otomatis dari faktur (pembayaran dicatat di faktur, bukan DP SO).
func ffIsBackingSO(tx *gorm.DB, soID *uuid.UUID) bool {
	if soID == nil {
		return false
	}
	var src string
	tx.Raw("SELECT COALESCE(source, '') FROM sales_orders WHERE id = ?", *soID).Scan(&src)
	return src == "FAKTUR"
}
