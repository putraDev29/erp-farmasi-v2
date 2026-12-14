package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Berat barang. Master item menyimpan berat 1 satuan terkecil (gram). Setiap baris transaksi mencatat berat
// 1 satuan transaksinya (UnitWeight) saat dibuat, jadi dokumen lama tidak berubah bila berat di master diganti.
// Berat baris = qty × UnitWeight; 0 = berat item belum diisi. Semua berat dalam gram.

// DocWeight: total berat dokumen, dihitung dari Items saat dibaca (tidak disimpan).
type DocWeight struct {
	TotalWeight   float64 `gorm:"-" json:"total_weight"`
	WeightMissing int     `gorm:"-" json:"weight_missing"` // jumlah baris yang beratnya belum diisi
}

func (w *DocWeight) add(qty, unitWeight float64) {
	w.TotalWeight += qty * unitWeight
	if unitWeight <= 0 && qty > 0 {
		w.WeightMissing++
	}
}

// unitWeightSQL: berat 1 satuan transaksi dari master (alias p = products, unit = kolom satuan baris).
func unitWeightSQL(unit string) string {
	return `p.weight * CASE WHEN p.base_unit_id IS NULL OR p.base_unit_id = ` + unit + ` THEN 1
		ELSE COALESCE((SELECT uc.multiplier FROM unit_conversions uc WHERE uc.product_id = p.id AND uc.from_unit_id = ` + unit + `
			AND uc.deleted_at IS NULL AND uc.multiplier > 0 LIMIT 1), 1) END`
}

// setUnitWeight: dokumen yang disimpan ulang (baris lama dihapus lalu dibuat lagi) tetap memakai berat semula
// untuk item & satuan yang sama; baris yang benar-benar baru memakai berat master saat ini.
func setUnitWeight(tx *gorm.DB, w *float64, table, docCol string, docID, productID, unitID uuid.UUID) {
	if *w > 0 {
		return
	}
	db := tx.Session(&gorm.Session{NewDB: true})
	db.Raw("SELECT unit_weight FROM "+table+" WHERE "+docCol+" = ? AND product_id = ? AND unit_id = ? AND unit_weight > 0 ORDER BY created_at DESC LIMIT 1",
		docID, productID, unitID).Scan(w)
	if *w <= 0 {
		db.Raw("SELECT "+unitWeightSQL("?")+" FROM products p WHERE p.id = ?", unitID, unitID, productID).Scan(w)
	}
}

var weightTables = []string{"sales_order_items", "sale_items", "sales_return_items", "purchase_order_items", "purchase_items", "purchase_return_items"}

// FillMissingWeights melengkapi baris transaksi yang beratnya masih kosong setelah berat item diisi di master.
// Baris yang sudah punya berat tidak diubah. Tanpa productIDs = semua item.
func FillMissingWeights(tx *gorm.DB, productIDs ...uuid.UUID) error {
	for _, t := range weightTables {
		q := "UPDATE " + t + " i SET unit_weight = " + unitWeightSQL("i.unit_id") + " FROM products p WHERE p.id = i.product_id AND i.unit_weight = 0 AND p.weight > 0"
		var args []interface{}
		if len(productIDs) > 0 {
			q += " AND p.id IN ?"
			args = append(args, productIDs)
		}
		if err := tx.Exec(q, args...).Error; err != nil {
			return err
		}
	}
	return nil
}

func (i *SalesOrderItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "sales_order_items", "sales_order_id", i.SalesOrderID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

func (i *SaleItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "sale_items", "sale_id", i.SaleID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

func (i *SalesReturnItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "sales_return_items", "sales_return_id", i.SalesReturnID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

func (i *PurchaseOrderItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "purchase_order_items", "purchase_order_id", i.PurchaseOrderID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

func (i *PurchaseItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "purchase_items", "purchase_id", i.PurchaseID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

func (i *PurchaseReturnItem) BeforeCreate(tx *gorm.DB) error {
	setUnitWeight(tx, &i.UnitWeight, "purchase_return_items", "purchase_return_id", i.PurchaseReturnID, i.ProductID, i.UnitID)
	return i.BaseModel.BeforeCreate(tx)
}

// AfterFind berjalan setelah Preload("Items"), jadi total selalu sesuai baris yang dibaca.

func (d *SalesOrder) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}

func (d *Sale) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}

func (d *SalesReturn) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}

func (d *PurchaseOrder) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}

func (d *Purchase) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}

func (d *PurchaseReturn) AfterFind(*gorm.DB) error {
	d.DocWeight = DocWeight{}
	for _, i := range d.Items {
		d.add(i.Qty, i.UnitWeight)
	}
	return nil
}
