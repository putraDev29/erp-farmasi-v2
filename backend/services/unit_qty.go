package services

// Stok selalu disimpan dalam satuan dasar. Jalur transaksi yang memakai satuan lain (Box, Strip, dst.)
// cukup mengisi StockMutationParams.UnitID; konversinya dilakukan di MutateStockWithBatches.

import (
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UnitMultiplier: isi satu satuan dalam satuan dasar (1 bila satuan dasar / tidak dikenal).
func UnitMultiplier(tx *gorm.DB, productID, unitID uuid.UUID) float64 {
	var m float64
	tx.Raw(`SELECT COALESCE((SELECT uc.multiplier FROM unit_conversions uc JOIN products p ON p.id = uc.product_id
		WHERE uc.product_id = ? AND uc.from_unit_id = ? AND uc.from_unit_id IS DISTINCT FROM p.base_unit_id
			AND uc.deleted_at IS NULL AND uc.multiplier > 0 LIMIT 1), 1)`, productID, unitID).Scan(&m)
	if m <= 0 {
		return 1
	}
	return m
}

// MovedLine: stok (satuan dasar) yang benar-benar bergerak untuk satu dokumen, per obat & batch.
type MovedLine struct {
	ProductID   uuid.UUID
	BatchNumber string
	ExpiredDate *time.Time
	Qty         float64
	Cost        float64 // HPP per satuan dasar saat bergerak
}

// MovedByDoc: sisa pergerakan arah dir ("IN" / "OUT") sebuah dokumen, sesudah dikurangi arah sebaliknya.
// Dipakai pembatalan supaya yang dibalik persis yang pernah bergerak, termasuk transaksi lama.
func MovedByDoc(tx *gorm.DB, companyID, warehouseID uuid.UUID, docNo, dir string) ([]MovedLine, error) {
	var rows []MovedLine
	err := tx.Model(&models.StockMovement{}).
		Select(`product_id, batch_number, MAX(expired_date) AS expired_date,
			SUM(CASE WHEN movement_type = ? THEN qty ELSE -qty END) AS qty,
			COALESCE(SUM(total_cost) FILTER (WHERE movement_type = ?) / NULLIF(SUM(qty) FILTER (WHERE movement_type = ?), 0), 0) AS cost`, dir, dir, dir).
		Where("company_id = ? AND warehouse_id = ? AND doc_no = ?", companyID, warehouseID, docNo).
		Group("product_id, batch_number").Having("SUM(CASE WHEN movement_type = ? THEN qty ELSE -qty END) > 0.00001", dir).
		Scan(&rows).Error
	return rows, err
}
