package services

import (
	"math"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// syncRack: menjaga stok per rak setelah mutasi. total = saldo gudang sesudah mutasi (satuan dasar).
// Barang masuk (pembelian / item masuk) menambah rak satuan yang dibeli bila satuan itu punya rak.
// Barang keluar dengan RackUnitID mengurangi rak satuan itu. Apa pun jalurnya, jumlah di rak tidak pernah
// melebihi saldo: kelebihannya diambil dari satuan terkecil dulu; kemasan besar yang terpakai sebagian
// dianggap dibuka, sisanya menjadi "Belum ditempatkan".
func syncRack(tx *gorm.DB, p StockMutationParams, total float64) error {
	if p.MovementType == "IN" && p.RackUnitID != nil && (p.DocType == "PURCHASE" || p.DocType == "ITEM_IN") {
		if err := receiveToRack(tx, p); err != nil {
			return err
		}
	}
	var rows []models.RackStock
	if err := tx.Where("warehouse_id = ? AND product_id = ?", p.WarehouseID, p.ProductID).Find(&rows).Error; err != nil || len(rows) == 0 {
		return err
	}
	var convs []models.UnitConversion
	if err := tx.Where("product_id = ?", p.ProductID).Find(&convs).Error; err != nil {
		return err
	}
	mult := map[uuid.UUID]float64{}
	for _, c := range convs {
		mult[c.FromUnitID] = c.Multiplier
	}
	before := make([]float64, len(rows))
	for i, r := range rows {
		before[i] = r.Qty
	}
	if p.MovementType == "OUT" && p.RackUnitID != nil {
		for i := range rows {
			if rows[i].UnitID == *p.RackUnitID {
				rows[i].Qty -= math.Min(rows[i].Qty, p.Qty)
			}
		}
	}
	FitRacks(rows, mult, total)
	for i := range rows {
		if math.Abs(rows[i].Qty-before[i]) > 0.00001 {
			if err := tx.Model(&rows[i]).Update("qty", rows[i].Qty).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// receiveToRack: p.Qty sudah dalam satuan dasar. Satuan tanpa rak → tetap "Belum ditempatkan".
func receiveToRack(tx *gorm.DB, p StockMutationParams) error {
	var labelled bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM products WHERE id = @p AND base_unit_id = @u AND TRIM(COALESCE(rack, '')) <> '')
		OR EXISTS (SELECT 1 FROM unit_racks WHERE product_id = @p AND unit_id = @u AND TRIM(rack) <> '' AND deleted_at IS NULL)`,
		map[string]interface{}{"p": p.ProductID, "u": *p.RackUnitID}).Scan(&labelled).Error; err != nil || !labelled {
		return err
	}
	res := tx.Model(&models.RackStock{}).Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", p.WarehouseID, p.ProductID, *p.RackUnitID).
		Update("qty", gorm.Expr("qty + ?", p.Qty))
	if res.Error != nil || res.RowsAffected > 0 {
		return res.Error
	}
	return tx.Create(&models.RackStock{WarehouseID: p.WarehouseID, ProductID: p.ProductID, UnitID: *p.RackUnitID, Qty: p.Qty}).Error
}

// FitRacks mengurangi isi rak sampai jumlahnya tidak melebihi total. mult: isi tiap satuan (kosong = satuan dasar).
func FitRacks(rows []models.RackStock, mult map[uuid.UUID]float64, total float64) {
	over := -math.Max(total, 0)
	order := make([]int, len(rows))
	for i := range rows {
		over += rows[i].Qty
		order[i] = i
	}
	size := func(i int) float64 { return math.Max(mult[rows[i].UnitID], 1) }
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && size(order[j]) < size(order[j-1]); j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	for _, i := range order {
		if over <= 0.00001 {
			return
		}
		take := over
		if m := size(i); m > 1 {
			take = math.Ceil(over/m-0.00001) * m
		}
		take = math.Min(take, rows[i].Qty)
		rows[i].Qty -= take
		over -= take
	}
}
