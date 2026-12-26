package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Stock Opname per batch: DRAFT (lembar hitung) → MENUNGGU_PERSETUJUAN → COMPLETED (stok & jurnal disesuaikan).
//
// Selisih = fisik - stok sistem PADA SAAT DIHITUNG, lalu dibukukan sebagai selisih. Jadi penjualan antara
// penghitungan dan persetujuan tidak membuat stok salah. Baris yang belum dihitung tidak disentuh.

const (
	opnameDraft   = "DRAFT"
	opnameWaiting = "MENUNGGU_PERSETUJUAN"
	opnameDone    = "COMPLETED"
)

type opnameRow struct {
	ID            uuid.UUID  `json:"id"`
	ProductID     uuid.UUID  `json:"product_id"`
	ProductCode   string     `json:"product_code"`
	ProductName   string     `json:"product_name"`
	Rack          string     `json:"rack"`
	UnitName      string     `json:"unit_name"`
	BatchNumber   string     `json:"batch_number"`
	ExpiredDate   *time.Time `json:"expired_date"`
	SystemQty     float64    `json:"system_qty"`
	PhysicalQty   float64    `json:"physical_qty"`
	DifferenceQty float64    `json:"difference_qty"`
	CostPerUnit   float64    `json:"cost_per_unit"`
	TotalVariance float64    `json:"total_variance"`
	Uncounted     bool       `json:"uncounted"`
	NeedsRecount  bool       `json:"needs_recount"`
	Notes         string     `json:"notes"`
	CountedAt     *time.Time `json:"counted_at"`
	CountedByName string     `json:"counted_by_name"`
	CurrentQty    float64    `json:"current_qty"` // stok sistem saat ini
	PickedQty     float64    `json:"picked_qty"`  // sudah diambil Picker dari rak, belum dipotong dari stok
}

func opnameRows(tx *gorm.DB, op *models.StockOpname) ([]opnameRow, error) {
	rows := []opnameRow{}
	err := tx.Raw(`SELECT i.id, i.product_id, p.code AS product_code, p.name AS product_name, p.rack, COALESCE(u.name, 'PCS') AS unit_name, i.batch_number, i.expired_date,
			i.system_qty, i.physical_qty, i.difference_qty, i.cost_per_unit, i.total_variance, i.uncounted, i.needs_recount, i.notes, i.counted_at, i.counted_by_name,
			CASE WHEN i.batch_number <> '' THEN COALESCE(b.qty, 0) ELSE COALESCE(sb.qty, 0) - COALESCE(t.qty, 0) END AS current_qty, COALESCE(pk.qty, 0) AS picked_qty
		FROM stock_opname_items i JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = p.base_unit_id
		LEFT JOIN (SELECT product_id, batch_number, SUM(current_qty) AS qty FROM product_batches WHERE warehouse_id = @wh AND deleted_at IS NULL GROUP BY 1, 2) b
			ON b.product_id = i.product_id AND b.batch_number = i.batch_number
		LEFT JOIN (SELECT product_id, SUM(current_qty) AS qty FROM product_batches WHERE warehouse_id = @wh AND deleted_at IS NULL GROUP BY 1) t ON t.product_id = i.product_id
		LEFT JOIN stock_balances sb ON sb.warehouse_id = @wh AND sb.product_id = i.product_id AND sb.deleted_at IS NULL
		LEFT JOIN (SELECT sp.product_id, sp.batch_number, SUM(sp.base_qty) AS qty FROM sale_picks sp JOIN sales s ON s.id = sp.sale_id
			WHERE sp.deleted_at IS NULL AND s.deleted_at IS NULL AND sp.stage = 'PICK' AND s.warehouse_id = @wh
			AND s.fulfillment_status IN ('PICKING', 'PERLU_REVISI', 'MENUNGGU_CEK', 'CEK') GROUP BY 1, 2) pk ON pk.product_id = i.product_id AND pk.batch_number = i.batch_number
		WHERE i.opname_id = @op AND i.deleted_at IS NULL ORDER BY p.rack, p.name, i.expired_date NULLS FIRST, i.batch_number`,
		map[string]interface{}{"wh": op.WarehouseID, "op": op.ID}).Scan(&rows).Error
	return rows, err
}

// opnameStock: stok sistem satu batch (kosong = stok tanpa batch) dan HPP-nya saat ini.
func opnameStock(tx *gorm.DB, warehouseID, productID uuid.UUID, batch string) (qty, cost float64, err error) {
	var r struct{ Bal, Cost, Total, Chosen float64 }
	err = tx.Raw(`SELECT COALESCE(MAX(sb.qty), 0) AS bal, COALESCE(NULLIF(MAX(sb.avg_cost), 0), MAX(p.purchase_price), 0) AS cost,
			(SELECT COALESCE(SUM(current_qty), 0) FROM product_batches WHERE warehouse_id = @wh AND product_id = @p AND deleted_at IS NULL) AS total,
			(SELECT COALESCE(SUM(current_qty), 0) FROM product_batches WHERE warehouse_id = @wh AND product_id = @p AND deleted_at IS NULL AND batch_number = @b) AS chosen
		FROM products p LEFT JOIN stock_balances sb ON sb.product_id = p.id AND sb.warehouse_id = @wh AND sb.deleted_at IS NULL WHERE p.id = @p`,
		map[string]interface{}{"wh": warehouseID, "p": productID, "b": batch}).Scan(&r).Error
	if lp, ok := lastPurchaseCostBase(tx, productID); ok {
		r.Cost = lp // nilai selisih opname = harga beli terakhir per satuan terkecil
	}
	if batch == "" {
		return r.Bal - r.Total, r.Cost, err
	}
	return r.Chosen, r.Cost, err
}

// lockOpname mengunci lembar opname dan memastikan statusnya.
func lockOpname(tx *gorm.DB, c *gin.Context, op *models.StockOpname, status ...string) error {
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Scopes(branchScope(c, "branch_id")).
		Where("id = ? AND company_id = ?", c.Param("id"), c.MustGet("company_id").(uuid.UUID)).First(op).Error; err != nil {
		return err
	}
	for _, s := range status {
		if op.Status == s {
			return nil
		}
	}
	return docErr("Stock opname " + op.OpnameNo + " sudah berubah status. Muat ulang halaman.")
}

// opnameOverlap: obat yang sama di gudang yang sama tidak boleh ada di dua lembar yang belum selesai (selisih terhitung dua kali).
func opnameOverlap(tx *gorm.DB, op *models.StockOpname, productIDs []uuid.UUID) error {
	var r struct{ OpnameNo, Name string }
	if err := tx.Raw(`SELECT o.opname_no, p.name FROM stock_opname_items i JOIN stock_opnames o ON o.id = i.opname_id JOIN products p ON p.id = i.product_id
		WHERE i.deleted_at IS NULL AND o.deleted_at IS NULL AND o.warehouse_id = ? AND o.id <> ? AND o.status IN ? AND i.product_id IN ? LIMIT 1`,
		op.WarehouseID, op.ID, []string{opnameDraft, opnameWaiting}, productIDs).Scan(&r).Error; err != nil {
		return err
	}
	if r.OpnameNo != "" {
		return docErr(fmt.Sprintf("%s masih ada di stock opname %s yang belum selesai. Selesaikan atau batalkan dulu.", r.Name, r.OpnameNo))
	}
	return nil
}

// GET /inventory/opname — daftar lembar dengan ringkasan hitungan.
func (h *InventoryHandler) GetStockOpnames(c *gin.Context) {
	q := database.DB.Model(&models.StockOpname{}).Scopes(branchScope(c, "stock_opnames.branch_id")).Where("stock_opnames.company_id = ?", c.MustGet("company_id").(uuid.UUID))
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.Where("opname_no ILIKE ? OR notes ILIKE ?", "%"+s+"%", "%"+s+"%")
	}
	if id, err := uuid.Parse(c.Query("warehouse_id")); err == nil {
		q = q.Where("warehouse_id = ?", id)
	}
	if s := c.Query("status"); s != "" && s != "all" {
		q = q.Where("status = ?", s)
	}
	var rows []struct {
		models.StockOpname
		WarehouseName string `json:"warehouse_name"`
		LineCount     int    `json:"line_count"`
		CountedCount  int    `json:"counted_count"`
		DiffCount     int    `json:"diff_count"`
	}
	const cnt = "(SELECT COUNT(*) FROM stock_opname_items i WHERE i.opname_id = stock_opnames.id AND i.deleted_at IS NULL"
	if err := q.Select("stock_opnames.*, (SELECT name FROM warehouses w WHERE w.id = warehouse_id) AS warehouse_name, " + cnt + ") AS line_count, " +
		cnt + " AND NOT i.uncounted) AS counted_count, " + cnt + " AND NOT i.uncounted AND i.difference_qty <> 0) AS diff_count").
		Order("created_at DESC").Limit(300).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stock opname", err.Error())
		return
	}
	utils.SendSuccess(c, "Daftar stock opname", rows)
}

func (h *InventoryHandler) loadOpname(c *gin.Context) (*models.StockOpname, []opnameRow, bool) {
	var op models.StockOpname
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Preload("Warehouse").
		Where("id = ? AND company_id = ?", c.Param("id"), c.MustGet("company_id").(uuid.UUID)).First(&op).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Stock opname tidak ditemukan", nil)
		return nil, nil, false
	}
	rows, err := opnameRows(database.DB, &op)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat lembar opname", err.Error())
		return nil, nil, false
	}
	return &op, rows, true
}

// GET /inventory/opname/:id
func (h *InventoryHandler) GetStockOpname(c *gin.Context) {
	if op, rows, ok := h.loadOpname(c); ok {
		utils.SendSuccess(c, "Lembar stock opname", gin.H{"opname": op, "rows": rows})
	}
}

// POST /inventory/opname — membuat lembar berisi semua batch yang ada stoknya (bisa dibatasi kategori, rak, atau obat).
func (h *InventoryHandler) CreateStockOpname(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID   `json:"warehouse_id" binding:"required"`
		Date        *string     `json:"date"`
		Notes       string      `json:"notes"`
		CategoryID  *uuid.UUID  `json:"category_id"`
		Rack        string      `json:"rack"`
		ProductIDs  []uuid.UUID `json:"product_ids"`
		Kind        string      `json:"kind"`         // BIASA (bawaan) atau SALDO_AWAL
		FreezeStock *bool       `json:"freeze_stock"` // bawaan true (Apotek selalu false): obat di lembar dibekukan sampai selesai
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data stock opname tidak valid", err.Error())
		return
	}
	kind := "BIASA"
	if req.Kind == "SALDO_AWAL" {
		kind = "SALDO_AWAL"
	} else if req.Kind != "" && req.Kind != "BIASA" {
		utils.SendError(c, http.StatusBadRequest, "Jenis opname tidak dikenal", nil)
		return
	}
	freeze := (req.FreezeStock == nil || *req.FreezeStock) && !isApotekCompany(database.DB, companyID)
	var op models.StockOpname
	ok := stockTx(c, func(tx *gorm.DB) error {
		wh, err := companyWarehouse(tx, companyID, req.WarehouseID)
		if err != nil {
			return err
		}
		if !inViewBranches(c, wh.BranchID) {
			return docErr("Gudang ini milik cabang lain")
		}
		// Kunci gudang: dua lembar yang dibuat bersamaan tidak bisa memuat obat yang sama
		if err := tx.Exec("SELECT id FROM warehouses WHERE id = ? FOR UPDATE", wh.ID).Error; err != nil {
			return err
		}
		cond, args, scope := "", []interface{}{}, []string{}
		if req.CategoryID != nil {
			var name string
			if err := tx.Raw("SELECT name FROM categories WHERE id = ?", *req.CategoryID).Scan(&name).Error; err != nil {
				return err
			}
			cond, args, scope = cond+" AND p.category_id = ?", append(args, *req.CategoryID), append(scope, "Kategori "+name)
		}
		if r := strings.TrimSpace(req.Rack); r != "" {
			rc, ra := opnameRackCond(r)
			cond, args, scope = cond+rc, append(args, ra...), append(scope, "Rak "+r)
		}
		if len(req.ProductIDs) > 0 {
			cond, args, scope = cond+" AND p.id IN ?", append(args, req.ProductIDs), append(scope, fmt.Sprintf("%d obat dipilih", len(req.ProductIDs)))
		}
		if len(scope) == 0 {
			scope = []string{"Semua stok"}
			if kind == "SALDO_AWAL" {
				scope = []string{"Saldo awal persediaan"}
			}
		}
		no, err := services.GenerateDocNumber(tx, companyID, "OP")
		if err != nil {
			return err
		}
		scopeText := []rune(strings.Join(scope, ", "))
		op = models.StockOpname{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, OpnameNo: no, Date: docDate(req.Date), Status: opnameDraft, Kind: kind, FreezeStock: freeze,
			Notes: strings.TrimSpace(req.Notes), Scope: string(scopeText[:min(len(scopeText), 200)]), CreatedBy: userID, CreatedByName: c.GetString("username")}
		if err := tx.Create(&op).Error; err != nil {
			return err
		}
		var lines []struct {
			ProductID   uuid.UUID
			BatchNumber string
			ExpiredDate *time.Time
			Qty         float64
			Cost        float64
		}
		base := append([]interface{}{companyID, wh.ID}, args...)
		if err := tx.Raw(`SELECT p.id AS product_id, b.batch_number, MIN(b.expired_date) AS expired_date, SUM(b.current_qty) AS qty, MAX(COALESCE(NULLIF(sb.avg_cost, 0), p.purchase_price, 0)) AS cost
			FROM product_batches b JOIN products p ON p.id = b.product_id AND p.deleted_at IS NULL
			LEFT JOIN stock_balances sb ON sb.warehouse_id = b.warehouse_id AND sb.product_id = b.product_id AND sb.deleted_at IS NULL
			WHERE b.deleted_at IS NULL AND b.current_qty > 0 AND p.company_id = ? AND b.warehouse_id = ?`+cond+` GROUP BY p.id, b.batch_number
			UNION ALL
			SELECT p.id, '', NULL, sb.qty - COALESCE(t.qty, 0), COALESCE(NULLIF(sb.avg_cost, 0), p.purchase_price, 0)
			FROM stock_balances sb JOIN products p ON p.id = sb.product_id AND p.deleted_at IS NULL
			LEFT JOIN (SELECT warehouse_id, product_id, SUM(current_qty) AS qty FROM product_batches WHERE deleted_at IS NULL GROUP BY 1, 2) t
				ON t.warehouse_id = sb.warehouse_id AND t.product_id = sb.product_id
			WHERE sb.deleted_at IS NULL AND sb.qty - COALESCE(t.qty, 0) > 0.0001 AND p.company_id = ? AND sb.warehouse_id = ?`+cond,
			append(append([]interface{}{}, base...), base...)...).Scan(&lines).Error; err != nil {
			return err
		}
		if len(lines) == 0 && len(req.ProductIDs) == 0 && kind != "SALDO_AWAL" {
			return docErr("Tidak ada stok pada pilihan ini")
		}
		items := make([]models.StockOpnameItem, 0, len(lines))
		ids := append([]uuid.UUID{}, req.ProductIDs...)
		for _, l := range lines {
			ids = append(ids, l.ProductID)
			items = append(items, models.StockOpnameItem{OpnameID: op.ID, ProductID: l.ProductID, BatchNumber: l.BatchNumber, ExpiredDate: l.ExpiredDate,
				SystemQty: l.Qty, CostPerUnit: l.Cost, Uncounted: true})
		}
		if err := opnameOverlap(tx, &op, ids); err != nil {
			return err
		}
		if freeze {
			if err := opnameHeldCheck(tx, wh.ID, ids); err != nil {
				return err
			}
		}
		if len(items) == 0 {
			return nil
		}
		return tx.CreateInBatches(items, 200).Error
	})
	if ok {
		utils.SendCreated(c, "Lembar stock opname "+op.OpnameNo+" dibuat", op)
	}
}

type opnameInput struct {
	ID          uuid.UUID `json:"id"` // kosong = batch yang ditemukan di rak tetapi tidak ada di lembar
	ProductID   uuid.UUID `json:"product_id"`
	BatchNumber string    `json:"batch_number"`
	ExpiredDate string    `json:"expired_date"`
	PhysicalQty *float64  `json:"physical_qty"` // null = belum dihitung
	Notes       string    `json:"notes"`
}

// saveOpnameItem menyimpan satu hitungan. fromExcel: dihitung sebelum diimpor, jadi dibandingkan dengan stok saat lembar dibuat;
// bila stoknya sudah bergerak, baris ditandai harus dihitung ulang.
func saveOpnameItem(tx *gorm.DB, c *gin.Context, op *models.StockOpname, in opnameInput, fromExcel bool) error {
	wasCounted := false
	var it models.StockOpnameItem
	if in.ID != uuid.Nil {
		if err := tx.Where("id = ? AND opname_id = ?", in.ID, op.ID).First(&it).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return docErr("Baris tidak ada di lembar opname ini")
			}
			return err
		}
		wasCounted = !it.Uncounted
		// Sudah dihitung di layar dan tidak diubah di Excel: hitungannya tetap berlaku
		if fromExcel && !it.Uncounted && in.PhysicalQty != nil && math.Abs(*in.PhysicalQty-it.PhysicalQty) <= qtyEps && strings.TrimSpace(in.Notes) == it.Notes {
			return nil
		}
	} else {
		p, err := companyProduct(tx, op.CompanyID, in.ProductID)
		if err != nil {
			return err
		}
		batch, exp := strings.TrimSpace(in.BatchNumber), parseDateStrPtr(&in.ExpiredDate)
		if batch == "" || exp == nil || in.PhysicalQty == nil {
			return docErr(p.Name + ": No. Batch, ED, dan jumlah fisik wajib diisi untuk baris tambahan")
		}
		if len([]rune(batch)) > 100 {
			return docErr(p.Name + ": No. Batch terlalu panjang")
		}
		if err := tx.Exec("SELECT id FROM warehouses WHERE id = ? FOR UPDATE", op.WarehouseID).Error; err != nil {
			return err
		}
		if err := opnameOverlap(tx, op, []uuid.UUID{p.ID}); err != nil {
			return err
		}
		if err := checkBatchED(tx, op.WarehouseID, p.ID, p.Name, batch, *exp); err != nil {
			return err
		}
		res := tx.Where("opname_id = ? AND product_id = ? AND batch_number = ?", op.ID, p.ID, batch).Limit(1).Find(&it)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			return docErr(fmt.Sprintf("%s batch %s sudah ada di lembar ini", p.Name, batch))
		}
		it = models.StockOpnameItem{OpnameID: op.ID, ProductID: p.ID, BatchNumber: batch, ExpiredDate: exp}
	}
	if n := []rune(strings.TrimSpace(in.Notes)); len(n) > 200 {
		return docErr("Catatan baris maksimal 200 huruf")
	} else {
		it.Notes = string(n)
	}
	current, cost, err := opnameStock(tx, op.WarehouseID, it.ProductID, it.BatchNumber)
	if err != nil {
		return err
	}
	it.CostPerUnit, it.NeedsRecount = cost, false
	if in.PhysicalQty == nil {
		it.Uncounted, it.PhysicalQty, it.DifferenceQty, it.TotalVariance, it.SystemQty, it.CountedAt, it.CountedByName = true, 0, 0, 0, current, nil, ""
	} else {
		if q := *in.PhysicalQty; q < 0 || math.IsNaN(q) || math.IsInf(q, 0) || q > 99999999 {
			return docErr("Jumlah fisik tidak valid")
		}
		if fromExcel && it.ID != uuid.Nil {
			it.NeedsRecount = math.Abs(current-it.SystemQty) > qtyEps
		} else {
			it.SystemQty = current
		}
		now := time.Now()
		it.Uncounted, it.PhysicalQty, it.CountedAt, it.CountedByName = false, *in.PhysicalQty, &now, c.GetString("username")
		it.DifferenceQty = round4(it.PhysicalQty - it.SystemQty)
		it.TotalVariance = round2(it.DifferenceQty * cost)
	}
	if wasCounted && in.PhysicalQty != nil {
		it.Recounted = true // diubah setelah pernah dihitung = hitung ulang
	}
	if err := tx.Omit(clause.Associations).Save(&it).Error; err != nil {
		return err
	}
	return syncWebCount(tx, c, op, &it, in.PhysicalQty)
}

// syncWebCount menjaga jumlah fisik = jumlah hitungan: isian dari web / Excel dicatat sebagai hitungan "WEB"
// (selisihnya), sehingga hitungan HP berikutnya menambah, bukan menimpa, dan semuanya tetap bisa ditelusuri.
func syncWebCount(tx *gorm.DB, c *gin.Context, op *models.StockOpname, it *models.StockOpnameItem, physical *float64) error {
	if physical == nil {
		return tx.Model(&models.StockOpnameCount{}).Where("item_id = ? AND voided_at IS NULL", it.ID).
			Updates(map[string]interface{}{"voided_at": time.Now(), "voided_by": c.GetString("username"), "void_reason": "Dikosongkan dari web"}).Error
	}
	sum, _, err := stockCounts(tx, it.ID)
	if err != nil {
		return err
	}
	delta := round4(*physical - sum)
	if math.Abs(delta) <= qtyEps {
		return nil
	}
	uid, _ := c.MustGet("user_id").(uuid.UUID)
	return tx.Create(&models.StockOpnameCount{OpnameID: op.ID, ItemID: it.ID, CounterID: uid, CounterName: c.GetString("username"), Qty: delta, InputQty: delta, Source: "WEB"}).Error
}

// PUT /inventory/opname/:id/items
func (h *InventoryHandler) SaveOpnameItems(c *gin.Context) {
	var req struct {
		Items []opnameInput `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Isi minimal 1 hitungan", nil)
		return
	}
	ok := stockTx(c, func(tx *gorm.DB) error {
		var op models.StockOpname
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		for _, it := range req.Items {
			if err := saveOpnameItem(tx, c, &op, it, false); err != nil {
				return err
			}
		}
		return nil
	})
	if ok {
		utils.SendSuccess(c, fmt.Sprintf("%d hitungan disimpan", len(req.Items)), nil)
	}
}

var opnameHeaders = []string{"ID Baris (jangan diubah)", "Kode", "Nama Obat", "Rak", "No. Batch", "ED (YYYY-MM-DD)", "Satuan", "Stok Sistem", "FISIK", "Catatan"}

const opnameHeaderRow = 5

// GET /inventory/opname/:id/excel — lembar hitung; kolom FISIK diisi lalu berkasnya diimpor kembali.
func (h *InventoryHandler) ExportStockOpname(c *gin.Context) {
	op, rows, ok := h.loadOpname(c)
	if !ok {
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	const sh = "Opname"
	f.SetSheetName("Sheet1", sh)
	f.SetCellStr(sh, "B1", "STOCK OPNAME")
	f.SetCellStr(sh, "C1", op.OpnameNo)
	f.SetCellStr(sh, "B2", "Gudang")
	if op.Warehouse != nil {
		f.SetCellStr(sh, "C2", op.Warehouse.Name)
	}
	f.SetCellStr(sh, "B3", "Isi kolom FISIK (0 bila habis, kosongkan bila belum dihitung). Batch yang tidak ada di daftar: tambah baris di bawah, isi Kode, No. Batch, ED, FISIK.")
	for i, t := range opnameHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, opnameHeaderRow)
		f.SetCellStr(sh, cell, t)
	}
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D1FAE5"}}})
	text, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	f.SetColStyle(sh, "A:G", text)
	f.SetCellStyle(sh, "A5", "J5", bold)
	for i, r := range rows {
		n := opnameHeaderRow + 1 + i
		ed := ""
		if r.ExpiredDate != nil {
			ed = r.ExpiredDate.In(wibZone).Format("2006-01-02")
		}
		for col, v := range map[string]string{"A": r.ID.String(), "B": r.ProductCode, "C": r.ProductName, "D": r.Rack, "E": r.BatchNumber, "F": ed, "G": r.UnitName, "J": r.Notes} {
			f.SetCellStr(sh, col+strconv.Itoa(n), v)
		}
		f.SetCellFloat(sh, "H"+strconv.Itoa(n), r.SystemQty, -1, 64)
		if !r.Uncounted {
			f.SetCellFloat(sh, "I"+strconv.Itoa(n), r.PhysicalQty, -1, 64)
		}
	}
	for col, w := range map[string]float64{"B": 16, "C": 42, "D": 10, "E": 20, "F": 17, "G": 10, "H": 12, "I": 12, "J": 30} {
		f.SetColWidth(sh, col, col, w)
	}
	f.SetColVisible(sh, "A", false)
	f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: opnameHeaderRow, TopLeftCell: "A6", ActivePane: "bottomLeft"})
	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat berkas Excel", err.Error())
		return
	}
	c.Header("Content-Disposition", `attachment; filename="opname-`+strings.ReplaceAll(op.OpnameNo, "/", "-")+`.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// excelDate membaca tanggal yang diketik sebagai teks maupun tanggal asli Excel (angka seri).
func excelDate(s string) string {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 100000 {
		if t, err := excelize.ExcelDateToTime(n, false); err == nil {
			return t.Format("2006-01-02")
		}
	}
	for _, f := range []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006"} {
		if t, err := time.Parse(f, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// POST /inventory/opname/:id/import (multipart: file). Bila ada baris salah, tidak ada yang disimpan.
func (h *InventoryHandler) ImportStockOpname(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil || fh.Size > 10<<20 {
		utils.SendError(c, http.StatusBadRequest, "Pilih berkas Excel (.xlsx) maksimal 10 MB", nil)
		return
	}
	src, err := fh.Open()
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Berkas tidak bisa dibuka", nil)
		return
	}
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Berkas tidak bisa dibaca", nil)
		return
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 50 << 20, RawCellValue: true})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Berkas bukan Excel (.xlsx) yang benar", nil)
		return
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil || len(rows) < opnameHeaderRow || len(rows[opnameHeaderRow-1]) < 9 || rows[opnameHeaderRow-1][8] != opnameHeaders[8] {
		utils.SendError(c, http.StatusBadRequest, "Susunan kolom berubah. Pakai berkas hasil tombol Unduh Excel.", nil)
		return
	}
	saved, recount := 0, 0
	ok := stockTx(c, func(tx *gorm.DB) error {
		var op models.StockOpname
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		if len(rows[0]) < 3 || strings.TrimSpace(rows[0][2]) != op.OpnameNo {
			return docErr("Berkas ini bukan lembar " + op.OpnameNo)
		}
		var bad []string
		for i := opnameHeaderRow; i < len(rows); i++ {
			cell := func(n int) string {
				if n < len(rows[i]) {
					return strings.TrimSpace(rows[i][n])
				}
				return ""
			}
			if cell(8) == "" {
				continue
			}
			fail := func(msg string) { bad = append(bad, fmt.Sprintf("Baris %d: %s", i+1, msg)) }
			q, err := strconv.ParseFloat(strings.ReplaceAll(cell(8), ",", "."), 64)
			if err != nil {
				fail("FISIK harus angka (" + cell(8) + ")")
				continue
			}
			in := opnameInput{PhysicalQty: &q, Notes: cell(9)}
			if id := cell(0); id != "" {
				if in.ID, err = uuid.Parse(id); err != nil {
					fail("ID baris rusak")
					continue
				}
			} else {
				var p struct{ ID uuid.UUID }
				if err := tx.Raw("SELECT id FROM products WHERE company_id = ? AND code = ? AND deleted_at IS NULL LIMIT 1", op.CompanyID, cell(1)).Scan(&p).Error; err != nil {
					return err
				}
				in.ProductID = p.ID
				if in.ProductID == uuid.Nil {
					fail("kode obat " + cell(1) + " tidak ditemukan")
					continue
				}
				in.BatchNumber, in.ExpiredDate = cell(4), excelDate(cell(5))
			}
			if err := saveOpnameItem(tx, c, &op, in, true); err != nil {
				var de docErr
				if !errors.As(err, &de) {
					return err
				}
				fail(de.Error())
				continue
			}
			saved++
		}
		if len(bad) > 0 {
			more := ""
			if len(bad) > 10 {
				more = fmt.Sprintf("\n… dan %d baris lain", len(bad)-10)
			}
			return docErr("Tidak ada yang disimpan. Perbaiki dulu:\n" + strings.Join(bad[:min(len(bad), 10)], "\n") + more)
		}
		if saved == 0 {
			return docErr("Kolom FISIK masih kosong semua")
		}
		var n int64
		err := tx.Model(&models.StockOpnameItem{}).Where("opname_id = ? AND needs_recount", op.ID).Count(&n).Error
		recount = int(n)
		return err
	})
	if !ok {
		return
	}
	msg := fmt.Sprintf("%d hitungan diimpor.", saved)
	if recount > 0 {
		msg += fmt.Sprintf(" %d baris perlu dihitung ulang karena stoknya bergerak sejak lembar dibuat.", recount)
	}
	utils.SendSuccess(c, msg, gin.H{"saved": saved, "needs_recount": recount})
}

// POST /inventory/opname/:id/submit — ajukan ke penyetuju.
func (h *InventoryHandler) SubmitStockOpname(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var op models.StockOpname
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		var r struct{ Counted, Recount int }
		if err := tx.Raw(`SELECT COUNT(*) FILTER (WHERE NOT uncounted) AS counted, COUNT(*) FILTER (WHERE needs_recount) AS recount
			FROM stock_opname_items WHERE opname_id = ? AND deleted_at IS NULL`, op.ID).Scan(&r).Error; err != nil {
			return err
		}
		if r.Counted == 0 {
			return docErr("Belum ada obat yang dihitung")
		}
		if r.Recount > 0 {
			return docErr(fmt.Sprintf("%d baris harus dihitung ulang karena stoknya bergerak sejak lembar dibuat", r.Recount))
		}
		if n, err := opnameBigDiffRows(tx, op.ID); err != nil {
			return err
		} else if n > 0 {
			return docErr(fmt.Sprintf("%d baris selisihnya besar (20%% atau lebih dari stok sistem). Hitung ulang dulu (tombol Hitung Ulang) sebelum diajukan.", n))
		}
		return tx.Model(&op).Updates(map[string]interface{}{"status": opnameWaiting, "submitted_at": time.Now(), "submitted_by": userID,
			"submitted_by_name": c.GetString("username"), "reject_note": ""}).Error
	})
	if ok {
		utils.SendSuccess(c, "Stock opname "+op.OpnameNo+" diajukan, menunggu persetujuan", nil)
	}
}

// isSuperCtx: SuperAdmin atau Owner.
func isSuperCtx(c *gin.Context) bool {
	if roles, ok := c.Get("roles"); ok {
		if rs, ok := roles.([]string); ok {
			for _, r := range rs {
				if strings.EqualFold(r, "SuperAdmin") {
					return true
				}
			}
		}
	}
	return isOwnerCtx(c)
}

// POST /inventory/opname/:id/approve — selisih dibukukan ke stok per batch dan jurnal.
func (h *InventoryHandler) ApproveStockOpname(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var op models.StockOpname
	var gain, loss float64
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameWaiting); err != nil {
			return err
		}
		if op.SubmittedBy != nil && *op.SubmittedBy == userID && !isSuperCtx(c) {
			return docErr("Yang mengajukan tidak boleh menyetujui sendiri")
		}
		var items []models.StockOpnameItem
		if err := tx.Preload("Product").Where("opname_id = ? AND NOT uncounted AND difference_qty <> 0", op.ID).Order("product_id, batch_number").Find(&items).Error; err != nil {
			return err
		}
		for _, it := range items {
			name := ""
			if it.Product != nil {
				name = it.Product.Name
			}
			_, cost, err := opnameStock(tx, op.WarehouseID, it.ProductID, it.BatchNumber)
			if err != nil {
				return err
			}
			p := services.StockMutationParams{CompanyID: companyID, BranchID: op.BranchID, WarehouseID: op.WarehouseID, ProductID: it.ProductID, DocType: "OPNAME", DocNo: op.OpnameNo,
				Qty: math.Abs(it.DifferenceQty), UnitCost: cost, BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, CreatedBy: userID,
				Notes: strings.TrimSpace(fmt.Sprintf("Stock Opname %s (sistem %g, fisik %g) %s", op.OpnameNo, it.SystemQty, it.PhysicalQty, it.Notes))}
			if op.Kind == "SALDO_AWAL" {
				if it.DifferenceQty < 0 {
					return docErr(name + ": opname saldo awal tidak boleh mengurangi stok")
				}
				if cost <= 0 {
					return docErr(name + ": harga beli belum diisi di master item, nilai persediaan awal tidak bisa dihitung")
				}
			}
			value := p.Qty * cost
			if it.DifferenceQty > 0 {
				p.MovementType, p.ExactBatch = "IN", true
				if it.ExpiredDate != nil {
					if err := checkBatchED(tx, op.WarehouseID, it.ProductID, name, it.BatchNumber, *it.ExpiredDate); err != nil {
						return err
					}
				}
				if _, err := moveStock(tx, p); err != nil {
					return docErr(name + ": " + err.Error())
				}
				services.AssignExpiryBarcode(tx, op.WarehouseID, it.ProductID, it.BatchNumber, it.ExpiredDate)
				gain += value
			} else {
				p.MovementType, p.StrictBatch = "OUT", true
				p.ReverseAtCost = cost > 0 // keluar senilai harga beli terakhir, supaya nilai persediaan = nilai jurnal
				if _, err := moveStock(tx, p); err != nil {
					return docErr(fmt.Sprintf("%s. Stok ini terpakai setelah dihitung; kembalikan lembar lalu hitung ulang baris itu.", err.Error()))
				}
				loss += value
				value = -value
			}
			if err := tx.Model(&models.StockOpnameItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{"cost_per_unit": cost, "total_variance": round2(value)}).Error; err != nil {
				return err
			}
		}
		gain, loss = round2(gain), round2(loss)
		upd := map[string]interface{}{"status": opnameDone, "approved_at": time.Now(), "approved_by_name": c.GetString("username"), "gain_value": gain, "loss_value": loss}
		if op.Kind == "SALDO_AWAL" {
			if err := postOpeningStockJournal(tx, companyID, op.BranchID, userID, time.Now(), op.OpnameNo, gain); err != nil {
				return err
			}
		} else {
			accID, err := postOpnameDiffJournal(tx, &op, userID, gain, loss)
			if err != nil {
				return err
			}
			if accID != nil {
				upd["diff_account_id"] = *accID // akun yang dipakai tercatat di lembar
			}
		}
		return tx.Model(&op).Updates(upd).Error
	})
	if ok {
		utils.SendSuccess(c, "Stock opname "+op.OpnameNo+" disetujui, stok & jurnal sudah disesuaikan", nil)
	}
}

// POST /inventory/opname/:id/reject {note} — dikembalikan ke lembar hitung.
func (h *InventoryHandler) RejectStockOpname(c *gin.Context) {
	var req struct {
		Note string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)
	note := strings.TrimSpace(req.Note)
	if n := len([]rune(note)); n < 5 || n > 200 {
		utils.SendError(c, http.StatusBadRequest, "Isi alasan pengembalian (5 sampai 200 huruf)", nil)
		return
	}
	var op models.StockOpname
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameWaiting); err != nil {
			return err
		}
		return tx.Model(&op).Updates(map[string]interface{}{"status": opnameDraft, "reject_note": note}).Error
	})
	if ok {
		utils.SendSuccess(c, "Stock opname "+op.OpnameNo+" dikembalikan untuk dihitung ulang", nil)
	}
}

// DELETE /inventory/opname/:id?reason= — hanya lembar yang belum disetujui; stok belum berubah.
func (h *InventoryHandler) CancelStockOpname(c *gin.Context) {
	reason, ok := cancelReason(c)
	if !ok {
		return
	}
	var op models.StockOpname
	ok = stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft, opnameWaiting); err != nil {
			return err
		}
		return tx.Model(&op).Updates(cancelFields(c, reason)).Error
	})
	if ok {
		utils.SendSuccess(c, "Stock opname "+op.OpnameNo+" dibatalkan, stok tidak berubah", nil)
	}
}

// opnameHeldCheck: obat yang sedang diambil Picker / menunggu cek Checker secara fisik sudah keluar rak
// tetapi stoknya belum dipotong, sehingga tidak boleh dibekukan untuk dihitung.
func opnameHeldCheck(tx *gorm.DB, warehouseID uuid.UUID, productIDs []uuid.UUID) error {
	if len(productIDs) == 0 {
		return nil
	}
	held, err := services.HeldByWarehouse(tx, productIDs)
	if err != nil {
		return err
	}
	for _, h := range held {
		if h.WarehouseID == warehouseID && h.Qty > qtyEps {
			var name string
			_ = tx.Raw("SELECT name FROM products WHERE id = ?", h.ProductID).Scan(&name)
			return docErr(fmt.Sprintf("%s sedang ditahan nota di Picker/Checker (%s). Selesaikan nota itu dulu atau pilih obat lain.", name, ffQty(h.Qty)))
		}
	}
	return nil
}

// opnameBigDiffRows: baris dengan selisih besar (>= 20% stok sistem) yang belum dihitung ulang.
func opnameBigDiffRows(tx *gorm.DB, opnameID uuid.UUID) (int64, error) {
	var n int64
	err := tx.Raw(`SELECT COUNT(*) FROM stock_opname_items WHERE opname_id = ? AND deleted_at IS NULL AND NOT uncounted AND NOT recounted
		AND system_qty > 0 AND ABS(difference_qty) >= 1 AND ABS(difference_qty) / system_qty >= ?`, opnameID, opnameBigDiffRatio).Scan(&n).Error
	return n, err
}

// postOpeningStockJournal: stok awal dari opname saldo awal → Debit Persediaan, Kredit Modal / saldo awal
// (bukan Pendapatan Lain dan bukan pembelian), supaya persediaan tidak minus dan laba rugi tidak terganggu.
func postOpeningStockJournal(tx *gorm.DB, companyID, branchID, userID uuid.UUID, date time.Time, opnameNo string, value float64) error {
	if value <= 0 {
		return nil
	}
	desc := "Saldo awal persediaan " + opnameNo
	equity := services.ResolveSettingAccountCode(tx, companyID, "opening_stock_equity", "3-1000", "Modal Disetor", "EQUITY", "EQUITY", "CREDIT")
	_, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: branchID, Date: date, RefType: "OPNAME", RefNo: opnameNo, Description: desc, CreatedBy: userID,
		Entries: []services.JournalEntryParam{
			{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: value, Description: desc},
			{AccountCode: equity, Credit: value, Description: desc},
		}})
	return err
}

// opnameRackCond: obat "berada di rak R" bila R adalah rak satuan dasarnya (products.rack) ATAU rak salah satu
// satuannya (unit_racks, mis. rak dus). Dipakai cakupan lembar opname dan saringan rak di HP; alias tabel obat = p.
func opnameRackCond(r string) (string, []interface{}) {
	return ` AND (p.rack ILIKE ? OR EXISTS (SELECT 1 FROM unit_racks ur WHERE ur.product_id = p.id AND ur.deleted_at IS NULL AND ur.rack ILIKE ?))`, []interface{}{r, r}
}

// opnameNoRackCond: obat yang tidak punya rak sama sekali (satuan dasar maupun satuan lain).
const opnameNoRackCond = ` AND COALESCE(TRIM(p.rack), '') = '' AND NOT EXISTS (SELECT 1 FROM unit_racks ur WHERE ur.product_id = p.id AND ur.deleted_at IS NULL AND TRIM(ur.rack) <> '')`
