package handlers

import (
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

// Monitoring ED per batch per gudang, termasuk stok lama yang belum punya data batch.

type expiryRow struct {
	ID             uuid.UUID  `json:"id"` // ID batch; untuk stok tanpa batch = ID saldo stok
	ProductID      uuid.UUID  `json:"product_id"`
	Code           string     `json:"code"`
	Barcode        string     `json:"barcode"`
	Name           string     `json:"name"`
	WarehouseName  string     `json:"warehouse_name"`
	BatchNumber    string     `json:"batch_number"`
	ExpiredDate    *time.Time `json:"expired_date"`
	ExpiredDateStr string     `json:"expired_date_str"`
	DaysRemaining  int        `json:"days_remaining"`
	NoBatch        bool       `json:"no_batch"`
	CategoryName   string     `json:"category_name"`
	BrandName      string     `json:"brand_name"`
	UnitName       string     `json:"unit_name"`
	Rack           string     `json:"rack"`
	CurrentStock   float64    `json:"current_stock"`
	QuarantineQty  float64    `json:"quarantine_qty"`
	PurchasePrice  float64    `json:"purchase_price"` // HPP rata-rata gudang; bila kosong harga beli master
	SellingPrice   float64    `json:"selling_price"`
	RiskValue      float64    `json:"risk_value"`
}

// expiryRows: satu baris per batch per gudang (ED terdekat dulu). cond memakai alias p (obat) & x (batch).
func expiryRows(c *gin.Context, cond string, args ...interface{}) ([]expiryRow, error) {
	const cols = `p.id AS product_id, p.code, p.barcode, p.name, w.name AS warehouse_name, COALESCE(cat.name, '-') AS category_name, COALESCE(br.name, '-') AS brand_name,
		COALESCE(u.name, 'PCS') AS unit_name, p.rack, p.selling_price, COALESCE(NULLIF(sb.avg_cost, 0), p.purchase_price) AS purchase_price`
	const joins = ` JOIN products p ON p.id = x.product_id AND p.deleted_at IS NULL JOIN warehouses w ON w.id = x.warehouse_id
		LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands br ON br.id = p.brand_id LEFT JOIN units u ON u.id = p.base_unit_id `
	base := append([]interface{}{c.MustGet("company_id").(uuid.UUID), viewWarehouseIDs(c)}, args...)
	var rows []expiryRow
	err := database.DB.Raw(`SELECT x.id, x.batch_number, x.expired_date, to_char(x.expired_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') AS expired_date_str,
			x.current_qty AS current_stock, x.quarantine_qty, false AS no_batch,
			(x.expired_date AT TIME ZONE 'Asia/Jakarta')::date - (now() AT TIME ZONE 'Asia/Jakarta')::date AS days_remaining, `+cols+`
		FROM product_batches x`+joins+`LEFT JOIN stock_balances sb ON sb.warehouse_id = x.warehouse_id AND sb.product_id = x.product_id AND sb.deleted_at IS NULL
		WHERE x.deleted_at IS NULL AND p.company_id = ? AND x.warehouse_id IN (?)`+cond+`
		UNION ALL
		SELECT x.id, '', NULL, '', x.qty - COALESCE(pb.qty, 0), 0, true, 0, `+cols+`
		FROM stock_balances x`+joins+`JOIN stock_balances sb ON sb.id = x.id
		LEFT JOIN (SELECT warehouse_id, product_id, SUM(current_qty) AS qty FROM product_batches WHERE deleted_at IS NULL GROUP BY 1, 2) pb
			ON pb.warehouse_id = x.warehouse_id AND pb.product_id = x.product_id
		WHERE x.deleted_at IS NULL AND x.qty - COALESCE(pb.qty, 0) > 0.0001 AND p.company_id = ? AND x.warehouse_id IN (?)`+strings.ReplaceAll(cond, "x.batch_number", "''")+`
		ORDER BY no_batch DESC, expired_date, name`, append(append([]interface{}{}, base...), base...)...).Scan(&rows).Error
	for i := range rows {
		rows[i].RiskValue = round2(rows[i].CurrentStock * rows[i].PurchasePrice)
	}
	return rows, err
}

// GET /inventory/expired-drugs?filter=all|expired|1_week|2_weeks|30_days|2_months|3_months|no_batch
func (h *InventoryHandler) GetExpiredDrugs(c *gin.Context) {
	cond, args := "", []interface{}{}
	if id, err := uuid.Parse(c.Query("category_id")); err == nil {
		cond, args = cond+" AND p.category_id = ?", append(args, id)
	}
	if id, err := uuid.Parse(c.Query("brand_id")); err == nil {
		cond, args = cond+" AND p.brand_id = ?", append(args, id)
	}
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		like := "%" + s + "%"
		cond, args = cond+" AND (p.name ILIKE ? OR p.code ILIKE ? OR p.barcode ILIKE ? OR x.batch_number ILIKE ?)", append(args, like, like, like, like)
	}
	rows, err := expiryRows(c, cond, args...)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat data obat expired", err.Error())
		return
	}
	filter, stockOnly := c.DefaultQuery("filter", "all"), c.Query("stock_only") == "true"
	limits := map[string]int{"1_week": 7, "2_weeks": 14, "30_days": 30, "2_months": 60, "3_months": 90}
	var expired, w1, w2, d30, m2, m3, noBatch, monitored int
	var riskQty, riskValue float64
	items := []expiryRow{}
	for _, r := range rows {
		d := r.DaysRemaining
		if r.CurrentStock > 0 {
			monitored++
			switch {
			case r.NoBatch:
				noBatch++
			case d < 0:
				expired++
			case d <= 7:
				w1++
			case d <= 14:
				w2++
			case d <= 30:
				d30++
			case d <= 60:
				m2++
			case d <= 90:
				m3++
			}
			if !r.NoBatch && d <= 90 {
				riskQty += r.CurrentStock
				riskValue += r.RiskValue
			}
		} else if stockOnly {
			continue
		}
		lim, timed := limits[filter]
		if filter == "all" || (filter == "no_batch" && r.NoBatch) || (!r.NoBatch && ((filter == "expired" && d < 0) || (timed && d <= lim))) {
			items = append(items, r)
		}
	}
	utils.SendSuccess(c, "Data monitoring ED per batch", gin.H{"items": items, "metrics": gin.H{
		"count_expired": expired, "count_1_week": w1, "count_2_weeks": w2, "count_30_days": d30, "count_2_months": m2, "count_3_months": m3,
		"count_no_batch": noBatch, "total_risk_stock_qty": riskQty, "total_risk_value": round2(riskValue), "total_monitored": monitored}})
}

// PUT /inventory/expired-drugs/:id — :id batch: koreksi No. Batch / ED. :id saldo stok: melengkapi batch & ED stok yang belum punya batch.
func (h *InventoryHandler) UpdateDrugExpiry(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID batch tidak valid", nil)
		return
	}
	var req struct {
		BatchNumber string `json:"batch_number"`
		ExpiredDate string `json:"expired_date"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	batchNo, exp := strings.TrimSpace(req.BatchNumber), parseDateStrPtr(&req.ExpiredDate)
	if batchNo == "" || exp == nil {
		utils.SendError(c, http.StatusBadRequest, "No. Batch dan Tanggal Kedaluwarsa (ED) wajib diisi", nil)
		return
	}
	msg := "Batch & ED diperbarui. Cetak ulang label ED bila label lama sudah tertempel."
	ok := stockTx(c, func(tx *gorm.DB) error {
		var b models.ProductBatch
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND warehouse_id IN (?)", id, viewWarehouseIDs(c)).Limit(1).Find(&b)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			return correctBatch(tx, &b, batchNo, *exp)
		}
		msg = "Batch & ED stok lama sudah dilengkapi."
		var bal models.StockBalance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND warehouse_id IN (?)", id, viewWarehouseIDs(c)).First(&bal).Error; err != nil {
			return err
		}
		return fillMissingBatch(tx, companyID, &bal, batchNo, *exp)
	})
	if ok {
		utils.SendSuccess(c, msg, nil)
	}
}

// correctBatch mengoreksi batch di semua gudang unit usaha ini (ED melekat pada batch, bukan gudang). No. batch yang
// sudah pernah keluar tidak boleh diganti supaya penelusuran (recall) tetap benar.
func correctBatch(tx *gorm.DB, b *models.ProductBatch, batchNo string, exp time.Time) error {
	const same = "company_id = ? AND product_id = ? AND batch_number = ?"
	if batchNo != b.BatchNumber {
		var used, taken int64
		if err := tx.Model(&models.StockMovement{}).Where(same+" AND movement_type = 'OUT'", b.CompanyID, b.ProductID, b.BatchNumber).Count(&used).Error; err != nil {
			return err
		}
		if used > 0 {
			return docErr("No. Batch tidak bisa diganti karena sudah pernah keluar (penelusuran recall akan salah). Hanya ED yang bisa dikoreksi.")
		}
		if err := tx.Model(&models.ProductBatch{}).Where(same, b.CompanyID, b.ProductID, batchNo).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return docErr("No. Batch " + batchNo + " sudah ada untuk obat ini")
		}
		if err := tx.Model(&models.StockMovement{}).Where(same, b.CompanyID, b.ProductID, b.BatchNumber).Update("batch_number", batchNo).Error; err != nil {
			return err
		}
	}
	// Penunjuk batch di saldo stok & master obat (hanya tampilan)
	for _, q := range []string{
		"UPDATE stock_balances SET batch_number = ?, expired_date = ? WHERE product_id = ? AND batch_number = ?",
		"UPDATE products SET batch_number = ?, expired_date = ? WHERE id = ? AND batch_number = ?",
	} {
		if err := tx.Exec(q, batchNo, exp, b.ProductID, b.BatchNumber).Error; err != nil {
			return err
		}
	}
	return tx.Model(&models.ProductBatch{}).Where(same, b.CompanyID, b.ProductID, b.BatchNumber).
		Updates(map[string]interface{}{"batch_number": batchNo, "expired_date": exp,
			"expiry_barcode": gorm.Expr("CASE WHEN COALESCE(expiry_barcode, '') = '' THEN expiry_barcode ELSE ? END", services.BuildExpiryBarcode(batchNo, exp))}).Error
}

// fillMissingBatch memberi batch & ED pada stok lama yang belum punya batch. Jumlah stok tidak berubah.
func fillMissingBatch(tx *gorm.DB, companyID uuid.UUID, bal *models.StockBalance, batchNo string, exp time.Time) error {
	p, err := companyProduct(tx, companyID, bal.ProductID)
	if err != nil {
		return err
	}
	wh, err := companyWarehouse(tx, companyID, bal.WarehouseID)
	if err != nil {
		return err
	}
	var batched float64
	if err := tx.Model(&models.ProductBatch{}).Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Select("COALESCE(SUM(current_qty), 0)").Scan(&batched).Error; err != nil {
		return err
	}
	qty := bal.Qty - batched
	if qty <= qtyEps {
		return docErr("Semua stok obat ini sudah punya batch")
	}
	if err := checkBatchED(tx, wh.ID, p.ID, p.Name, batchNo, exp); err != nil {
		return err
	}
	var b models.ProductBatch
	res := tx.Where("warehouse_id = ? AND product_id = ? AND batch_number = ?", wh.ID, p.ID, batchNo).Limit(1).Find(&b)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		err = tx.Model(&b).Updates(map[string]interface{}{"current_qty": b.CurrentQty + qty, "initial_qty": b.InitialQty + qty, "expired_date": exp}).Error
	} else {
		err = tx.Create(&models.ProductBatch{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID, BatchNumber: batchNo,
			ExpiredDate: exp, InitialQty: qty, CurrentQty: qty, CostPrice: bal.AvgCost, DocNo: "LENGKAPI-BATCH"}).Error
	}
	if err != nil {
		return err
	}
	services.AssignExpiryBarcode(tx, wh.ID, p.ID, batchNo, &exp)
	return nil
}
