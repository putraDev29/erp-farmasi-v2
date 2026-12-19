package handlers

// Pemeriksaan ulang aturan farmasi saat dokumen diubah / diproses, dan izin supplier (PBF, CDOB, SIPA).

import (
	"fmt"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// docSaleLines membaca isi dokumen yang tersimpan di transaksi ini (sesudah diubah).
func docSaleLines(tx *gorm.DB, table, fk string, id uuid.UUID) ([]saleLine, error) {
	var rows []saleLine
	err := tx.Table(table).Select("product_id, qty, unit_price, discount").Where(fk+" = ? AND deleted_at IS NULL", id).Scan(&rows).Error
	return rows, err
}

// checkSalesOrderRules: izin, golongan obat, SP khusus, dan plafon untuk isi SO saat ini. newCredit 0 = plafon tidak diperiksa.
func checkSalesOrderRules(tx *gorm.DB, so *models.SalesOrder, newCredit float64) string {
	lines, err := docSaleLines(tx, "sales_order_items", "sales_order_id", so.ID)
	if err != nil {
		return "Gagal memeriksa aturan obat. Coba lagi."
	}
	return checkPBFSale(tx, so.CompanyID, so.CustomerID, lines, so.CustomerSPType, so.CustomerSPNumber, newCredit, nil)
}

// checkSaleRules: sama untuk faktur, ditambah aturan resep untuk pelanggan umum unit Apotek.
func checkSaleRules(tx *gorm.DB, sale *models.Sale, newCredit float64) string {
	lines, err := docSaleLines(tx, "sale_items", "sale_id", sale.ID)
	if err != nil {
		return "Gagal memeriksa aturan obat. Coba lagi."
	}
	if msg := checkPBFSale(tx, sale.CompanyID, sale.CustomerID, lines, sale.CustomerSPType, sale.CustomerSPNumber, newCredit, &sale.ID); msg != "" {
		return msg
	}
	items := make([]CheckoutItem, 0, len(lines))
	for _, l := range lines {
		items = append(items, CheckoutItem{ProductID: l.ProductID, Qty: l.Qty})
	}
	docs := []uuid.UUID{sale.ID}
	if sale.SalesOrderID != nil {
		docs = append(docs, *sale.SalesOrderID)
	}
	return checkRetailRx(tx, sale.CompanyID, sale.CustomerID, false, items, docs...)
}

// creditIncrease: plafon hanya diperiksa bila edit menambah piutang atau mengganti pelanggan,
// supaya nota lama tetap bisa dikurangi isinya walau plafon sudah penuh.
func creditIncrease(custChanged bool, before, after float64) float64 {
	if custChanged || after > before+0.009 {
		return after
	}
	return 0
}

// supplierLicenseMsg: izin yang sudah habis (kosong = tidak ada). Tanggal yang belum diisi tidak menolak.
func supplierLicenseMsg(s *models.Supplier, today time.Time) string {
	for _, l := range []struct {
		name string
		exp  *time.Time
	}{{"Izin PBF", s.PBFLicenseExpiryDate}, {"Sertifikat CDOB", s.CDOBLicenseExpiryDate}, {"SIPA Apoteker", s.APJSIPAExpiryDate}} {
		if l.exp != nil && l.exp.Before(today) {
			return fmt.Sprintf("%s supplier %s sudah habis berlaku sejak %s. Perbarui data izin di master supplier sebelum memesan.", l.name, s.Name, l.exp.Format("02-01-2006"))
		}
	}
	return ""
}

// checkSupplierLicense menolak pesanan ke supplier yang izinnya sudah habis.
func checkSupplierLicense(db *gorm.DB, companyID uuid.UUID, ids ...uuid.UUID) string {
	var rows []models.Supplier
	if err := db.Where("company_id = ? AND id IN ?", companyID, ids).Order("name").Find(&rows).Error; err != nil {
		return "Gagal memeriksa izin supplier. Coba lagi."
	}
	today := time.Now().Truncate(24 * time.Hour)
	for i := range rows {
		if msg := supplierLicenseMsg(&rows[i], today); msg != "" {
			return msg
		}
	}
	return ""
}
