package handlers

import (
	"errors"
	"fmt"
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
	"gorm.io/gorm"
)

// Stock opname di HP gudang: hitung buta (stok sistem TIDAK pernah dikirim ke HP), beberapa penghitung
// sekaligus (hitungan saling menambah, tidak saling menimpa), semua hitungan tercatat per orang.
// Pengajuan & persetujuan tetap di web (alur lama).

const opnameBigDiffRatio = 0.2 // selisih >= 20% dari stok sistem wajib dihitung ulang sebelum diajukan

// stockCounts: jumlah hitungan aktif satu baris (satuan dasar).
func stockCounts(tx *gorm.DB, itemID uuid.UUID) (sum float64, n int64, err error) {
	var r struct {
		S float64
		N int64
	}
	err = tx.Raw(`SELECT COALESCE(SUM(qty), 0) AS s, COUNT(*) AS n FROM stock_opname_counts WHERE item_id = ? AND voided_at IS NULL AND deleted_at IS NULL`, itemID).Scan(&r).Error
	return round4(r.S), r.N, err
}

// recomputeOpnameItem menghitung ulang jumlah fisik satu baris dari hitungan yang masih berlaku.
func recomputeOpnameItem(tx *gorm.DB, op *models.StockOpname, itemID uuid.UUID, counter string) error {
	var it models.StockOpnameItem
	if err := tx.Where("id = ? AND opname_id = ?", itemID, op.ID).First(&it).Error; err != nil {
		return err
	}
	sum, n, err := stockCounts(tx, itemID)
	if err != nil {
		return err
	}
	if sum < 0 {
		return docErr("Jumlah hitungan tidak boleh negatif")
	}
	current, cost, err := opnameStock(tx, op.WarehouseID, it.ProductID, it.BatchNumber)
	if err != nil {
		return err
	}
	it.SystemQty, it.CostPerUnit, it.NeedsRecount = current, cost, false
	if n == 0 {
		it.Uncounted, it.PhysicalQty, it.DifferenceQty, it.TotalVariance, it.CountedAt, it.CountedByName = true, 0, 0, 0, nil, ""
	} else {
		now := time.Now()
		it.Uncounted, it.PhysicalQty, it.CountedAt, it.CountedByName = false, sum, &now, counter
		it.DifferenceQty = round4(sum - current)
		it.TotalVariance = round2(it.DifferenceQty * cost)
	}
	return tx.Save(&it).Error
}

// GET /stock-app/opname/sheets — lembar yang masih bisa dihitung (tanpa angka stok sistem).
func (h *InventoryHandler) AppOpnameSheets(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rows []struct {
		ID            uuid.UUID `json:"id"`
		OpnameNo      string    `json:"opname_no"`
		Date          time.Time `json:"date"`
		Scope         string    `json:"scope"`
		Notes         string    `json:"notes"`
		Kind          string    `json:"kind"`
		WarehouseName string    `json:"warehouse_name"`
		TotalRows     int       `json:"total_rows"`
		CountedRows   int       `json:"counted_rows"`
	}
	err := database.DB.Raw(`SELECT o.id, o.opname_no, o.date, o.scope, o.notes, o.kind, w.name AS warehouse_name,
			(SELECT COUNT(*) FROM stock_opname_items i WHERE i.opname_id = o.id AND i.deleted_at IS NULL) AS total_rows,
			(SELECT COUNT(*) FROM stock_opname_items i WHERE i.opname_id = o.id AND i.deleted_at IS NULL AND NOT i.uncounted) AS counted_rows
		FROM stock_opnames o JOIN warehouses w ON w.id = o.warehouse_id
		WHERE o.company_id = ? AND o.deleted_at IS NULL AND o.status = 'DRAFT' AND o.branch_id IN ? ORDER BY o.created_at DESC`, companyID, viewBranchIDs(c)).Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat lembar opname", err.Error())
		return
	}
	utils.SendSuccess(c, "Lembar opname", rows)
}

// GET /stock-app/opname/:id/items?q=&rack=&only_uncounted=1&limit=&offset=
func (h *InventoryHandler) AppOpnameItems(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var op models.StockOpname
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&op).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Lembar opname tidak ditemukan", nil)
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	cond, args := "", []interface{}{}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		cond += " AND (p.name ILIKE ? OR p.code ILIKE ? OR i.batch_number ILIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%", "%"+q+"%")
	}
	if r := strings.TrimSpace(c.Query("rack")); r == "__NONE__" { // obat yang belum punya rak
		cond += opnameNoRackCond
	} else if r != "" {
		rc, ra := opnameRackCond(r)
		cond += rc
		args = append(args, ra...)
	}
	if c.Query("only_uncounted") == "1" {
		cond += " AND i.uncounted"
	}
	if c.Query("only_counted") == "1" {
		cond += " AND NOT i.uncounted"
	}
	type row struct {
		ItemID       uuid.UUID  `json:"item_id"`
		ProductID    uuid.UUID  `json:"product_id"`
		Code         string     `json:"code"`
		Name         string     `json:"name"`
		Rack         string     `json:"rack"`
		UnitID       *uuid.UUID `json:"unit_id"`
		UnitName     string     `json:"unit_name"`
		BatchNumber  string     `json:"batch_number"`
		ExpiredDate  *time.Time `json:"expired_date"`
		Uncounted    bool       `json:"uncounted"`
		CountedTotal float64    `json:"counted_total"`
		Pas          bool       `json:"pas"` // sudah ditandai stok pas (angka stok sistem tidak ditampilkan)
		Mine         float64    `json:"mine"`
	}
	rows := []row{}
	// Hanya jumlah hitungan: kolom system_qty / difference_qty sengaja tidak dipilih (hitung buta)
	sql := `SELECT i.id AS item_id, i.product_id, p.code, p.name, p.rack, p.base_unit_id AS unit_id, COALESCE(u.name, 'PCS') AS unit_name, i.batch_number, i.expired_date, i.uncounted,
			COALESCE((SELECT SUM(qty) FROM stock_opname_counts k WHERE k.item_id = i.id AND k.source <> 'PAS' AND k.voided_at IS NULL AND k.deleted_at IS NULL), 0) AS counted_total,
			EXISTS (SELECT 1 FROM stock_opname_counts k WHERE k.item_id = i.id AND k.source = 'PAS' AND k.voided_at IS NULL AND k.deleted_at IS NULL) AS pas,
			COALESCE((SELECT SUM(qty) FROM stock_opname_counts k WHERE k.item_id = i.id AND k.counter_id = ? AND k.source <> 'PAS' AND k.voided_at IS NULL AND k.deleted_at IS NULL), 0) AS mine
		FROM stock_opname_items i JOIN products p ON p.id = i.product_id LEFT JOIN units u ON u.id = p.base_unit_id
		WHERE i.opname_id = ? AND i.deleted_at IS NULL` + cond + ` ORDER BY p.rack, p.name, i.expired_date NULLS FIRST, i.batch_number LIMIT ? OFFSET ?`
	all := append([]interface{}{userID, op.ID}, args...)
	all = append(all, limit, offset)
	if err := database.DB.Raw(sql, all...).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat baris opname", err.Error())
		return
	}
	var prog struct{ Total, Counted int64 }
	database.DB.Raw(`SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE NOT uncounted) AS counted FROM stock_opname_items WHERE opname_id = ? AND deleted_at IS NULL`, op.ID).Scan(&prog)
	utils.SendSuccess(c, "Baris opname", gin.H{"opname_no": op.OpnameNo, "status": op.Status, "kind": op.Kind, "rows": rows, "total_rows": prog.Total, "counted_rows": prog.Counted})
}

// POST /stock-app/opname/:id/resolve {code} — scan barcode obat → obat + satuan + baris lembar (tanpa stok sistem).
func (h *InventoryHandler) AppOpnameResolve(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Code      string     `json:"code"`
		ProductID *uuid.UUID `json:"product_id"` // pilih obat lewat pencarian nama (obat tanpa barcode)
	}
	if err := c.ShouldBindJSON(&req); err != nil || (strings.TrimSpace(req.Code) == "" && req.ProductID == nil) {
		utils.SendError(c, http.StatusBadRequest, "Kode kosong", nil)
		return
	}
	var op models.StockOpname
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&op).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Lembar opname tidak ditemukan", nil)
		return
	}
	code := normBarcode(req.Code)
	kind, productID, unitID := "UNKNOWN", uuid.Nil, uuid.Nil
	if req.ProductID != nil {
		kind, productID = "MANUAL", *req.ProductID
	} else if t, err := barcodeOwner(database.DB, companyID, code); err == nil && t != nil {
		kind, productID, unitID = "BARCODE", t.ProductID, t.UnitID
	} else if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencari barcode", err.Error())
		return
	} else {
		// Obat tanpa barcode boleh dikenali lewat kode obat persis (hanya bila belum ada barcode apa pun)
		if ids := resolveProductBarcode(database.DB, companyID, code); len(ids) == 1 {
			kind, productID = "KODE", ids[0]
		}
	}
	if kind == "UNKNOWN" {
		utils.SendSuccess(c, "Barcode belum dikenal", gin.H{"kind": kind})
		return
	}
	p, err := companyProduct(database.DB, companyID, productID)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	units := []gin.H{}
	if p.BaseUnitID != nil {
		units = append(units, gin.H{"unit_id": *p.BaseUnitID, "name": baseUnitName(&p), "multiplier": 1, "is_base": true})
		if unitID == uuid.Nil {
			unitID = *p.BaseUnitID
		}
	}
	var cvs []models.UnitConversion
	database.DB.Preload("FromUnit").Where("product_id = ? AND deleted_at IS NULL", p.ID).Order("multiplier").Find(&cvs)
	for _, cv := range cvs {
		n := ""
		if cv.FromUnit != nil {
			n = cv.FromUnit.Name
		}
		units = append(units, gin.H{"unit_id": cv.FromUnitID, "name": n, "multiplier": cv.Multiplier, "is_base": false})
	}
	var rows []struct {
		ItemID       uuid.UUID  `json:"item_id"`
		BatchNumber  string     `json:"batch_number"`
		ExpiredDate  *time.Time `json:"expired_date"`
		CountedTotal float64    `json:"counted_total"`
		Pas          bool       `json:"pas"` // sudah ditandai stok pas (angka stok sistem tidak ditampilkan)
	}
	database.DB.Raw(`SELECT i.id AS item_id, i.batch_number, i.expired_date,
		COALESCE((SELECT SUM(qty) FROM stock_opname_counts k WHERE k.item_id = i.id AND k.source <> 'PAS' AND k.voided_at IS NULL AND k.deleted_at IS NULL), 0) AS counted_total,
		EXISTS (SELECT 1 FROM stock_opname_counts k WHERE k.item_id = i.id AND k.source = 'PAS' AND k.voided_at IS NULL AND k.deleted_at IS NULL) AS pas
		FROM stock_opname_items i WHERE i.opname_id = ? AND i.product_id = ? AND i.deleted_at IS NULL ORDER BY i.expired_date NULLS FIRST, i.batch_number`, op.ID, p.ID).Scan(&rows)
	utils.SendSuccess(c, "Obat dikenal", gin.H{"kind": kind, "product": gin.H{"id": p.ID, "code": p.Code, "name": p.Name, "rack": p.Rack},
		"scanned_unit_id": unitID, "units": units, "rows": rows})
}

// unitMultiplier: pengali satuan input ke satuan dasar (nil = satuan dasar).
func unitMultiplier(tx *gorm.DB, p *models.Product, unitID *uuid.UUID) (float64, error) {
	if unitID == nil || p.BaseUnitID == nil || *unitID == *p.BaseUnitID {
		return 1, nil
	}
	var cv models.UnitConversion
	if err := tx.Where("product_id = ? AND from_unit_id = ? AND deleted_at IS NULL", p.ID, *unitID).First(&cv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, docErr("Satuan itu bukan satuan " + p.Name)
		}
		return 0, err
	}
	if cv.Multiplier <= 0 {
		return 0, docErr("Isi satuan " + p.Name + " belum benar di master item")
	}
	return cv.Multiplier, nil
}

type appCountReq struct {
	ItemID      *uuid.UUID `json:"item_id"`
	ProductID   *uuid.UUID `json:"product_id"`
	Label       string     `json:"label"` // label ED yang discan: menentukan batch dan ED
	Batch       string     `json:"batch"`
	ExpiredDate string     `json:"expired_date"`
	UnitID      *uuid.UUID `json:"unit_id"`
	Qty         float64    `json:"qty"`
	Zero        bool       `json:"zero"` // obat sudah dicek dan TIDAK ADA di rak: dicatat sebagai hitungan 0 (selalu mengganti)
	// Set = true: jumlah yang diketik MENGGANTI hitungan batch itu (input terakhir yang berlaku); hitungan lama diarsipkan.
	// Set = false (scan label ED, +1): menambah hitungan.
	Set     bool   `json:"set"`
	Barcode string `json:"barcode"`
}

// POST /stock-app/opname/:id/count — tambah satu hitungan.
func (h *InventoryHandler) AppOpnameCount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req appCountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data hitungan tidak valid", err.Error())
		return
	}
	if req.Zero {
		req.Qty = 0
	}
	if (req.Qty <= 0 && !req.Zero) || req.Qty < 0 || math.IsNaN(req.Qty) || math.IsInf(req.Qty, 0) || req.Qty > 99999999 {
		utils.SendError(c, http.StatusBadRequest, "Jumlah hitungan harus lebih dari 0", nil)
		return
	}
	if req.Zero && req.ItemID == nil {
		utils.SendError(c, http.StatusBadRequest, "Hitungan 0 hanya untuk baris yang sudah ada di lembar", nil)
		return
	}
	var op models.StockOpname
	var out gin.H
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		var it models.StockOpnameItem
		if req.ItemID != nil {
			if err := tx.Where("id = ? AND opname_id = ?", *req.ItemID, op.ID).First(&it).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return docErr("Baris tidak ada di lembar opname ini")
				}
				return err
			}
		} else {
			if req.ProductID == nil {
				return docErr("Pilih obat terlebih dulu")
			}
			p, err := companyProduct(tx, companyID, *req.ProductID)
			if err != nil {
				return err
			}
			batch, exp := strings.TrimSpace(req.Batch), parseDateStrPtr(&req.ExpiredDate)
			if lbl := strings.TrimSpace(req.Label); lbl != "" {
				pc, b, ed, okp := services.ParseExpiryBarcode(lbl)
				if !okp {
					return docErr("Label ED tidak dikenali. Scan label ED yang ditempel di barang.")
				}
				if pc != "" && !strings.EqualFold(pc, p.Code) {
					return docErr("Label ED ini milik obat lain (" + pc + ")")
				}
				t, _ := time.Parse("060102", ed)
				batch, exp = b, &t
			}
			res := tx.Where("opname_id = ? AND product_id = ? AND batch_number = ?", op.ID, p.ID, batch).Limit(1).Find(&it)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 { // batch tidak ada di lembar: temuan baru (batch & ED wajib)
				if batch == "" || exp == nil {
					return docErr(p.Name + ": scan label ED (atau isi batch dan ED) untuk batch yang belum ada di lembar")
				}
				if len([]rune(batch)) > 100 {
					return docErr("No. Batch terlalu panjang")
				}
				if err := tx.Exec("SELECT id FROM warehouses WHERE id = ? FOR UPDATE", op.WarehouseID).Error; err != nil {
					return err
				}
				if err := opnameOverlap(tx, &op, []uuid.UUID{p.ID}); err != nil {
					return err
				}
				if err := checkBatchED(tx, op.WarehouseID, p.ID, p.Name, batch, *exp); err != nil {
					return err
				}
				cur, cost, err := opnameStock(tx, op.WarehouseID, p.ID, batch)
				if err != nil {
					return err
				}
				it = models.StockOpnameItem{OpnameID: op.ID, ProductID: p.ID, BatchNumber: batch, ExpiredDate: exp, SystemQty: cur, CostPerUnit: cost, Uncounted: true}
				if err := tx.Omit("Product").Create(&it).Error; err != nil {
					return err
				}
			} else if exp != nil && it.ExpiredDate != nil && it.ExpiredDate.Format("060102") != exp.Format("060102") {
				return docErr(fmt.Sprintf("ED label (%s) tidak sama dengan ED batch %s di lembar (%s)", exp.Format("02-01-2006"), batch, it.ExpiredDate.Format("02-01-2006")))
			}
		}
		p, err := companyProduct(tx, companyID, it.ProductID)
		if err != nil {
			return err
		}
		mult, err := unitMultiplier(tx, &p, req.UnitID)
		if err != nil {
			return err
		}
		src := "MANUAL"
		if strings.TrimSpace(req.Barcode) != "" || strings.TrimSpace(req.Label) != "" {
			src = "SCAN"
		}
		replaced := 0.0
		if req.Set || req.Zero {
			prev, n, err := stockCounts(tx, it.ID)
			if err != nil {
				return err
			}
			if n > 0 {
				replaced = prev
				if err := tx.Model(&models.StockOpnameCount{}).Where("item_id = ? AND voided_at IS NULL", it.ID).
					Updates(map[string]interface{}{"voided_at": time.Now(), "voided_by": c.GetString("username"), "void_reason": "Diganti input terakhir oleh " + c.GetString("username")}).Error; err != nil {
					return err
				}
			}
		}
		cnt := models.StockOpnameCount{OpnameID: op.ID, ItemID: it.ID, CounterID: userID, CounterName: c.GetString("username"), Qty: round4(req.Qty * mult),
			InputQty: req.Qty, UnitID: req.UnitID, Source: src, Barcode: strings.TrimSpace(req.Barcode + " " + req.Label)}
		if err := tx.Create(&cnt).Error; err != nil {
			return err
		}
		if err := recomputeOpnameItem(tx, &op, it.ID, c.GetString("username")); err != nil {
			return err
		}
		total, _, _ := stockCounts(tx, it.ID)
		c.Set("audit_doc_no", op.OpnameNo)
		if req.Set || req.Zero {
			c.Set("audit_note", fmt.Sprintf("%s batch %s diset menjadi %s (satuan dasar, sebelumnya %s), sumber %s", p.Name, it.BatchNumber, ffQty(cnt.Qty), ffQty(replaced), src))
		} else {
			c.Set("audit_note", fmt.Sprintf("%s batch %s +%s (satuan dasar), sumber %s", p.Name, it.BatchNumber, ffQty(cnt.Qty), src))
		}
		out = gin.H{"count_id": cnt.ID, "item_id": it.ID, "product_name": p.Name, "batch_number": it.BatchNumber, "counted_total": total, "added": cnt.Qty, "replaced": replaced}
		return nil
	})
	if ok {
		utils.SendCreated(c, "Hitungan dicatat", out)
	}
}

// POST /stock-app/opname/:id/counts/:cid/void {reason} — batalkan hitungan sendiri (admin: siapa pun).
func (h *InventoryHandler) AppOpnameVoid(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	cid, err := uuid.Parse(c.Param("cid"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	var op models.StockOpname
	var total float64
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		var cnt models.StockOpnameCount
		if err := tx.Where("id = ? AND opname_id = ? AND voided_at IS NULL", cid, op.ID).First(&cnt).Error; err != nil {
			return docErr("Hitungan tidak ditemukan atau sudah dibatalkan")
		}
		if cnt.CounterID != userID && !isSuperCtx(c) && !isAdminLike(c) {
			return docErr("Anda hanya bisa membatalkan hitungan sendiri")
		}
		now := time.Now()
		reason := strings.TrimSpace(req.Reason)
		if len([]rune(reason)) > 200 {
			reason = string([]rune(reason)[:200])
		}
		if err := tx.Model(&cnt).Updates(map[string]interface{}{"voided_at": now, "voided_by": c.GetString("username"), "void_reason": reason}).Error; err != nil {
			return err
		}
		if err := recomputeOpnameItem(tx, &op, cnt.ItemID, c.GetString("username")); err != nil {
			return err
		}
		c.Set("audit_doc_no", op.OpnameNo)
		c.Set("audit_note", fmt.Sprintf("hitungan %s oleh %s dibatalkan: %s", ffQty(cnt.Qty), cnt.CounterName, reason))
		total, _, _ = stockCounts(tx, cnt.ItemID)
		return nil
	})
	if ok {
		utils.SendSuccess(c, "Hitungan dibatalkan", gin.H{"counted_total": total})
	}
}

// GET /stock-app/opname/:id/my-counts — 30 hitungan terakhir milik sendiri (untuk dibatalkan bila salah).
func (h *InventoryHandler) AppOpnameMyCounts(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	rows := []struct {
		ID          uuid.UUID `json:"id"`
		ItemID      uuid.UUID `json:"item_id"`
		ProductName string    `json:"product_name"`
		BatchNumber string    `json:"batch_number"`
		Qty         float64   `json:"qty"`
		InputQty    float64   `json:"input_qty"`
		Source      string    `json:"source"`
		CreatedAt   time.Time `json:"created_at"`
	}{}
	database.DB.Raw(`SELECT k.id, k.item_id, p.name AS product_name, i.batch_number, CASE WHEN k.source = 'PAS' THEN 0 ELSE k.qty END AS qty, CASE WHEN k.source = 'PAS' THEN 0 ELSE k.input_qty END AS input_qty, k.source, k.created_at
		FROM stock_opname_counts k JOIN stock_opname_items i ON i.id = k.item_id JOIN products p ON p.id = i.product_id
		WHERE k.opname_id = ? AND k.counter_id = ? AND k.voided_at IS NULL AND k.deleted_at IS NULL ORDER BY k.created_at DESC LIMIT 30`, c.Param("id"), userID).Scan(&rows)
	utils.SendSuccess(c, "Hitungan saya", rows)
}

// GET /inventory/opname/:id/items/:itemId/counts — siapa menghitung berapa (admin, untuk telusur selisih).
func (h *InventoryHandler) OpnameItemCounts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	rows := []models.StockOpnameCount{}
	database.DB.Where("opname_id = ? AND item_id = ? AND EXISTS (SELECT 1 FROM stock_opnames o WHERE o.id = opname_id AND o.company_id = ?)", c.Param("id"), c.Param("itemId"), companyID).
		Order("created_at").Find(&rows)
	utils.SendSuccess(c, "Hitungan baris", rows)
}

// POST /inventory/opname/:id/items/:itemId/recount — arsipkan semua hitungan baris ini dan minta dihitung ulang.
func (h *InventoryHandler) RecountOpnameItem(c *gin.Context) {
	itemID, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var op models.StockOpname
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := lockOpname(tx, c, &op, opnameDraft); err != nil {
			return err
		}
		var it models.StockOpnameItem
		if err := tx.Where("id = ? AND opname_id = ?", itemID, op.ID).First(&it).Error; err != nil {
			return err
		}
		now := time.Now()
		if err := tx.Model(&models.StockOpnameCount{}).Where("item_id = ? AND voided_at IS NULL", itemID).
			Updates(map[string]interface{}{"voided_at": now, "voided_by": c.GetString("username"), "void_reason": "Hitung ulang"}).Error; err != nil {
			return err
		}
		c.Set("audit_doc_no", op.OpnameNo)
		c.Set("audit_note", "semua hitungan baris diarsipkan untuk dihitung ulang")
		if err := recomputeOpnameItem(tx, &op, itemID, c.GetString("username")); err != nil {
			return err
		}
		return tx.Model(&models.StockOpnameItem{}).Where("id = ?", itemID).Update("recounted", true).Error
	})
	if ok {
		utils.SendSuccess(c, "Baris dikembalikan untuk dihitung ulang", nil)
	}
}

// GET /stock-app/products?q= — cari obat lewat nama / kode untuk dihitung atau didaftarkan barcodenya (maks 30).
func (h *InventoryHandler) AppProductSearch(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) < 2 {
		utils.SendSuccess(c, "Ketik minimal 2 huruf", []gin.H{})
		return
	}
	rows := []struct {
		ID         uuid.UUID `json:"id"`
		Code       string    `json:"code"`
		Name       string    `json:"name"`
		Rack       string    `json:"rack"`
		UnitName   string    `json:"unit_name"`
		HasBarcode bool      `json:"has_barcode"`
	}{}
	database.DB.Raw(`SELECT p.id, p.code, p.name, p.rack, COALESCE(u.name, '') AS unit_name, COALESCE(TRIM(p.barcode), '') <> '' AS has_barcode
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active AND (p.name ILIKE ? OR p.code ILIKE ?) ORDER BY p.name LIMIT 30`,
		companyID, "%"+q+"%", "%"+q+"%").Scan(&rows)
	utils.SendSuccess(c, "Obat", rows)
}

// GET /stock-app/opname/:id/racks — daftar rak di lembar beserta progres hitungnya (untuk filter & pembagian kerja per rak).
func (h *InventoryHandler) AppOpnameRacks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var op models.StockOpname
	if err := database.DB.Scopes(branchScope(c, "branch_id")).Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&op).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Lembar opname tidak ditemukan", nil)
		return
	}
	rows := []struct {
		Rack    string `json:"rack"`
		Total   int    `json:"total"`
		Counted int    `json:"counted"`
	}{}
	// satu obat muncul di tiap rak yang memuatnya (rak satuan dasar dan rak satuan lain)
	if err := database.DB.Raw(`SELECT COALESCE(r.rack, '') AS rack, COUNT(*) AS total, COUNT(*) FILTER (WHERE NOT i.uncounted) AS counted
		FROM stock_opname_items i JOIN products p ON p.id = i.product_id
		LEFT JOIN LATERAL (SELECT DISTINCT x AS rack FROM (SELECT NULLIF(TRIM(p.rack), '') AS x UNION ALL
			SELECT NULLIF(TRIM(ur.rack), '') FROM unit_racks ur WHERE ur.product_id = p.id AND ur.deleted_at IS NULL) s WHERE x IS NOT NULL) r ON true
		WHERE i.opname_id = ? AND i.deleted_at IS NULL GROUP BY 1 ORDER BY (COALESCE(r.rack, '') = ''), 1`, op.ID).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat rak", err.Error())
		return
	}
	utils.SendSuccess(c, "Rak di lembar", rows)
}
