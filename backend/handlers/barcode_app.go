package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Pendaftaran barcode pabrik lewat scan di HP gudang.
//
//	BELUM    : satuan belum punya barcode (kolom barcode kosong)
//	MENUNGGU : sudah diusulkan (barcode_claims), belum berlaku
//	AKTIF    : berlaku (tersimpan di products.barcode / unit_conversions.barcode, dipakai scan & impor)
//
// Barcode menjadi AKTIF bila (1) dua orang berbeda mengusulkan barcode yang sama untuk satuan yang sama
// (konsensus), atau (2) disetujui checker / admin (bukan pengusulnya). Barcode yang diklaim dua obat
// berbeda menjadi KONFLIK dan hanya admin yang bisa memutuskan.

// canVerifyBarcode: picker biasa tidak boleh memverifikasi; checker dan admin boleh.
func canVerifyBarcode(c *gin.Context) bool {
	return isSuperCtx(c) || isUserChecker(c) || !isUserGudang(c)
}

func normBarcode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

type barcodeTarget struct {
	ProductID    uuid.UUID
	ProductCode  string
	ProductName  string
	UnitID       uuid.UUID
	UnitName     string
	Multiplier   float64
	ConversionID *uuid.UUID
	Barcode      string // barcode aktif saat ini
}

// barcodeTargetFor menentukan satuan pemilik barcode: satuan dasar atau salah satu satuan besar.
func barcodeTargetFor(tx *gorm.DB, companyID, productID, unitID uuid.UUID) (*barcodeTarget, error) {
	var p models.Product
	if err := tx.Preload("BaseUnit").Where("id = ? AND company_id = ? AND deleted_at IS NULL", productID, companyID).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, docErr("Obat tidak ditemukan")
		}
		return nil, err
	}
	t := &barcodeTarget{ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, UnitID: unitID, Multiplier: 1}
	if p.BaseUnitID != nil && *p.BaseUnitID == unitID {
		t.Barcode = p.Barcode
		if p.BaseUnit != nil {
			t.UnitName = p.BaseUnit.Name
		}
		return t, nil
	}
	var cv models.UnitConversion
	if err := tx.Preload("FromUnit").Where("product_id = ? AND from_unit_id = ? AND deleted_at IS NULL", p.ID, unitID).First(&cv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, docErr("Satuan itu bukan satuan " + p.Name)
		}
		return nil, err
	}
	t.ConversionID, t.Multiplier, t.Barcode = &cv.ID, cv.Multiplier, cv.Barcode
	if cv.FromUnit != nil {
		t.UnitName = cv.FromUnit.Name
	}
	return t, nil
}

// barcodeOwner mencari pemilik AKTIF sebuah barcode (nil = bebas).
func barcodeOwner(tx *gorm.DB, companyID uuid.UUID, code string) (*barcodeTarget, error) {
	var r struct {
		ProductID    uuid.UUID
		UnitID       uuid.UUID
		ConversionID *uuid.UUID
	}
	res := tx.Raw(`SELECT p.id AS product_id, p.base_unit_id AS unit_id, NULL::uuid AS conversion_id FROM products p
			WHERE p.company_id = ? AND p.deleted_at IS NULL AND UPPER(TRIM(p.barcode)) = ?
		UNION ALL SELECT p.id, uc.from_unit_id, uc.id FROM unit_conversions uc JOIN products p ON p.id = uc.product_id
			WHERE p.company_id = ? AND p.deleted_at IS NULL AND uc.deleted_at IS NULL AND UPPER(TRIM(uc.barcode)) = ? LIMIT 1`,
		companyID, code, companyID, code).Scan(&r)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return barcodeTargetFor(tx, companyID, r.ProductID, r.UnitID)
}

// activateBarcode menuliskan barcode ke master (satu-satunya jalur HP mengubah master barcode).
func activateBarcode(tx *gorm.DB, t *barcodeTarget, code string) error {
	if t.ConversionID == nil {
		return tx.Model(&models.Product{}).Where("id = ?", t.ProductID).Update("barcode", code).Error
	}
	return tx.Model(&models.UnitConversion{}).Where("id = ?", *t.ConversionID).Update("barcode", code).Error
}

func (t *barcodeTarget) label() string { return t.ProductName + " (" + t.UnitName + ")" }

// GET /warehouse/barcode/lookup?code=
func (h *MasterHandler) BarcodeLookup(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	code := normBarcode(c.Query("code"))
	if code == "" {
		utils.SendError(c, http.StatusBadRequest, "Barcode kosong", nil)
		return
	}
	owner, err := barcodeOwner(database.DB, companyID, code)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencari barcode", err.Error())
		return
	}
	if owner != nil {
		utils.SendSuccess(c, "Barcode dikenal", gin.H{"status": "AKTIF", "target": owner})
		return
	}
	var pending []models.BarcodeClaim
	database.DB.Where("company_id = ? AND UPPER(barcode) = ? AND status IN ('MENUNGGU','KONFLIK')", companyID, code).Order("created_at").Find(&pending)
	if len(pending) > 0 {
		out := []gin.H{}
		for _, cl := range pending {
			if t, e := barcodeTargetFor(database.DB, companyID, cl.ProductID, cl.UnitID); e == nil {
				out = append(out, gin.H{"claim_id": cl.ID, "status": cl.Status, "target": t, "set_by": cl.SetByName})
			}
		}
		utils.SendSuccess(c, "Barcode menunggu verifikasi", gin.H{"status": "MENUNGGU", "claims": out})
		return
	}
	utils.SendSuccess(c, "Barcode belum terdaftar", gin.H{"status": "BELUM"})
}

// GET /warehouse/barcode/missing?q=&rack=&limit=&offset=
func (h *MasterHandler) BarcodeMissing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	// status: BELUM (bawaan) = belum punya barcode, SUDAH = sudah punya, SEMUA = keduanya
	status := strings.ToUpper(c.DefaultQuery("status", "BELUM"))
	bc := func(col string) string {
		switch status {
		case "SUDAH":
			return " AND COALESCE(TRIM(" + col + "), '') <> ''"
		case "SEMUA":
			return ""
		}
		return " AND COALESCE(TRIM(" + col + "), '') = ''"
	}
	cond, args := "", []interface{}{}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		cond += " AND (p.name ILIKE ? OR p.code ILIKE ?)"
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if r := strings.TrimSpace(c.Query("rack")); r != "" {
		cond += " AND p.rack ILIKE ?"
		args = append(args, r)
	}
	type row struct {
		ProductID    uuid.UUID  `json:"product_id"`
		Code         string     `json:"code"`
		Name         string     `json:"name"`
		Rack         string     `json:"rack"`
		UnitID       uuid.UUID  `json:"unit_id"`
		UnitName     string     `json:"unit_name"`
		Multiplier   float64    `json:"multiplier"`
		ConversionID *uuid.UUID `json:"conversion_id"`
		Barcode      string     `json:"barcode"`
		HasBarcode   bool       `json:"has_barcode"`
		Pending      int        `json:"pending"`
		Mine         bool       `json:"mine"`
	}
	sql := `SELECT * FROM (
		SELECT p.id AS product_id, p.code, p.name, p.rack, p.base_unit_id AS unit_id, COALESCE(u.name, '') AS unit_name, 1::float AS multiplier, NULL::uuid AS conversion_id, COALESCE(TRIM(p.barcode), '') AS barcode
			FROM products p LEFT JOIN units u ON u.id = p.base_unit_id
			WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active AND p.base_unit_id IS NOT NULL` + bc("p.barcode") + cond + `
		UNION ALL
		SELECT p.id, p.code, p.name, p.rack, uc.from_unit_id, COALESCE(u.name, ''), uc.multiplier::float, uc.id, COALESCE(TRIM(uc.barcode), '')
			FROM unit_conversions uc JOIN products p ON p.id = uc.product_id LEFT JOIN units u ON u.id = uc.from_unit_id
			WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active AND uc.deleted_at IS NULL` + bc("uc.barcode") + cond + `
	) m ORDER BY m.rack, m.name, m.multiplier LIMIT ? OFFSET ?`
	all := append(append([]interface{}{companyID}, args...), append([]interface{}{companyID}, args...)...)
	all = append(all, limit, offset)
	rows := []row{}
	if err := database.DB.Raw(sql, all...).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat daftar", err.Error())
		return
	}
	for i := range rows {
		rows[i].HasBarcode = rows[i].Barcode != ""
		var cl []models.BarcodeClaim
		database.DB.Select("set_by").Where("company_id = ? AND product_id = ? AND unit_id = ? AND status IN ('MENUNGGU','KONFLIK')", companyID, rows[i].ProductID, rows[i].UnitID).Find(&cl)
		rows[i].Pending = len(cl)
		for _, x := range cl {
			if x.SetBy == userID {
				rows[i].Mine = true
			}
		}
	}
	var total int64
	database.DB.Raw(`SELECT (SELECT COUNT(*) FROM products p WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active AND p.base_unit_id IS NOT NULL AND COALESCE(TRIM(p.barcode), '') = '')
		+ (SELECT COUNT(*) FROM unit_conversions uc JOIN products p ON p.id = uc.product_id WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active AND uc.deleted_at IS NULL AND COALESCE(TRIM(uc.barcode), '') = '')`, companyID, companyID).Scan(&total)
	utils.SendSuccess(c, "Satuan tanpa barcode", gin.H{"rows": rows, "total_missing": total})
}

// POST /warehouse/barcode/assign {barcode, product_id, unit_id}
func (h *MasterHandler) BarcodeAssign(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Barcode   string    `json:"barcode" binding:"required"`
		ProductID uuid.UUID `json:"product_id" binding:"required"`
		UnitID    uuid.UUID `json:"unit_id" binding:"required"`
		Source    string    `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data barcode tidak valid", err.Error())
		return
	}
	code := normBarcode(req.Barcode)
	if !barcodePattern.MatchString(code) {
		utils.SendError(c, http.StatusBadRequest, "Barcode hanya boleh huruf, angka, '-' atau '.', panjang 4–50", nil)
		return
	}
	src := "SCAN"
	if req.Source == "OPNAME" {
		src = "OPNAME"
	}
	var out models.BarcodeClaim
	var msg, target string
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "barcode:"+companyID.String()+":"+code).Error; err != nil {
			return err
		}
		t, err := barcodeTargetFor(tx, companyID, req.ProductID, req.UnitID)
		if err != nil {
			return err
		}
		target = t.label()
		if strings.TrimSpace(t.Barcode) != "" {
			return docErr(fmt.Sprintf("%s sudah punya barcode %s. Perubahan barcode hanya oleh Admin di Master Item.", t.label(), t.Barcode))
		}
		if o, err := barcodeOwner(tx, companyID, code); err != nil {
			return err
		} else if o != nil {
			return docErr(fmt.Sprintf("Barcode %s sudah dipakai %s.", code, o.label()))
		}
		// Scan pertama langsung berlaku (keputusan: tanpa antrean verifikasi). Tetap tercatat di riwayat dan log aktivitas;
		// hanya satuan yang barcodenya masih kosong dan barcode yang belum dipakai obat lain yang bisa dipasang.
		now := time.Now()
		out = models.BarcodeClaim{CompanyID: companyID, ProductID: t.ProductID, UnitID: t.UnitID, ConversionID: t.ConversionID, Barcode: code, Status: "AKTIF", Source: src,
			SetBy: userID, SetByName: c.GetString("username"), VerifiedBy: &userID, VerifiedName: c.GetString("username"), VerifiedAt: &now, VerifyHow: "LANGSUNG"}
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		msg = "Barcode " + code + " langsung aktif untuk " + t.label() + "."
		if err := finishBarcodeActivation(tx, companyID, t, code, out.ID); err != nil {
			return err
		}
		// usulan lama (antrean verifikasi) untuk barcode yang sama di obat lain otomatis ditolak
		return tx.Model(&models.BarcodeClaim{}).Where("company_id = ? AND UPPER(barcode) = ? AND status IN ('MENUNGGU','KONFLIK') AND id <> ?", companyID, code, out.ID).
			Updates(map[string]interface{}{"status": "DITOLAK", "note": "Barcode dipasang langsung ke " + t.label()}).Error
	})
	c.Set("audit_doc_no", code)
	if msg != "" {
		c.Set("audit_note", fmt.Sprintf("barcode %s untuk %s: %s", code, target, msg))
	} else if target != "" {
		c.Set("audit_note", fmt.Sprintf("barcode %s untuk %s", code, target))
	}
	if ok {
		utils.SendCreated(c, msg, gin.H{"claim": out, "message": msg})
	}
}

// finishBarcodeActivation: tulis ke master, tolak usulan lain untuk satuan yang sama.
func finishBarcodeActivation(tx *gorm.DB, companyID uuid.UUID, t *barcodeTarget, code string, keep uuid.UUID) error {
	if err := activateBarcode(tx, t, code); err != nil {
		return err
	}
	return tx.Model(&models.BarcodeClaim{}).
		Where("company_id = ? AND product_id = ? AND unit_id = ? AND status IN ('MENUNGGU','KONFLIK') AND id <> ?", companyID, t.ProductID, t.UnitID, keep).
		Updates(map[string]interface{}{"status": "DITOLAK", "note": "Satuan ini sudah memakai barcode " + code}).Error
}

// GET /warehouse/barcode/claims?status=MENUNGGU|KONFLIK
func (h *MasterHandler) BarcodeClaims(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	status := c.DefaultQuery("status", "MENUNGGU")
	if status != "MENUNGGU" && status != "KONFLIK" && status != "AKTIF" && status != "DITOLAK" {
		utils.SendError(c, http.StatusBadRequest, "Status tidak dikenal", nil)
		return
	}
	var claims []models.BarcodeClaim
	database.DB.Where("company_id = ? AND status = ?", companyID, status).Order("created_at DESC").Limit(200).Find(&claims)
	out := []gin.H{}
	for _, cl := range claims {
		t, err := barcodeTargetFor(database.DB, companyID, cl.ProductID, cl.UnitID)
		if err != nil {
			continue
		}
		out = append(out, gin.H{"id": cl.ID, "barcode": cl.Barcode, "status": cl.Status, "set_by": cl.SetByName, "created_at": cl.CreatedAt, "note": cl.Note,
			"product_id": t.ProductID, "product_code": t.ProductCode, "product_name": t.ProductName, "unit_id": t.UnitID, "unit_name": t.UnitName})
	}
	utils.SendSuccess(c, "Usulan barcode", out)
}

// POST /warehouse/barcode/claims/:id/verify {approve, note}
func (h *MasterHandler) BarcodeVerify(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if !canVerifyBarcode(c) {
		utils.SendError(c, http.StatusForbidden, "Verifikasi barcode hanya untuk Checker atau Admin.", nil)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Approve bool   `json:"approve"`
		Note    string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)
	var msg string
	ok := stockTx(c, func(tx *gorm.DB) error {
		var cl models.BarcodeClaim
		if err := tx.Where("id = ? AND company_id = ?", id, companyID).First(&cl).Error; err != nil {
			return err
		}
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "barcode:"+companyID.String()+":"+cl.Barcode).Error; err != nil {
			return err
		}
		if err := tx.First(&cl, "id = ?", id).Error; err != nil { // baca ulang setelah mengunci
			return err
		}
		if cl.Status != "MENUNGGU" && cl.Status != "KONFLIK" {
			return docErr("Usulan ini sudah diproses (" + cl.Status + ")")
		}
		if cl.Status == "KONFLIK" && !isSuperCtx(c) && !isAdminLike(c) {
			return docErr("Barcode yang diklaim dua obat hanya bisa diputuskan Admin.")
		}
		if cl.SetBy == userID && !isSuperCtx(c) {
			return docErr("Usulan barcode tidak boleh disetujui oleh pengusulnya sendiri.")
		}
		now := time.Now()
		how := "CHECKER"
		if isSuperCtx(c) || isAdminLike(c) {
			how = "ADMIN"
		}
		upd := map[string]interface{}{"verified_by": userID, "verified_name": c.GetString("username"), "verified_at": now, "verify_how": how, "note": strings.TrimSpace(req.Note)}
		if !req.Approve {
			upd["status"] = "DITOLAK"
			msg = "Usulan barcode ditolak."
			return tx.Model(&cl).Updates(upd).Error
		}
		t, err := barcodeTargetFor(tx, companyID, cl.ProductID, cl.UnitID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(t.Barcode) != "" {
			return docErr(t.label() + " sudah punya barcode " + t.Barcode)
		}
		if o, err := barcodeOwner(tx, companyID, cl.Barcode); err != nil {
			return err
		} else if o != nil {
			return docErr(fmt.Sprintf("Barcode %s sudah dipakai %s.", cl.Barcode, o.label()))
		}
		upd["status"] = "AKTIF"
		if err := tx.Model(&cl).Updates(upd).Error; err != nil {
			return err
		}
		msg = "Barcode " + cl.Barcode + " aktif untuk " + t.label() + "."
		if err := finishBarcodeActivation(tx, companyID, t, cl.Barcode, cl.ID); err != nil {
			return err
		}
		// usulan barcode sama untuk obat lain (konflik) otomatis ditolak
		return tx.Model(&models.BarcodeClaim{}).Where("company_id = ? AND UPPER(barcode) = ? AND status IN ('MENUNGGU','KONFLIK') AND id <> ?", companyID, cl.Barcode, cl.ID).
			Updates(map[string]interface{}{"status": "DITOLAK", "note": "Barcode diputuskan milik " + t.label()}).Error
	})
	c.Set("audit_note", msg)
	if ok {
		utils.SendSuccess(c, msg, nil)
	}
}

// isAdminLike: bukan petugas lapangan (picker / checker / sopir) — admin yang punya hak modulnya.
func isAdminLike(c *gin.Context) bool {
	return !isUserGudang(c) && !isUserChecker(c)
}

// GET /stock-app/barcode/progress — papan kemajuan: berapa satuan sudah / belum punya barcode, usulan menunggu, konflik.
func (h *MasterHandler) BarcodeProgress(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var r struct {
		Total, WithBarcode, Missing, Pending, Conflict int64
	}
	err := database.DB.Raw(`SELECT
		(SELECT COUNT(*) FROM products p WHERE p.company_id = @c AND p.deleted_at IS NULL AND p.is_active AND p.base_unit_id IS NOT NULL)
		+ (SELECT COUNT(*) FROM unit_conversions uc JOIN products p ON p.id = uc.product_id WHERE p.company_id = @c AND p.deleted_at IS NULL AND p.is_active AND uc.deleted_at IS NULL) AS total,
		(SELECT COUNT(*) FROM products p WHERE p.company_id = @c AND p.deleted_at IS NULL AND p.is_active AND p.base_unit_id IS NOT NULL AND COALESCE(TRIM(p.barcode), '') <> '')
		+ (SELECT COUNT(*) FROM unit_conversions uc JOIN products p ON p.id = uc.product_id WHERE p.company_id = @c AND p.deleted_at IS NULL AND p.is_active AND uc.deleted_at IS NULL AND COALESCE(TRIM(uc.barcode), '') <> '') AS with_barcode,
		(SELECT COUNT(*) FROM barcode_claims WHERE company_id = @c AND status = 'MENUNGGU' AND deleted_at IS NULL) AS pending,
		(SELECT COUNT(*) FROM barcode_claims WHERE company_id = @c AND status = 'KONFLIK' AND deleted_at IS NULL) AS conflict`,
		map[string]interface{}{"c": companyID}).Scan(&r).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat kemajuan barcode", err.Error())
		return
	}
	utils.SendSuccess(c, "Kemajuan barcode", gin.H{"total": r.Total, "with_barcode": r.WithBarcode, "missing": r.Total - r.WithBarcode, "pending": r.Pending, "conflict": r.Conflict})
}
