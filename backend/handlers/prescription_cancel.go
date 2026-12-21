package handlers

// Pembatalan resep: resep & faktur tetap tersimpan berstatus batal, stok kembali ke batch asal,
// jurnal dan kas dibalik dengan catatan baru, jatah iter dikembalikan.

import (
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

const rxCancelled = "BATAL"

// POST /prescriptions/:id/cancel {reason}
func (h *PharmacyHandler) CancelPrescription(c *gin.Context) {
	if !requireApotek(c) {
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
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	reason := truncRunes(strings.Join(strings.Fields(req.Reason), " "), 200)
	if len([]rune(reason)) < 5 {
		utils.SendError(c, http.StatusBadRequest, "Alasan pembatalan minimal 5 huruf", nil)
		return
	}

	var rx models.Prescription
	status, msg := 0, ""
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		status, msg = cancelPrescriptionTx(tx, companyID, id, userID, reason, &rx)
		if status != 0 {
			return fmt.Errorf("%s", msg)
		}
		return nil
	})
	if err != nil {
		if status == 0 {
			status, msg = http.StatusInternalServerError, "Gagal membatalkan resep"
		}
		utils.SendError(c, status, msg, nil)
		return
	}
	utils.SendSuccess(c, "Resep "+rx.PrescriptionNo+" dibatalkan. Stok, jurnal, dan kas sudah dikembalikan.", rx)
}

func cancelPrescriptionTx(tx *gorm.DB, companyID, id, userID uuid.UUID, reason string, rx *models.Prescription) (int, string) {
	lock := clause.Locking{Strength: "UPDATE"}
	if tx.Clauses(lock).Where("id = ? AND company_id = ?", id, companyID).First(rx).Error != nil {
		return http.StatusNotFound, "Resep tidak ditemukan"
	}
	if rx.Status == rxCancelled {
		return http.StatusBadRequest, "Resep " + rx.PrescriptionNo + " sudah dibatalkan."
	}
	if rx.IterUsed > 0 {
		return http.StatusBadRequest, "Resep ini sudah ditebus ulang (iter). Batalkan tebusan iter-nya dulu."
	}
	if rx.SaleID == nil {
		return http.StatusBadRequest, "Faktur resep tidak ditemukan"
	}
	var sale models.Sale
	if tx.Clauses(lock).Where("id = ? AND company_id = ?", *rx.SaleID, companyID).First(&sale).Error != nil {
		return http.StatusBadRequest, "Faktur resep tidak ditemukan"
	}
	if isCancelledStatus(sale.Status) {
		return http.StatusBadRequest, "Faktur " + sale.InvoiceNo + " sudah dibatalkan."
	}
	var n int64
	if err := tx.Model(&models.SalesReturn{}).
		Where("company_id = ? AND status NOT IN ('CANCELLED', 'DITOLAK') AND (sale_id = ? OR id IN (SELECT sales_return_id FROM sales_return_items WHERE original_invoice_no = ? AND deleted_at IS NULL))", companyID, sale.ID, sale.InvoiceNo).
		Count(&n).Error; err != nil {
		return http.StatusInternalServerError, "Gagal memeriksa retur"
	}
	if n > 0 {
		return http.StatusBadRequest, "Faktur " + sale.InvoiceNo + " sudah punya retur penjualan, resep tidak bisa dibatalkan."
	}
	if err := tx.Model(&models.CustomerPaymentDetail{}).Where("sale_id = ?", sale.ID).Count(&n).Error; err != nil {
		return http.StatusInternalServerError, "Gagal memeriksa pembayaran"
	}
	if n > 0 {
		return http.StatusBadRequest, "Faktur " + sale.InvoiceNo + " sudah dibayar lewat Bayar Piutang. Hapus pembayarannya dulu."
	}

	// Stok kembali ke batch asal
	var items []models.SaleItem
	if err := tx.Where("sale_id = ?", sale.ID).Find(&items).Error; err != nil {
		return http.StatusInternalServerError, "Gagal membaca obat resep"
	}
	back, errBack := saleStockToReturn(tx, companyID, sale.WarehouseID, sale.InvoiceNo, items)
	if errBack != nil {
		return http.StatusInternalServerError, "Gagal membaca pergerakan stok"
	}
	for _, it := range back {
		if _, err := services.MutateStock(tx, services.StockMutationParams{
			CompanyID: companyID, BranchID: sale.BranchID, WarehouseID: sale.WarehouseID, ProductID: it.ProductID,
			DocType: "SALE_VOID", DocNo: sale.InvoiceNo, MovementType: "IN", Qty: it.Qty, UnitCost: it.Cost,
			BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, ExactBatch: true,
			Notes: fmt.Sprintf("Batal resep %s: %s", rx.PrescriptionNo, reason), CreatedBy: userID,
		}); err != nil {
			return http.StatusBadRequest, "Gagal mengembalikan stok: " + err.Error()
		}
	}

	if status, msg := reverseSaleBooksTx(tx, &sale, userID, "Batal resep "+rx.PrescriptionNo+": "+reason); status != 0 {
		return status, msg
	}

	if err := tx.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(map[string]interface{}{
		"status": "CANCELLED", "remaining_amount": 0, "updated_by": userID,
		"notes": strings.TrimSpace(sale.Notes + "\nDIBATALKAN: " + reason),
	}).Error; err != nil {
		return http.StatusInternalServerError, "Gagal membatalkan faktur"
	}
	if rx.OriginalID != nil {
		if err := tx.Model(&models.Prescription{}).Where("id = ? AND company_id = ? AND iter_used > 0", *rx.OriginalID, companyID).
			Update("iter_used", gorm.Expr("iter_used - 1")).Error; err != nil {
			return http.StatusInternalServerError, "Gagal mengembalikan iter"
		}
	}
	rx.Status = rxCancelled
	rx.Notes = strings.TrimSpace(rx.Notes + "\nDIBATALKAN: " + reason)
	if err := tx.Model(&models.Prescription{}).Where("id = ?", rx.ID).
		Updates(map[string]interface{}{"status": rx.Status, "notes": rx.Notes}).Error; err != nil {
		return http.StatusInternalServerError, "Gagal membatalkan resep"
	}
	return 0, ""
}

// reverseSaleBooksTx membuat jurnal pembalik dan kas keluar untuk satu faktur. Catatan aslinya tidak dihapus.
func reverseSaleBooksTx(tx *gorm.DB, sale *models.Sale, userID uuid.UUID, desc string) (int, string) {
	var rows []struct {
		Code          string
		Debit, Credit float64
	}
	if err := tx.Raw(`SELECT a.code, SUM(e.debit) AS debit, SUM(e.credit) AS credit FROM journal_entries e
		JOIN journals j ON j.id = e.journal_id JOIN accounts a ON a.id = e.account_id
		WHERE j.company_id = ? AND j.ref_type = 'SALE' AND j.ref_no = ? AND j.deleted_at IS NULL AND e.deleted_at IS NULL
		GROUP BY a.code ORDER BY a.code`, sale.CompanyID, sale.InvoiceNo).Scan(&rows).Error; err != nil {
		return http.StatusInternalServerError, "Gagal membaca jurnal faktur"
	}
	if len(rows) > 0 {
		entries := make([]services.JournalEntryParam, 0, len(rows)*2)
		for _, r := range rows {
			entries = append(entries, services.JournalEntryParam{AccountCode: r.Code, Debit: r.Credit, Credit: r.Debit, Description: desc})
		}
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID: sale.CompanyID, BranchID: sale.BranchID, Date: time.Now(), RefType: "SALE_VOID", RefNo: sale.InvoiceNo,
			Description: desc, CreatedBy: userID, Entries: entries,
		}); err != nil {
			return http.StatusInternalServerError, "Gagal membuat jurnal pembalik: " + err.Error()
		}
	}

	var ins []models.CashTransaction
	if err := tx.Where("company_id = ? AND type = 'IN' AND description LIKE ?", sale.CompanyID, "Penerimaan Kas/Bank Penjualan Faktur "+sale.InvoiceNo+" (%").Find(&ins).Error; err != nil {
		return http.StatusInternalServerError, "Gagal membaca kas faktur"
	}
	for _, in := range ins {
		no := services.GenerateCashTransactionNumber(tx, sale.CompanyID, "KASO", time.Now())
		if err := tx.Create(&models.CashTransaction{
			CompanyID: sale.CompanyID, BranchID: sale.BranchID, TrxNo: no, Date: time.Now(), Type: "OUT",
			AccountID: in.AccountID, OppositeAccID: in.OppositeAccID, Amount: in.Amount, PayeeRecipient: in.PayeeRecipient,
			Description: "Pengembalian " + sale.InvoiceNo + " - " + desc, CreatedBy: userID,
		}).Error; err != nil {
			return http.StatusInternalServerError, "Gagal mencatat kas keluar"
		}
	}
	return 0, ""
}
