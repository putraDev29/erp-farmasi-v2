package handlers

import (
	"errors"
	"fmt"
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

// Dokumen stok yang membawa batch & ED: Item Keluar, Item Transfer, dan Saldo Awal.
// Dokumen tidak pernah dihapus: "hapus" = pembatalan, stok & jurnal dibalik dan alasannya dicatat.

const docCancelled = "CANCELLED"

// docErr: kesalahan yang pesannya layak dibaca pengguna (400). Selain itu dianggap kesalahan server.
type docErr string

func (e docErr) Error() string { return string(e) }

// stockTx menjalankan fn dalam satu transaksi database dan mengirim pesan kesalahan bila gagal.
func stockTx(c *gin.Context, fn func(tx *gorm.DB) error) bool {
	err := database.DB.Transaction(fn)
	if err == nil {
		return true
	}
	var de docErr
	switch {
	case errors.As(err, &de):
		utils.SendError(c, http.StatusBadRequest, de.Error(), nil)
	case errors.Is(err, gorm.ErrRecordNotFound):
		utils.SendError(c, http.StatusNotFound, "Data tidak ditemukan", nil)
	default:
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan transaksi", err.Error())
	}
	return false
}

func moveStock(tx *gorm.DB, p services.StockMutationParams) ([]services.DeductedBatchResult, error) {
	_, batches, err := services.MutateStockWithBatches(tx, p)
	if err != nil {
		return nil, docErr(err.Error())
	}
	return batches, nil
}

func companyWarehouse(tx *gorm.DB, companyID, id uuid.UUID) (models.Warehouse, error) {
	var wh models.Warehouse
	err := tx.Where("id = ? AND branch_id IN (SELECT id FROM branches WHERE company_id = ?)", id, companyID).First(&wh).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return wh, docErr("Gudang tidak ditemukan")
	}
	return wh, err
}

func companyProduct(tx *gorm.DB, companyID, id uuid.UUID) (models.Product, error) {
	var p models.Product
	err := tx.Preload("BaseUnit").Where("id = ? AND company_id = ?", id, companyID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return p, docErr("Obat tidak ditemukan")
	}
	return p, err
}

func baseUnitName(p *models.Product) string {
	if p.BaseUnit != nil {
		return p.BaseUnit.Name
	}
	return "PCS"
}

func docDate(v *string) time.Time {
	if d := parseDateStrPtr(v); d != nil {
		return *d
	}
	return time.Now()
}

var wibZone = time.FixedZone("WIB", 7*3600)

func sameDay(a, b time.Time) bool {

	return a.In(wibZone).Format("2006-01-02") == b.In(wibZone).Format("2006-01-02")
}

// cancelReason: alasan pembatalan (?reason=) wajib diisi.
func cancelReason(c *gin.Context) (string, bool) {
	reason := strings.TrimSpace(c.Query("reason"))
	if n := len([]rune(reason)); n < 5 || n > 200 {
		utils.SendError(c, http.StatusBadRequest, "Alasan pembatalan wajib diisi (5 sampai 200 huruf)", nil)
		return "", false
	}
	return reason, true
}

func cancelFields(c *gin.Context, reason string) map[string]interface{} {
	return map[string]interface{}{"status": docCancelled, "cancelled_at": time.Now(), "cancelled_by_name": c.GetString("username"), "cancel_reason": reason}
}

// reverseJournal membuat jurnal kebalikan dari jurnal asal (jurnal asal tetap ada). Tanpa jurnal asal → tidak ada yang dibalik.
func reverseJournal(tx *gorm.DB, companyID, userID uuid.UUID, refType, refNo, newType, desc string) error {
	var j models.Journal
	if err := tx.Where("company_id = ? AND ref_type = ? AND ref_no = ?", companyID, refType, refNo).First(&j).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var rows []struct {
		Code   string
		Debit  float64
		Credit float64
	}
	if err := tx.Raw(`SELECT a.code, je.debit, je.credit FROM journal_entries je JOIN accounts a ON a.id = je.account_id
		WHERE je.journal_id = ? AND je.deleted_at IS NULL`, j.ID).Scan(&rows).Error; err != nil {
		return err
	}
	entries := make([]services.JournalEntryParam, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, services.JournalEntryParam{AccountCode: r.Code, Debit: r.Credit, Credit: r.Debit, Description: desc})
	}
	_, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: j.BranchID, Date: time.Now(),
		RefType: newType, RefNo: refNo, Description: desc, CreatedBy: userID, Entries: entries})
	return err
}

// ==========================================
// ITEM KELUAR
// ==========================================

func (h *InventoryHandler) CreateItemExit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id" binding:"required"`
		Date        *string   `json:"date"`
		Reason      string    `json:"reason"`
		Notes       string    `json:"notes"`
		Items       []struct {
			ProductID   uuid.UUID `json:"product_id" binding:"required"`
			Qty         float64   `json:"qty" binding:"required"`
			BatchNumber *string   `json:"batch_number"` // tidak dikirim = FEFO; "" = stok tanpa batch
		} `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data item keluar tidak valid", err.Error())
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Items) == 0 || req.Reason == "" || len(req.Reason) > 50 {
		utils.SendError(c, http.StatusBadRequest, "Isi alasan dan minimal 1 obat", nil)
		return
	}
	var exit models.ItemExit
	ok := stockTx(c, func(tx *gorm.DB) error {
		wh, err := companyWarehouse(tx, companyID, req.WarehouseID)
		if err != nil {
			return err
		}
		docNo, err := services.GenerateDocNumber(tx, companyID, "IK")
		if err != nil {
			return err
		}
		exit = models.ItemExit{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, DocNo: docNo, Date: docDate(req.Date),
			Reason: req.Reason, Notes: req.Notes, Status: "POSTED", ComputerName: utils.GetComputerName(c), CreatedBy: userID, CreatedByName: c.GetString("username")}
		if err := tx.Create(&exit).Error; err != nil {
			return err
		}
		for _, it := range req.Items {
			p, err := companyProduct(tx, companyID, it.ProductID)
			if err != nil {
				return err
			}
			mp := services.StockMutationParams{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID,
				DocType: "ITEM_OUT", DocNo: docNo, MovementType: "OUT", Qty: it.Qty, CreatedBy: userID, RespectHold: true,
				Notes: strings.TrimSpace(fmt.Sprintf("Item Keluar %s: %s %s", docNo, req.Reason, req.Notes))}
			if it.BatchNumber != nil {
				mp.BatchNumber, mp.StrictBatch = strings.TrimSpace(*it.BatchNumber), true
			}
			batches, err := moveStock(tx, mp)
			if err != nil {
				return docErr(p.Name + ": " + err.Error())
			}
			for _, b := range batches {
				row := models.ItemExitItem{ItemExitID: exit.ID, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, Qty: b.Qty,
					UnitID: p.BaseUnitID, UnitName: baseUnitName(&p), UnitCost: b.CostPrice}
				if !b.Unbatched {
					row.BatchNumber, row.ExpiredDate = b.BatchNumber, b.ExpiredDate
				}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				exit.TotalValue += b.Qty * b.CostPrice
			}
			exit.TotalItems += it.Qty
		}
		exit.TotalValue = round2(exit.TotalValue)
		if err := tx.Model(&exit).Updates(map[string]interface{}{"total_items": exit.TotalItems, "total_value": exit.TotalValue}).Error; err != nil {
			return err
		}
		if exit.TotalValue <= 0 {
			return nil
		}
		_, err = services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: wh.BranchID, Date: exit.Date,
			RefType: "ITEM_OUT", RefNo: docNo, Description: "Jurnal Item Keluar " + docNo, CreatedBy: userID,
			Entries: []services.JournalEntryParam{
				{AccountCode: services.ResolveSettingAccountCode(tx, companyID, "item_out_expense", "6-4000", "Beban Item Keluar / Pemusnahan / Selisih Stok", "EXPENSE", "OPERATING_EXPENSE", "DEBIT"), Debit: exit.TotalValue, Description: "Beban Item Keluar " + docNo},
				{AccountCode: services.InventoryAccountCode(tx, companyID), Credit: exit.TotalValue, Description: "Pengurangan Persediaan Item Keluar " + docNo},
			}})
		return err
	})
	if ok {
		utils.SendCreated(c, "Item keluar "+exit.DocNo+" disimpan, stok dikurangi", exit)
	}
}

// DeleteItemExit membatalkan item keluar: stok kembali ke batch asalnya dan jurnal dibalik.
func (h *InventoryHandler) DeleteItemExit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	reason, ok := cancelReason(c)
	if !ok {
		return
	}
	var exit models.ItemExit
	ok = stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&exit).Error; err != nil {
			return err
		}
		if exit.Status == docCancelled {
			return docErr("Item keluar ini sudah dibatalkan")
		}
		var destroyed int64
		if err := tx.Model(&models.DrugDestruction{}).Where("item_exit_id = ?", exit.ID).Count(&destroyed).Error; err != nil {
			return err
		}
		if destroyed > 0 {
			return docErr("Item keluar ini berasal dari Berita Acara Pemusnahan, tidak dapat dibatalkan dari sini")
		}
		var items []models.ItemExitItem
		if err := tx.Where("item_exit_id = ?", exit.ID).Order("product_id").Find(&items).Error; err != nil {
			return err
		}
		for _, it := range items {
			if _, err := moveStock(tx, services.StockMutationParams{CompanyID: companyID, BranchID: exit.BranchID, WarehouseID: exit.WarehouseID, ProductID: it.ProductID,
				DocType: "ITEM_OUT_VOID", DocNo: exit.DocNo, MovementType: "IN", Qty: it.Qty, UnitCost: it.UnitCost, BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate,
				ExactBatch: true, Notes: "Pembatalan Item Keluar " + exit.DocNo + ": " + reason, CreatedBy: userID}); err != nil {
				return err
			}
		}
		if err := reverseJournal(tx, companyID, userID, "ITEM_OUT", exit.DocNo, "ITEM_OUT_VOID", "Pembatalan Item Keluar "+exit.DocNo); err != nil {
			return err
		}
		return tx.Model(&exit).Updates(cancelFields(c, reason)).Error
	})
	if ok {
		utils.SendSuccess(c, "Item keluar "+exit.DocNo+" dibatalkan, stok & jurnal dikembalikan", nil)
	}
}

// ==========================================
// ITEM TRANSFER
// ==========================================

func (h *InventoryHandler) CreateTransfer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		TransferOrderID *uuid.UUID `json:"transfer_order_id"`
		FromWarehouseID uuid.UUID  `json:"from_warehouse_id" binding:"required"`
		ToWarehouseID   uuid.UUID  `json:"to_warehouse_id" binding:"required"`
		ReceiveNow      bool       `json:"receive_now"` // satu lokasi: kirim & terima sekaligus
		Date            *string    `json:"date"`
		Notes           string     `json:"notes"`
		Items           []struct {
			ProductID   uuid.UUID `json:"product_id" binding:"required"`
			Brand       string    `json:"brand"`
			Qty         float64   `json:"qty" binding:"required"`
			BatchNumber *string   `json:"batch_number"` // tidak dikirim = FEFO; "" = stok tanpa batch
		} `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data mutasi tidak valid", err.Error())
		return
	}
	if req.FromWarehouseID == req.ToWarehouseID {
		utils.SendError(c, http.StatusBadRequest, "Gudang asal dan gudang tujuan tidak boleh sama", nil)
		return
	}
	if len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Isi minimal 1 obat", nil)
		return
	}
	if req.TransferOrderID != nil && *req.TransferOrderID == uuid.Nil {
		req.TransferOrderID = nil
	}
	var transfer models.WarehouseTransfer
	ok := stockTx(c, func(tx *gorm.DB) error {
		from, err := companyWarehouse(tx, companyID, req.FromWarehouseID)
		if err != nil {
			return err
		}
		to, err := companyWarehouse(tx, companyID, req.ToWarehouseID)
		if err != nil {
			return err
		}
		if req.ReceiveNow && from.BranchID != to.BranchID {
			return docErr("Transfer ke cabang lain harus diterima oleh gudang tujuan")
		}
		if req.TransferOrderID != nil {
			var order models.ItemTransferOrder
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", *req.TransferOrderID, companyID).First(&order).Error; err != nil {
				return err
			}
			if order.Status == docCancelled || order.Status == "COMPLETED" {
				return docErr("Pesanan transfer ini sudah selesai atau dibatalkan")
			}
		}
		no, err := services.GenerateDocNumber(tx, companyID, "TR")
		if err != nil {
			return err
		}
		transfer = models.WarehouseTransfer{CompanyID: companyID, BranchID: from.BranchID, TransferOrderID: req.TransferOrderID, TransferNo: no,
			Date: docDate(req.Date), FromWarehouseID: from.ID, ToWarehouseID: to.ID, Status: transferSent, Notes: req.Notes,
			ComputerName: utils.GetComputerName(c), CreatedBy: userID, CreatedByName: c.GetString("username")}
		if err := tx.Create(&transfer).Error; err != nil {
			return err
		}
		for _, it := range req.Items {
			p, err := companyProduct(tx, companyID, it.ProductID)
			if err != nil {
				return err
			}
			mp := services.StockMutationParams{CompanyID: companyID, BranchID: from.BranchID, WarehouseID: from.ID, ProductID: p.ID, DocType: "TRANSFER_OUT", DocNo: no,
				MovementType: "OUT", Qty: it.Qty, Notes: fmt.Sprintf("Transfer ke %s (%s)", to.Name, no), CreatedBy: userID, RespectHold: true}
			if it.BatchNumber != nil {
				mp.BatchNumber, mp.StrictBatch = strings.TrimSpace(*it.BatchNumber), true
			}
			batches, err := moveStock(tx, mp)
			if err != nil {
				return docErr(p.Name + ": " + err.Error())
			}
			// Satu baris per batch; masuk ke gudang tujuan dengan batch & ED yang sama saat diterima
			for _, b := range batches {
				row := models.WarehouseTransferItem{TransferID: transfer.ID, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, Brand: it.Brand,
					Qty: b.Qty, UnitID: p.BaseUnitID, UnitName: baseUnitName(&p), Cost: b.CostPrice}
				if !b.Unbatched {
					row.BatchNumber, row.ExpiredDate = b.BatchNumber, b.ExpiredDate
					if err := checkBatchED(tx, to.ID, p.ID, p.Name, b.BatchNumber, *b.ExpiredDate); err != nil {
						return err
					}
				}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
			}
			transfer.TotalItems += it.Qty
			if err := addOrderReceived(tx, req.TransferOrderID, p.ID, it.Qty); err != nil {
				return err
			}
		}
		if err := tx.Model(&transfer).Update("total_items", transfer.TotalItems).Error; err != nil {
			return err
		}
		if err := syncTransferOrder(tx, req.TransferOrderID, transfer.TotalItems); err != nil {
			return err
		}
		if req.ReceiveNow {
			return receiveTransfer(tx, c, &transfer, nil, "", "")
		}
		return nil
	})
	if ok {
		msg := "Transfer " + transfer.TransferNo + " dikirim. Stok masuk setelah gudang tujuan menekan Terima."
		if req.ReceiveNow {
			msg = "Transfer " + transfer.TransferNo + " berhasil, batch & ED ikut pindah"
		}
		utils.SendCreated(c, msg, transfer)
	}
}

const (
	transferSent     = "SENT"
	transferReceived = "RECEIVED"
	shortageReturn   = "RETURN"
	shortageLoss     = "LOSS"
)

// receiveTransfer memasukkan kiriman ke gudang tujuan. received: jumlah diterima per baris (nil = semua sesuai kiriman).
// Selisih kembali ke gudang asal (RETURN) atau dibebankan sebagai barang hilang/rusak di jalan (LOSS).
func receiveTransfer(tx *gorm.DB, c *gin.Context, t *models.WarehouseTransfer, received map[uuid.UUID]float64, action, notes string) error {
	userID := c.MustGet("user_id").(uuid.UUID)
	var from, to models.Warehouse
	if err := tx.First(&from, "id = ?", t.FromWarehouseID).Error; err != nil {
		return err
	}
	if err := tx.First(&to, "id = ?", t.ToWarehouseID).Error; err != nil {
		return err
	}
	var items []models.WarehouseTransferItem
	if err := tx.Where("transfer_id = ?", t.ID).Order("product_id").Find(&items).Error; err != nil {
		return err
	}
	var returned, loss float64
	for _, it := range items {
		qty := it.Qty
		if received != nil {
			q, ok := received[it.ID]
			if !ok {
				return docErr("Isi jumlah diterima untuk " + it.ProductName)
			}
			if q < 0 || q > it.Qty+qtyEps {
				return docErr(fmt.Sprintf("Jumlah diterima %s harus antara 0 dan %g", it.ProductName, it.Qty))
			}
			qty = q
		}
		p := services.StockMutationParams{CompanyID: t.CompanyID, ProductID: it.ProductID, DocType: "TRANSFER_IN", DocNo: t.TransferNo, MovementType: "IN", UnitCost: it.Cost,
			BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, ExactBatch: true, CreatedBy: userID}
		if qty > 0 {
			if it.ExpiredDate != nil {
				if err := checkBatchED(tx, to.ID, it.ProductID, it.ProductName, it.BatchNumber, *it.ExpiredDate); err != nil {
					return err
				}
			}
			in := p
			in.WarehouseID, in.BranchID, in.Qty, in.Notes = to.ID, to.BranchID, qty, fmt.Sprintf("Transfer dari %s (%s)", from.Name, t.TransferNo)
			if _, err := moveStock(tx, in); err != nil {
				return err
			}
			services.AssignExpiryBarcode(tx, to.ID, it.ProductID, it.BatchNumber, it.ExpiredDate)
		}
		if err := tx.Model(&models.WarehouseTransferItem{}).Where("id = ?", it.ID).Update("received_qty", qty).Error; err != nil {
			return err
		}
		short := it.Qty - qty
		if short <= qtyEps {
			continue
		}
		if action != shortageReturn && action != shortageLoss {
			return docErr("Ada selisih. Pilih: kembali ke gudang asal, atau hilang/rusak di jalan.")
		}
		if len([]rune(notes)) < 5 {
			return docErr("Ada selisih. Isi keterangannya (minimal 5 huruf).")
		}
		if action == shortageLoss {
			loss += short * it.Cost
			continue
		}
		back := p
		back.WarehouseID, back.BranchID, back.Qty, back.Notes = from.ID, from.BranchID, short, "Selisih transfer "+t.TransferNo+" kembali: "+notes
		if _, err := moveStock(tx, back); err != nil {
			return err
		}
		returned += short
		if err := addOrderReceived(tx, t.TransferOrderID, it.ProductID, -short); err != nil {
			return err
		}
	}
	if returned > 0 {
		if err := syncTransferOrder(tx, t.TransferOrderID, -returned); err != nil {
			return err
		}
	} else if loss == 0 {
		action = ""
	}
	if loss = round2(loss); loss > 0 {
		if err := postStockDiffJournal(tx, t.CompanyID, from.BranchID, userID, time.Now(), "TRANSFER_LOSS", t.TransferNo, "Barang hilang/rusak saat transfer "+t.TransferNo, 0, loss); err != nil {
			return err
		}
	}
	now := time.Now()
	t.Status, t.ReceivedAt, t.ReceivedByName, t.ReceiveNotes, t.ShortageAction, t.LossValue = transferReceived, &now, c.GetString("username"), notes, action, loss
	return tx.Model(t).Select("status", "received_at", "received_by_name", "receive_notes", "shortage_action", "loss_value").Updates(t).Error
}

// postStockDiffJournal: jurnal selisih persediaan. gain = stok bertambah (pendapatan lain), loss = stok berkurang (beban).
func postStockDiffJournal(tx *gorm.DB, companyID, branchID, userID uuid.UUID, date time.Time, refType, refNo, desc string, gain, loss float64) error {
	inventory := services.InventoryAccountCode(tx, companyID)
	var entries []services.JournalEntryParam
	if gain > 0 {
		entries = append(entries, services.JournalEntryParam{AccountCode: inventory, Debit: gain, Description: desc},
			services.JournalEntryParam{AccountCode: services.OtherIncomeAccountCode(tx, companyID), Credit: gain, Description: desc})
	}
	if loss > 0 {
		entries = append(entries, services.JournalEntryParam{AccountCode: services.ResolveSettingAccountCode(tx, companyID, "item_out_expense", "6-4000", "Beban Item Keluar / Pemusnahan / Selisih Stok", "EXPENSE", "OPERATING_EXPENSE", "DEBIT"), Debit: loss, Description: desc},
			services.JournalEntryParam{AccountCode: inventory, Credit: loss, Description: desc})
	}
	if len(entries) == 0 {
		return nil
	}
	_, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: branchID, Date: date,
		RefType: refType, RefNo: refNo, Description: desc, CreatedBy: userID, Entries: entries})
	return err
}

// ReceiveTransfer: POST /inventory/transfers/:id/receive {items:[{id, received_qty}], shortage_action, notes}
func (h *InventoryHandler) ReceiveTransfer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Items []struct {
			ID          uuid.UUID `json:"id"`
			ReceivedQty float64   `json:"received_qty"`
		} `json:"items" binding:"required"`
		ShortageAction string `json:"shortage_action"`
		Notes          string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data penerimaan tidak valid", err.Error())
		return
	}
	notes := strings.TrimSpace(req.Notes)
	if len([]rune(notes)) > 200 {
		utils.SendError(c, http.StatusBadRequest, "Keterangan maksimal 200 huruf", nil)
		return
	}
	var t models.WarehouseTransfer
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&t).Error; err != nil {
			return err
		}
		if t.Status != transferSent {
			return docErr("Transfer ini sudah diterima atau dibatalkan")
		}
		to, err := companyWarehouse(tx, companyID, t.ToWarehouseID)
		if err != nil {
			return err
		}
		if !inViewBranches(c, to.BranchID) {
			return docErr("Penerimaan dilakukan dari cabang gudang tujuan (" + to.Name + ")")
		}
		received := map[uuid.UUID]float64{}
		for _, it := range req.Items {
			received[it.ID] = it.ReceivedQty
		}
		return receiveTransfer(tx, c, &t, received, req.ShortageAction, notes)
	})
	if ok {
		utils.SendSuccess(c, "Transfer "+t.TransferNo+" diterima, stok gudang tujuan bertambah", t)
	}
}

// checkBatchED: nomor batch yang sama di satu gudang harus ber-ED sama, supaya ED tidak tertimpa diam-diam.
func checkBatchED(tx *gorm.DB, warehouseID, productID uuid.UUID, name, batch string, exp time.Time) error {
	var b models.ProductBatch
	res := tx.Where("warehouse_id = ? AND product_id = ? AND batch_number = ?", warehouseID, productID, batch).Limit(1).Find(&b)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 && b.CurrentQty > 0 && !sameDay(b.ExpiredDate, exp) {
		return docErr(fmt.Sprintf("%s batch %s di gudang ini tercatat ED %s, bukan %s. Samakan dulu ED-nya di menu Obat Kadaluarsa (ED).",
			name, batch, b.ExpiredDate.Format("02/01/2006"), exp.Format("02/01/2006")))
	}
	return nil
}

func addOrderReceived(tx *gorm.DB, orderID *uuid.UUID, productID uuid.UUID, qty float64) error {
	if orderID == nil {
		return nil
	}
	return tx.Exec(`UPDATE item_transfer_order_items SET received_qty = GREATEST(received_qty + ?::numeric, 0)
		WHERE transfer_order_id = ? AND product_id = ? AND deleted_at IS NULL`, qty, *orderID, productID).Error
}

func syncTransferOrder(tx *gorm.DB, orderID *uuid.UUID, delta float64) error {
	if orderID == nil {
		return nil
	}
	var o models.ItemTransferOrder
	if err := tx.First(&o, "id = ?", *orderID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	received := max(o.ReceivedQty+delta, 0)
	status, process := "PENDING", "BELUM"
	if received+qtyEps >= o.TotalQty {
		status, process = "COMPLETED", "SELESAI"
	} else if received > 0 {
		status, process = "IN_PROGRESS", "SEBAGIAN"
	}
	return tx.Model(&o).Updates(map[string]interface{}{"received_qty": received, "status": status, "process_status": process}).Error
}

// DeleteTransfer membatalkan transfer: batch yang sama ditarik dari gudang tujuan dan kembali ke gudang asal.
func (h *InventoryHandler) DeleteTransfer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	reason, ok := cancelReason(c)
	if !ok {
		return
	}
	var t models.WarehouseTransfer
	ok = stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&t).Error; err != nil {
			return err
		}
		if t.Status == docCancelled {
			return docErr("Transfer ini sudah dibatalkan")
		}
		var items []models.WarehouseTransferItem
		if err := tx.Where("transfer_id = ?", t.ID).Order("product_id").Find(&items).Error; err != nil {
			return err
		}
		note := "Pembatalan Transfer " + t.TransferNo + ": " + reason
		var kept float64
		for _, it := range items {
			// Yang kembali ke gudang asal: seluruh kiriman, kecuali selisih yang sudah dikembalikan saat diterima
			back := it.Qty
			if t.Status == transferReceived && t.ShortageAction == shortageReturn {
				back = it.ReceivedQty
			}
			p := services.StockMutationParams{CompanyID: companyID, BranchID: t.BranchID, ProductID: it.ProductID, DocNo: t.TransferNo, UnitCost: it.Cost,
				BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, Notes: note, CreatedBy: userID}
			if t.Status == transferReceived && it.ReceivedQty > 0 {
				out := p
				out.WarehouseID, out.DocType, out.MovementType, out.Qty, out.StrictBatch, out.ReverseAtCost, out.RespectHold = t.ToWarehouseID, "TRANSFER_OUT", "OUT", it.ReceivedQty, true, true, true
				if _, err := moveStock(tx, out); err != nil {
					return docErr("Transfer tidak bisa dibatalkan karena barangnya sudah terpakai atau dikarantina di gudang tujuan. " + err.Error())
				}
			}
			if back <= qtyEps {
				continue
			}
			kept += back
			in := p
			in.WarehouseID, in.DocType, in.MovementType, in.Qty, in.ExactBatch = t.FromWarehouseID, "TRANSFER_IN", "IN", back, true
			if _, err := moveStock(tx, in); err != nil {
				return err
			}
			if err := addOrderReceived(tx, t.TransferOrderID, it.ProductID, -back); err != nil {
				return err
			}
		}
		if err := syncTransferOrder(tx, t.TransferOrderID, -kept); err != nil {
			return err
		}
		if err := reverseJournal(tx, companyID, userID, "TRANSFER_LOSS", t.TransferNo, "TRANSFER_LOSS_VOID", "Pembatalan selisih transfer "+t.TransferNo); err != nil {
			return err
		}
		return tx.Model(&t).Updates(cancelFields(c, reason)).Error
	})
	if ok {
		utils.SendSuccess(c, "Transfer "+t.TransferNo+" dibatalkan, stok kembali ke gudang asal", nil)
	}
}

// ==========================================
// SALDO AWAL
// ==========================================

type openingInput struct {
	Qty         float64 `json:"qty" binding:"required"`
	UnitPrice   float64 `json:"unit_price"`
	BatchNumber string  `json:"batch_number"`
	ExpiredDate string  `json:"expired_date"`
	Notes       string  `json:"notes"`
}

func (in *openingInput) check() (*time.Time, error) {
	in.BatchNumber = strings.TrimSpace(in.BatchNumber)
	exp := parseDateStrPtr(&in.ExpiredDate)
	if in.BatchNumber == "" || exp == nil {
		return nil, docErr("No. Batch dan Tanggal Kedaluwarsa (ED) wajib diisi")
	}
	if in.Qty <= 0 || in.UnitPrice < 0 {
		return nil, docErr("Jumlah harus lebih dari 0 dan harga tidak boleh minus")
	}
	return exp, nil
}

// moveOpening mencatat stok saldo awal masuk (IN) atau ditarik kembali (OUT) pada batch-nya.
func moveOpening(tx *gorm.DB, e *models.InitialStockEntry, dir string, qty float64, note string, userID uuid.UUID) error {
	out := dir == "OUT"
	if !out && e.ExpiredDate != nil {
		if err := checkBatchED(tx, e.WarehouseID, e.ProductID, e.ProductName, e.BatchNumber, *e.ExpiredDate); err != nil {
			return err
		}
	}
	_, err := moveStock(tx, services.StockMutationParams{CompanyID: e.CompanyID, BranchID: e.BranchID, WarehouseID: e.WarehouseID, ProductID: e.ProductID,
		DocType: "OPENING", DocNo: e.DocNo, MovementType: dir, Qty: qty, UnitCost: e.UnitPrice, BatchNumber: e.BatchNumber, ExpiredDate: e.ExpiredDate,
		Notes: note, CreatedBy: userID, StrictBatch: out, ReverseAtCost: out, RespectHold: out, ExactBatch: !out})
	if err == nil && !out {
		services.AssignExpiryBarcode(tx, e.WarehouseID, e.ProductID, e.BatchNumber, e.ExpiredDate)
	}
	return err
}

func (h *InventoryHandler) CreateInitialStock(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id" binding:"required"`
		ProductID   uuid.UUID `json:"product_id" binding:"required"`
		Date        *string   `json:"date"`
		openingInput
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data saldo awal tidak lengkap", err.Error())
		return
	}
	var entry models.InitialStockEntry
	ok := stockTx(c, func(tx *gorm.DB) error {
		exp, err := req.check()
		if err != nil {
			return err
		}
		wh, err := companyWarehouse(tx, companyID, req.WarehouseID)
		if err != nil {
			return err
		}
		p, err := companyProduct(tx, companyID, req.ProductID)
		if err != nil {
			return err
		}
		no, err := services.GenerateDocNumber(tx, companyID, "SA")
		if err != nil {
			return err
		}
		entry = models.InitialStockEntry{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name,
			WarehouseName: wh.Name, Date: docDate(req.Date), Qty: req.Qty, UnitID: p.BaseUnitID, UnitName: baseUnitName(&p), UnitPrice: req.UnitPrice,
			TotalPrice: round2(req.Qty * req.UnitPrice), Notes: req.Notes, DocNo: no, BatchNumber: req.BatchNumber, ExpiredDate: exp, Status: "POSTED",
			CreatedBy: userID, CreatedByName: c.GetString("username")}
		if err := tx.Create(&entry).Error; err != nil {
			return err
		}
		return moveOpening(tx, &entry, "IN", entry.Qty, "Saldo Awal Item", userID)
	})
	if ok {
		utils.SendCreated(c, "Saldo awal item berhasil disimpan", entry)
	}
}

func lockOpening(tx *gorm.DB, c *gin.Context, e *models.InitialStockEntry) error {
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", c.Param("id"), c.MustGet("company_id").(uuid.UUID)).First(e).Error; err != nil {
		return err
	}
	if e.Status == docCancelled {
		return docErr("Saldo awal ini sudah dibatalkan")
	}
	return nil
}

// UpdateInitialStock: bila batch, ED & harga tetap, hanya selisih jumlah yang dibukukan. Selain itu saldo lama
// ditarik penuh lalu dimasukkan ulang, sehingga hanya bisa selama stoknya belum terpakai.
func (h *InventoryHandler) UpdateInitialStock(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req openingInput
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	var entry models.InitialStockEntry
	ok := stockTx(c, func(tx *gorm.DB) error {
		exp, err := req.check()
		if err != nil {
			return err
		}
		if err := lockOpening(tx, c, &entry); err != nil {
			return err
		}
		const note = "Koreksi Saldo Awal"
		old := entry
		entry.Qty, entry.UnitPrice, entry.TotalPrice = req.Qty, req.UnitPrice, round2(req.Qty*req.UnitPrice)
		entry.BatchNumber, entry.ExpiredDate = req.BatchNumber, exp
		if req.Notes != "" {
			entry.Notes = req.Notes
		}
		same := old.BatchNumber == entry.BatchNumber && old.ExpiredDate != nil && sameDay(*old.ExpiredDate, *exp) && old.UnitPrice == entry.UnitPrice
		switch diff := entry.Qty - old.Qty; {
		case same && diff > 0:
			err = moveOpening(tx, &entry, "IN", diff, note, userID)
		case same && diff < 0:
			err = moveOpening(tx, &entry, "OUT", -diff, note, userID)
		case !same:
			if err = moveOpening(tx, &old, "OUT", old.Qty, note, userID); err != nil {
				return docErr("Batch, ED, atau harga tidak bisa diubah karena stoknya sudah terpakai. " + err.Error())
			}
			err = moveOpening(tx, &entry, "IN", entry.Qty, note, userID)
		}
		if err != nil {
			return err
		}
		return tx.Omit(clause.Associations).Save(&entry).Error
	})
	if ok {
		utils.SendSuccess(c, "Saldo awal berhasil diperbarui", entry)
	}
}

// DeleteInitialStock membatalkan saldo awal; datanya tetap tersimpan sebagai dibatalkan.
func (h *InventoryHandler) DeleteInitialStock(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	reason, ok := cancelReason(c)
	if !ok {
		return
	}
	ok = stockTx(c, func(tx *gorm.DB) error {
		var entry models.InitialStockEntry
		if err := lockOpening(tx, c, &entry); err != nil {
			return err
		}
		if err := moveOpening(tx, &entry, "OUT", entry.Qty, "Pembatalan Saldo Awal: "+reason, userID); err != nil {
			return docErr("Saldo awal tidak bisa dibatalkan karena stoknya sudah terpakai. " + err.Error())
		}
		return tx.Model(&entry).Updates(cancelFields(c, reason)).Error
	})
	if ok {
		utils.SendSuccess(c, "Saldo awal dibatalkan, stok dikurangi kembali", nil)
	}
}
