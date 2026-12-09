package handlers

import (
	"errors"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Pesanan batal yang diisi ulang lalu diproses memakai faktur lamanya lagi (nomor & ID sama), bukan faktur baru.

// cancelledSaleOfOrderTx: faktur batal terakhir milik SO ini (nil bila tidak ada).
func cancelledSaleOfOrderTx(tx *gorm.DB, so *models.SalesOrder) (*models.Sale, error) {
	var rows []models.Sale
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND sales_order_id = ? AND status IN ('CANCELLED', 'BATAL')", so.CompanyID, so.ID).
		Order("COALESCE(reactivated_at, created_at) DESC").Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// reactivateSaleTx menimpa faktur batal `old` dengan isi `next` (dibuat dari SO). Semua jejak proses lama
// (picker, checker, cetak, kirim, grup) kembali kosong; catatan pembatalan & log tetap tersimpan.
func reactivateSaleTx(tx *gorm.DB, old, next *models.Sale, userID uuid.UUID) error {
	if old.WarehouseID != next.WarehouseID {
		var n int64
		if err := tx.Model(&models.SaleItemCancel{}).Where("sale_id = ? AND status <> 'SELESAI' AND picked_qty > 0", old.ID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return errors.New("barang faktur " + old.InvoiceNo + " yang dibatalkan belum dikembalikan ke rak, jadi gudangnya belum bisa diganti")
		}
	}
	now := time.Now()
	next.BaseModel = old.BaseModel
	next.BranchID, next.Channel, next.CreatedBy, next.ComputerName = old.BranchID, old.Channel, old.CreatedBy, old.ComputerName
	next.OriginPurchaseID, next.TaxInvoiceNo = old.OriginPurchaseID, old.TaxInvoiceNo
	next.FulfillmentCashAccount = old.FulfillmentCashAccount
	next.UpdatedBy, next.ReactivatedAt = &userID, &now
	if err := tx.Omit(clause.Associations).Save(next).Error; err != nil {
		return err
	}
	if err := tx.Where("sale_id = ?", old.ID).Delete(&models.SaleItem{}).Error; err != nil {
		return err
	}
	// Permintaan cetak dari proses lama tidak boleh tercetak lagi
	if err := tx.Model(&models.FakturPrintJob{}).Where("sale_id = ? AND status IN ('ANTRI', 'PROSES')", old.ID).
		Updates(map[string]interface{}{"status": "GAGAL", "error": "Faktur dibatalkan lalu diaktifkan kembali"}).Error; err != nil {
		return err
	}
	ffLog(tx, next.CompanyID, next.ID, nil, "ADMIN", "REACTIVATE", "", "", 0, "Faktur batal diaktifkan kembali dari Pesanan Penjualan", userID)
	return nil
}
