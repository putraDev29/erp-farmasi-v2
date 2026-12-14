package handlers

import (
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

// Pengendalian stok: karantina per batch, stok minimum, daftar batch, koreksi HPP, dan pemeriksaan saldo.

// ==========================================
// KARANTINA
// ==========================================

var quarantineReasons = map[string]bool{"RUSAK": true, "RECALL": true, "KEDALUWARSA": true, "RETUR": true, "PEMERIKSAAN": true, "LAINNYA": true}

// batchRows: daftar batch untuk halaman Karantina & Riwayat Batch. cond memakai alias b (batch) & p (obat).
func batchRows(c *gin.Context, limit int, order, cond string, args ...interface{}) ([]map[string]interface{}, error) {
	rows := []map[string]interface{}{}
	err := database.DB.Raw(`SELECT b.id, b.product_id, b.warehouse_id, b.batch_number, b.expired_date, b.initial_qty::float8 AS initial_qty, b.current_qty::float8 AS current_qty,
			LEAST(b.quarantine_qty, b.current_qty)::float8 AS quarantine_qty, b.doc_no, b.created_at, p.code AS product_code, p.name AS product_name, w.name AS warehouse_name,
			COALESCE(u.name, 'PCS') AS unit_name, COALESCE(NULLIF(sb.avg_cost, 0), p.purchase_price, 0)::float8 AS cost, COALESCE(s.name, '') AS supplier_name,
			l.reason AS hold_reason, l.notes AS hold_notes, l.created_at AS hold_at, l.created_by_name AS hold_by
		FROM product_batches b JOIN products p ON p.id = b.product_id JOIN warehouses w ON w.id = b.warehouse_id
		LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN suppliers s ON s.id = b.supplier_id
		LEFT JOIN stock_balances sb ON sb.warehouse_id = b.warehouse_id AND sb.product_id = b.product_id AND sb.deleted_at IS NULL
		LEFT JOIN LATERAL (SELECT reason, notes, created_at, created_by_name FROM stock_quarantine_logs q WHERE q.batch_id = b.id AND q.kind = 'HOLD' AND q.deleted_at IS NULL
			ORDER BY q.created_at DESC LIMIT 1) l ON true
		WHERE b.deleted_at IS NULL AND p.company_id = ? AND b.warehouse_id IN (?)`+cond+` ORDER BY `+order+fmt.Sprintf(" LIMIT %d", limit),
		append([]interface{}{c.MustGet("company_id").(uuid.UUID), viewWarehouseIDs(c)}, args...)...).Scan(&rows).Error
	for _, r := range rows {
		for k, v := range r { // uuid dari Scan ke map berupa teks/byte
			if b, ok := v.([16]byte); ok {
				r[k] = uuid.UUID(b).String()
			}
		}
	}
	return rows, err
}

func batchFilter(c *gin.Context) (string, []interface{}) {
	cond, args := "", []interface{}{}
	if id, err := uuid.Parse(c.Query("warehouse_id")); err == nil {
		cond, args = cond+" AND b.warehouse_id = ?", append(args, id)
	}
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		like := "%" + s + "%"
		cond, args = cond+" AND (p.name ILIKE ? OR p.code ILIKE ? OR p.barcode ILIKE ? OR b.batch_number ILIKE ?)", append(args, like, like, like, like)
	}
	return cond, args
}

// GET /inventory/quarantine — batch yang sedang dikarantina.
func (h *InventoryHandler) GetQuarantine(c *gin.Context) {
	cond, args := batchFilter(c)
	rows, err := batchRows(c, 1000, "l.created_at DESC NULLS LAST", cond+" AND b.quarantine_qty > 0 AND b.current_qty > 0", args...)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok karantina", err.Error())
		return
	}
	utils.SendSuccess(c, "Stok karantina", rows)
}

// GET /inventory/quarantine/logs
func (h *InventoryHandler) GetQuarantineLogs(c *gin.Context) {
	var logs []models.StockQuarantineLog
	if err := database.DB.Scopes(warehouseScope(c, "warehouse_id")).Where("company_id = ?", c.MustGet("company_id").(uuid.UUID)).
		Preload("Product").Preload("Warehouse").Order("created_at DESC").Limit(300).Find(&logs).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat riwayat karantina", err.Error())
		return
	}
	utils.SendSuccess(c, "Riwayat karantina", logs)
}

type quarantineReq struct {
	Items []struct {
		BatchID uuid.UUID `json:"batch_id"`
		Qty     float64   `json:"qty"` // 0 = semua
	} `json:"items" binding:"required"`
	Reason string `json:"reason"`
	Notes  string `json:"notes"`
}

func (h *InventoryHandler) changeQuarantine(c *gin.Context, hold bool) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req quarantineReq
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih batch yang akan diproses", nil)
		return
	}
	req.Reason, req.Notes = strings.ToUpper(strings.TrimSpace(req.Reason)), strings.TrimSpace(req.Notes)
	if hold && !quarantineReasons[req.Reason] {
		utils.SendError(c, http.StatusBadRequest, "Pilih alasan karantina", nil)
		return
	}
	if (!hold || req.Reason == "LAINNYA") && len([]rune(req.Notes)) < 5 {
		utils.SendError(c, http.StatusBadRequest, "Isi keterangan (minimal 5 huruf)", nil)
		return
	}
	var docNo string
	var picked []string
	ok := stockTx(c, func(tx *gorm.DB) error {
		var err error
		if docNo, err = services.GenerateDocNumber(tx, companyID, "KR"); err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, it := range req.Items {
			if seen[it.BatchID] {
				return docErr("Batch yang sama dipilih dua kali")
			}
			seen[it.BatchID] = true
			var pid struct{ WarehouseID, ProductID uuid.UUID }
			if err := tx.Raw("SELECT warehouse_id, product_id FROM product_batches WHERE id = ?", it.BatchID).Scan(&pid).Error; err != nil {
				return err
			}
			// Urutan kunci sama dengan mutasi stok (saldo dulu, baru batch)
			if err := tx.Exec("SELECT id FROM stock_balances WHERE warehouse_id = ? AND product_id = ? FOR UPDATE", pid.WarehouseID, pid.ProductID).Error; err != nil {
				return err
			}
			var b models.ProductBatch
			// Karantina boleh lintas cabang dalam satu unit usaha: recall berlaku di semua gudang
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND warehouse_id IN (SELECT w.id FROM warehouses w JOIN branches br ON br.id = w.branch_id WHERE br.company_id = ?)", it.BatchID, companyID).First(&b).Error; err != nil {
				return err
			}
			b.QuarantineQty = min(b.QuarantineQty, b.CurrentQty)
			limit, what := b.CurrentQty-b.QuarantineQty, "stok di luar karantina"
			if !hold {
				limit, what = b.QuarantineQty, "yang dikarantina"
			}
			qty := it.Qty
			if qty == 0 {
				qty = limit
			}
			if qty <= 0 || math.IsNaN(qty) || qty > limit+qtyEps {
				return docErr(fmt.Sprintf("Batch %s: jumlah harus lebih dari 0 dan paling banyak %g (%s)", b.BatchNumber, limit, what))
			}
			kind := "RELEASE"
			if hold {
				kind = "HOLD"
				b.QuarantineQty += qty
			} else {
				b.QuarantineQty = max(b.QuarantineQty-qty, 0)
			}
			if err := tx.Model(&models.ProductBatch{}).Where("id = ?", b.ID).Update("quarantine_qty", b.QuarantineQty).Error; err != nil {
				return err
			}
			if err := services.LogQuarantine(tx, &b, kind, qty, req.Reason, req.Notes, docNo, userID); err != nil {
				return err
			}
			if hold {
				var nos []string
				if err := tx.Raw(`SELECT DISTINCT s.invoice_no FROM sale_picks sp JOIN sales s ON s.id = sp.sale_id WHERE sp.deleted_at IS NULL AND s.deleted_at IS NULL AND sp.stage = 'PICK'
					AND s.warehouse_id = ? AND sp.product_id = ? AND sp.batch_number = ? AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK')`,
					b.WarehouseID, b.ProductID, b.BatchNumber).Scan(&nos).Error; err != nil {
					return err
				}
				picked = append(picked, nos...)
			}
		}
		return nil
	})
	if !ok {
		return
	}
	msg := fmt.Sprintf("%d batch dilepas dari karantina (%s)", len(req.Items), docNo)
	if hold {
		msg = fmt.Sprintf("%d batch dikarantina (%s), tidak bisa dijual atau ditransfer", len(req.Items), docNo)
		if len(picked) > 0 {
			msg += ". Perhatian: batch ini sudah diambil Picker untuk nota " + strings.Join(picked, ", ") + ". Tarik barangnya sebelum dikirim."
		}
	}
	utils.SendSuccess(c, msg, gin.H{"doc_no": docNo, "picked_invoices": picked})
}

// POST /inventory/quarantine
func (h *InventoryHandler) HoldQuarantine(c *gin.Context) { h.changeQuarantine(c, true) }

// POST /inventory/quarantine/release
func (h *InventoryHandler) ReleaseQuarantine(c *gin.Context) { h.changeQuarantine(c, false) }

// GET /inventory/batches?status=all|stock|empty|quarantine
func (h *InventoryHandler) GetBatches(c *gin.Context) {
	cond, args := batchFilter(c)
	switch c.Query("status") {
	case "stock":
		cond += " AND b.current_qty > 0"
	case "empty":
		cond += " AND b.current_qty <= 0"
	case "quarantine":
		cond += " AND b.current_qty > 0 AND b.quarantine_qty > 0"
	}
	const limit = 500
	rows, err := batchRows(c, limit+1, "p.name, b.expired_date, b.batch_number", cond, args...)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat daftar batch", err.Error())
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	utils.SendSuccess(c, "Daftar batch", gin.H{"items": rows, "more": more})
}

// ==========================================
// STOK MINIMUM
// ==========================================

// GET /inventory/minimum-stock?warehouse_id=&show=low|all — stok yang bisa dijual dibanding batas minimum.
func (h *InventoryHandler) GetMinimumStock(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	wh, held, blocked := "warehouse_id IN (@whs)", " AND hs.warehouse_id IN (@whs)", " AND xb.warehouse_id IN (@whs)"
	var whs interface{} = viewWarehouseIDs(c)
	if id, err := uuid.Parse(c.Query("warehouse_id")); err == nil {
		whs = database.DB.Model(&models.Warehouse{}).Select("id").Where("id = ? AND branch_id IN ?", id, viewBranchIDs(c))
	}
	type row struct {
		ProductID    uuid.UUID `json:"product_id"`
		Code         string    `json:"code"`
		Name         string    `json:"name"`
		CategoryName string    `json:"category_name"`
		BrandName    string    `json:"brand_name"`
		SupplierName string    `json:"supplier_name"`
		UnitName     string    `json:"unit_name"`
		Rack         string    `json:"rack"`
		MinStock     float64   `json:"min_stock"`
		MaxStock     float64   `json:"max_stock"`
		Stock        float64   `json:"stock"`
		Held         float64   `json:"held"`
		Blocked      float64   `json:"blocked"`
		Available    float64   `json:"available"`
		Suggest      float64   `json:"suggest"`
		Price        float64   `json:"price"`
	}
	rows := []row{}
	if err := database.DB.Raw(`SELECT p.id AS product_id, p.code, p.name, COALESCE(cat.name, '-') AS category_name, COALESCE(br.name, '-') AS brand_name, COALESCE(s.name, '-') AS supplier_name,
			COALESCE(u.name, 'PCS') AS unit_name, p.rack, p.min_stock, p.max_stock, p.purchase_price AS price,
			COALESCE((SELECT SUM(qty) FROM stock_balances WHERE deleted_at IS NULL AND product_id = p.id AND `+wh+`), 0) AS stock,
			`+services.HeldStockSQL("p.id", held)+` AS held, `+services.BlockedStockSQL("p.id", blocked)+` AS blocked
		FROM products p LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands br ON br.id = p.brand_id LEFT JOIN suppliers s ON s.id = p.supplier_id LEFT JOIN units u ON u.id = p.base_unit_id
		WHERE p.company_id = @company AND p.deleted_at IS NULL AND p.min_stock > 0 ORDER BY p.name`,
		map[string]interface{}{"whs": whs, "company": companyID}).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok minimum", err.Error())
		return
	}
	var noMin int64
	database.DB.Model(&models.Product{}).Where("company_id = ? AND COALESCE(min_stock, 0) <= 0", companyID).Count(&noMin)
	out, low := []row{}, 0
	for _, r := range rows {
		r.Available = round4(max(r.Stock-r.Held-r.Blocked, 0))
		isLow := r.Available <= r.MinStock
		if isLow {
			low++
			r.Suggest = round4(max(max(r.MaxStock, r.MinStock)-r.Available, 0))
		}
		if isLow || c.Query("show") == "all" {
			out = append(out, r)
		}
	}
	utils.SendSuccess(c, "Stok minimum", gin.H{"items": out, "low_count": low, "without_min": noMin})
}

// ==========================================
// KOREKSI NILAI PERSEDIAAN (HPP)
// ==========================================

// GET /inventory/cost-corrections
func (h *InventoryHandler) GetCostCorrections(c *gin.Context) {
	var rows []models.CostCorrection
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", c.MustGet("company_id").(uuid.UUID)).
		Preload("Product").Preload("Warehouse").Order("created_at DESC").Limit(300).Find(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat koreksi nilai", err.Error())
		return
	}
	utils.SendSuccess(c, "Riwayat koreksi nilai persediaan", rows)
}

// POST /inventory/cost-corrections — mengubah HPP rata-rata stok di satu gudang; selisih nilainya dijurnal.
func (h *InventoryHandler) CreateCostCorrection(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id" binding:"required"`
		ProductID   uuid.UUID `json:"product_id" binding:"required"`
		OldCost     float64   `json:"old_cost"` // HPP yang dilihat pengguna, dicocokkan agar tidak menimpa perubahan orang lain
		NewCost     float64   `json:"new_cost"`
		Reason      string    `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data koreksi tidak valid", err.Error())
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if n := len([]rune(req.Reason)); n < 5 || n > 200 || req.NewCost <= 0 || req.NewCost > 1e10 {
		utils.SendError(c, http.StatusBadRequest, "Isi HPP baru (lebih dari 0) dan alasan (5 sampai 200 huruf)", nil)
		return
	}
	var row models.CostCorrection
	ok := stockTx(c, func(tx *gorm.DB) error {
		wh, err := companyWarehouse(tx, companyID, req.WarehouseID)
		if err != nil {
			return err
		}
		if !inViewBranches(c, wh.BranchID) {
			return docErr("Gudang ini milik cabang lain")
		}
		p, err := companyProduct(tx, companyID, req.ProductID)
		if err != nil {
			return err
		}
		var bal models.StockBalance
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Limit(1).Find(&bal)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 || bal.Qty <= 0 {
			return docErr("Tidak ada stok " + p.Name + " di gudang ini, tidak ada nilai yang dikoreksi")
		}
		if math.Abs(bal.AvgCost-req.OldCost) > 0.01 {
			return docErr("HPP obat ini baru saja berubah. Muat ulang lalu periksa lagi.")
		}
		newCost := round4(req.NewCost)
		diff := round2(bal.Qty*newCost) - round2(bal.Qty*bal.AvgCost)
		if math.Abs(diff) < 0.01 {
			return docErr("HPP baru sama dengan HPP sekarang")
		}
		no, err := services.GenerateDocNumber(tx, companyID, "KN")
		if err != nil {
			return err
		}
		row = models.CostCorrection{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: p.ID, DocNo: no, Qty: bal.Qty, OldCost: bal.AvgCost, NewCost: newCost,
			DiffValue: round2(diff), Reason: req.Reason, CreatedBy: userID, CreatedByName: c.GetString("username")}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.StockBalance{}).Where("id = ?", bal.ID).Update("avg_cost", newCost).Error; err != nil {
			return err
		}
		return postStockDiffJournal(tx, companyID, wh.BranchID, userID, time.Now(), "COST_CORRECTION", no, "Koreksi nilai persediaan "+p.Name+" ("+no+")", max(row.DiffValue, 0), max(-row.DiffValue, 0))
	})
	if ok {
		utils.SendCreated(c, "Koreksi "+row.DocNo+" disimpan, HPP & jurnal disesuaikan", row)
	}
}

// ==========================================
// PEMERIKSAAN SALDO
// ==========================================

type balanceDiff struct {
	ID            uuid.UUID `json:"id"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	ProductID     uuid.UUID `json:"product_id"`
	ProductCode   string    `json:"product_code"`
	ProductName   string    `json:"product_name"`
	WarehouseName string    `json:"warehouse_name"`
	Balance       float64   `json:"balance"`
	Card          float64   `json:"card"`
	Batched       float64   `json:"batched"`
	CardDiff      bool      `json:"card_diff"`
	BatchOver     bool      `json:"batch_over"`
}

func balanceDiffs(tx *gorm.DB, cond string, args ...interface{}) ([]balanceDiff, error) {
	rows := []balanceDiff{}
	err := tx.Raw(`SELECT * FROM (SELECT sb.id, sb.warehouse_id, sb.product_id, p.code AS product_code, p.name AS product_name, w.name AS warehouse_name, sb.qty AS balance,
			COALESCE((SELECT SUM(CASE WHEN m.movement_type = 'IN' THEN m.qty ELSE -m.qty END) FROM stock_movements m
				WHERE m.warehouse_id = sb.warehouse_id AND m.product_id = sb.product_id AND m.deleted_at IS NULL), 0) AS card,
			COALESCE((SELECT SUM(b.current_qty) FROM product_batches b WHERE b.warehouse_id = sb.warehouse_id AND b.product_id = sb.product_id AND b.deleted_at IS NULL), 0) AS batched
		FROM stock_balances sb JOIN products p ON p.id = sb.product_id JOIN warehouses w ON w.id = sb.warehouse_id WHERE sb.deleted_at IS NULL`+cond+`) x
		WHERE ABS(balance - card) > 0.0001 OR batched > balance + 0.0001 ORDER BY product_name`, args...).Scan(&rows).Error
	for i := range rows {
		rows[i].CardDiff = math.Abs(rows[i].Balance-rows[i].Card) > qtyEps
		rows[i].BatchOver = rows[i].Batched > rows[i].Balance+qtyEps
	}
	return rows, err
}

// GET /inventory/balance-check?warehouse_id=
func (h *InventoryHandler) CheckBalances(c *gin.Context) {
	cond, args := " AND p.company_id = ? AND sb.warehouse_id IN (?)", []interface{}{c.MustGet("company_id").(uuid.UUID), viewWarehouseIDs(c)}
	if id, err := uuid.Parse(c.Query("warehouse_id")); err == nil {
		cond, args = cond+" AND sb.warehouse_id = ?", append(args, id)
	}
	rows, err := balanceDiffs(database.DB, cond, args...)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa saldo", err.Error())
		return
	}
	utils.SendSuccess(c, "Pemeriksaan saldo", rows)
}

// FixStockBalances: POST /inventory/fix-balances {ids, reason}. Saldo stok TIDAK diubah (itu yang dipakai penjualan & jurnal);
// yang dilengkapi adalah kartu stoknya, dengan satu baris penyesuaian. Bila jumlah fisiknya yang salah, pakai Stock Opname.
func (h *InventoryHandler) FixStockBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		IDs    []uuid.UUID `json:"ids" binding:"required"`
		Reason string      `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih obat yang kartu stoknya dilengkapi", nil)
		return
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if len([]rune(req.Reason)) < 5 {
		utils.SendError(c, http.StatusBadRequest, "Isi alasan (minimal 5 huruf)", nil)
		return
	}
	fixed := 0
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT id FROM stock_balances WHERE id IN ? ORDER BY product_id FOR UPDATE", req.IDs).Error; err != nil {
			return err
		}
		rows, err := balanceDiffs(tx, " AND p.company_id = ? AND sb.warehouse_id IN (?) AND sb.id IN ?", companyID, viewWarehouseIDs(c), req.IDs)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if !r.CardDiff {
				continue
			}
			wh, err := companyWarehouse(tx, companyID, r.WarehouseID)
			if err != nil {
				return err
			}
			no, err := services.GenerateDocNumber(tx, companyID, "PS")
			if err != nil {
				return err
			}
			mv := models.StockMovement{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: r.WarehouseID, ProductID: r.ProductID, DocType: "CARD_FIX", DocNo: no, MovementType: "IN",
				Qty: r.Balance - r.Card, BalanceAfter: r.Balance, Notes: fmt.Sprintf("Melengkapi kartu stok (kartu %g, saldo %g): %s", r.Card, r.Balance, req.Reason), CreatedBy: userID, CreatedAt: time.Now()}
			if mv.Qty < 0 {
				mv.MovementType, mv.Qty = "OUT", -mv.Qty
			}
			if err := tx.Create(&mv).Error; err != nil {
				return err
			}
			fixed++
		}
		return nil
	})
	if ok {
		utils.SendSuccess(c, fmt.Sprintf("%d kartu stok dilengkapi. Jumlah stok tidak berubah.", fixed), gin.H{"fixed_count": fixed})
	}
}
