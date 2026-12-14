package services

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Stok ditahan: nota yang sudah dikirim Admin ke Picker tetapi belum lulus cek Checker.
// Dihitung langsung dari nota (tidak disimpan), jadi lepas sendiri saat nota dibatalkan, direvisi,
// atau lulus cek (saat itulah stok benar-benar dipotong).

const holdFrom = ` FROM sale_items hsi JOIN sales hs ON hs.id = hsi.sale_id JOIN products hp ON hp.id = hsi.product_id
	WHERE hsi.deleted_at IS NULL AND hs.deleted_at IS NULL
	AND hs.fulfillment_status IN ('MENUNGGU_PICKING', 'PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK')`

// holdBaseQty: qty baris nota dalam satuan dasar (aturan konversi sama dengan ffUnitMultiplier).
const holdBaseQty = `hsi.qty * CASE WHEN hp.base_unit_id IS NULL OR hp.base_unit_id = hsi.unit_id THEN 1
	ELSE COALESCE((SELECT huc.multiplier FROM unit_conversions huc WHERE huc.product_id = hp.id AND huc.from_unit_id = hsi.unit_id
		AND huc.deleted_at IS NULL AND huc.multiplier > 0 LIMIT 1), 1) END`

// HeldStockSQL: subquery jumlah ditahan (satuan dasar) untuk kolom produk & syarat tambahan (alias nota: hs).
func HeldStockSQL(productCol, extra string) string {
	return "(SELECT COALESCE(SUM(" + holdBaseQty + "), 0)" + holdFrom + " AND hsi.product_id = " + productCol + extra + ")"
}

// HeldQty: jumlah ditahan satu obat di satu gudang, di luar nota exceptSaleID (uuid.Nil = semua nota).
func HeldQty(tx *gorm.DB, warehouseID, productID, exceptSaleID uuid.UUID) (float64, error) {
	var q float64
	err := tx.Raw("SELECT COALESCE(SUM("+holdBaseQty+"), 0)"+holdFrom+" AND hs.warehouse_id = ? AND hsi.product_id = ? AND hs.id <> ?",
		warehouseID, productID, exceptSaleID).Scan(&q).Error
	return q, err
}

// blockedExpr: bagian batch (alias xb) yang tidak boleh dijual: seluruhnya bila kedaluwarsa, selain itu sebatas yang dikarantina.
const blockedExpr = `CASE WHEN (xb.expired_date AT TIME ZONE 'Asia/Jakarta')::date < (now() AT TIME ZONE 'Asia/Jakarta')::date
	THEN xb.current_qty ELSE LEAST(xb.quarantine_qty, xb.current_qty) END`

// BlockedStockSQL: subquery stok kedaluwarsa & karantina untuk kolom produk & syarat tambahan (alias batch: xb).
func BlockedStockSQL(productCol, extra string) string {
	return "(SELECT COALESCE(SUM(" + blockedExpr + "), 0) FROM product_batches xb WHERE xb.deleted_at IS NULL AND xb.current_qty > 0 AND xb.product_id = " + productCol + extra + ")"
}

type HeldStock struct {
	WarehouseID uuid.UUID
	ProductID   uuid.UUID
	Qty         float64
}

// HeldByWarehouse: jumlah ditahan per gudang untuk beberapa obat sekaligus.
func HeldByWarehouse(tx *gorm.DB, productIDs []uuid.UUID) ([]HeldStock, error) {
	var rows []HeldStock
	if len(productIDs) == 0 {
		return rows, nil
	}
	err := tx.Raw("SELECT hs.warehouse_id, hsi.product_id, SUM("+holdBaseQty+") AS qty"+holdFrom+
		" AND hsi.product_id IN ? GROUP BY hs.warehouse_id, hsi.product_id", productIDs).Scan(&rows).Error
	return rows, err
}

// SaleBaseQty: total qty satu nota per obat dalam satuan dasar.
func SaleBaseQty(tx *gorm.DB, saleID uuid.UUID) (map[uuid.UUID]float64, error) {
	return docBaseQty(tx, "sale_items", "sale_id", saleID)
}

// OrderBaseQty: total qty satu Pesanan Penjualan per obat dalam satuan dasar.
func OrderBaseQty(tx *gorm.DB, orderID uuid.UUID) (map[uuid.UUID]float64, error) {
	return docBaseQty(tx, "sales_order_items", "sales_order_id", orderID)
}

func docBaseQty(tx *gorm.DB, table, fk string, id uuid.UUID) (map[uuid.UUID]float64, error) {
	var rows []HeldStock
	err := tx.Raw("SELECT hsi.product_id, SUM("+holdBaseQty+") AS qty FROM "+table+" hsi JOIN products hp ON hp.id = hsi.product_id WHERE hsi.deleted_at IS NULL AND hsi."+fk+" = ? GROUP BY hsi.product_id", id).Scan(&rows).Error
	out := make(map[uuid.UUID]float64, len(rows))
	for _, r := range rows {
		out[r.ProductID] = r.Qty
	}
	return out, err
}

// pickedByBatch: qty per batch yang sudah discan Picker (barang sudah diambil dari rak, belum dipotong).
func pickedByBatch(tx *gorm.DB, warehouseID, productID uuid.UUID) (map[string]float64, error) {
	var rows []struct {
		BatchNumber string
		Qty         float64
	}
	err := tx.Raw(`SELECT sp.batch_number, SUM(sp.base_qty) AS qty FROM sale_picks sp JOIN sales s ON s.id = sp.sale_id
		WHERE sp.deleted_at IS NULL AND s.deleted_at IS NULL AND sp.stage = 'PICK' AND s.warehouse_id = ? AND sp.product_id = ?
		AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK') GROUP BY sp.batch_number`, warehouseID, productID).Scan(&rows).Error
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		out[r.BatchNumber] = r.Qty
	}
	return out, err
}

// planBatchTake membagi qty keluar ke batch sesuai urutan. Batch yang sudah discan Picker dilewati dulu
// dan hanya dipakai bila batch lain tidak cukup.
func planBatchTake(current, picked []float64, qty float64) []float64 {
	take := make([]float64, len(current))
	for _, keepPicked := range []bool{true, false} {
		for i := range current {
			free := current[i] - take[i]
			if keepPicked {
				free -= picked[i]
			}
			if t := min(free, qty); t > 0 {
				take[i] += t
				qty -= t
			}
		}
	}
	return take
}
