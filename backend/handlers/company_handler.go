package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CompanyHandler struct{}

func NewCompanyHandler() *CompanyHandler {
	return &CompanyHandler{}
}

// Companies
func (h *CompanyHandler) GetCompanies(c *gin.Context) {
	// Hanya unit usaha aktif (data tiap unit terpisah). Daftar semua unit: GET /companies/all (Owner).
	companyID := c.MustGet("company_id").(uuid.UUID)
	var companies []models.Company
	database.DB.Preload("Branches.Warehouses").Where("id = ?", companyID).Find(&companies)
	utils.SendSuccess(c, "Daftar perusahaan", companies)
}

func (h *CompanyHandler) UpdateCompany(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	if id != c.MustGet("company_id").(uuid.UUID) && !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Anda hanya dapat mengubah unit usaha Anda sendiri", nil)
		return
	}

	var comp models.Company
	if err := database.DB.First(&comp, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Perusahaan tidak ditemukan", err.Error())
		return
	}
	oldType, oldCode := comp.BusinessType, comp.Code

	if err := c.ShouldBindJSON(&comp); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	comp.Name = strings.TrimSpace(comp.Name)
	if comp.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama perusahaan wajib diisi", nil)
		return
	}
	comp.ID = id
	if isOwnerCtx(c) && comp.BusinessType != "" {
		comp.BusinessType = normalizeBusinessType(comp.BusinessType)
	} else {
		comp.BusinessType = oldType // jenis unit hanya boleh diubah Owner
	}
	comp.Code = strings.ToUpper(strings.TrimSpace(comp.Code))
	if comp.Code == "" {
		comp.Code = oldCode
	}
	// Unit yang sudah bertransaksi: kode & jenis unit dikunci, data lain (nama, alamat, NPWP, logo) tetap bisa diubah.
	if comp.Code != oldCode || comp.BusinessType != oldType {
		if tx := transactionsOf("company_id", id); len(tx) > 0 {
			utils.SendError(c, http.StatusConflict, "Kode dan jenis unit tidak dapat diubah karena unit sudah memiliki transaksi ("+strings.Join(tx, ", ")+").", nil)
			return
		}
		var dup int64
		database.DB.Model(&models.Company{}).Where("UPPER(code) = ? AND id <> ?", comp.Code, id).Count(&dup)
		if dup > 0 {
			utils.SendError(c, http.StatusConflict, "Kode unit "+comp.Code+" sudah dipakai", nil)
			return
		}
	}
	comp.Branches = nil
	if !comp.IsActive && id == c.MustGet("company_id").(uuid.UUID) {
		utils.SendError(c, http.StatusBadRequest, "Unit yang sedang dibuka tidak dapat dinonaktifkan", nil)
		return
	}

	database.DB.Save(&comp)
	utils.SendSuccess(c, "Perusahaan berhasil diperbarui", comp)
}

func (h *CompanyHandler) UploadAsset(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak ditemukan", err.Error())
		return
	}

	uploadDir := filepath.Join(".", "uploads", "company")
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat direktori upload", err.Error())
		return
	}

	cleanExt, okExt := utils.UploadExt(fileHeader.Filename, utils.ImageExts)
	if !okExt {
		utils.SendError(c, http.StatusBadRequest, "Format gambar tidak didukung (gunakan "+utils.AllowedList(utils.ImageExts)+")", nil)
		return
	}
	storedFileName := "asset_" + uuid.NewString() + cleanExt
	destPath := filepath.Join(uploadDir, storedFileName)

	if err := c.SaveUploadedFile(fileHeader, destPath); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan file", err.Error())
		return
	}

	utils.CompressImageFile(destPath) // kecilkan foto agar hemat ruang & cepat dimuat

	webPath := fmt.Sprintf("/uploads/company/%s", storedFileName)
	utils.SendSuccess(c, "File berhasil diunggah", gin.H{
		"url":      webPath,
		"filename": storedFileName,
	})
}

// Branches
func (h *CompanyHandler) GetBranches(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var branches []models.Branch
	database.DB.Where("company_id = ?", companyID).Preload("Warehouses").Order("is_head_office DESC, name ASC").Find(&branches)
	for i := range branches {
		branches[i].HasTransactions = len(transactionsOf("branch_id", branches[i].ID)) > 0
	}
	utils.SendSuccess(c, "Daftar cabang", branches)
}

func (h *CompanyHandler) CreateBranch(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var branch models.Branch
	if err := c.ShouldBindJSON(&branch); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data cabang tidak valid", err.Error())
		return
	}

	// Owner boleh membuat cabang di unit mana pun (company_id di body); user biasa di unitnya sendiri.
	if branch.CompanyID != uuid.Nil && branch.CompanyID != companyID {
		if !requireOwner(c) {
			return
		}
		companyID = branch.CompanyID
	}
	var company models.Company
	if err := database.DB.Select("id", "business_type").First(&company, "id = ?", companyID).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Unit usaha tidak ditemukan", nil)
		return
	}
	branch.CompanyID = companyID
	branch.IsActive = true
	branch.Code = strings.ToUpper(strings.TrimSpace(branch.Code))
	if branch.Code == "" || strings.TrimSpace(branch.Name) == "" {
		utils.SendError(c, http.StatusBadRequest, "Kode dan nama cabang wajib diisi", nil)
		return
	}
	var dup int64
	database.DB.Model(&models.Branch{}).Where("company_id = ? AND UPPER(code) = ?", companyID, branch.Code).Count(&dup)
	if dup > 0 {
		utils.SendError(c, http.StatusConflict, "Kode cabang "+branch.Code+" sudah dipakai di unit ini", nil)
		return
	}

	// Cabang baru langsung punya gudang utama sendiri (stok per cabang).
	tx := database.DB.Begin()
	if err := tx.Create(&branch).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat cabang", err.Error())
		return
	}
	if err := tx.Create(defaultWarehouse(branch, company.BusinessType)).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat gudang cabang", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendCreated(c, "Cabang berhasil dibuat", branch)
}

func (h *CompanyHandler) UpdateBranch(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var branch models.Branch
	bq := database.DB.Where("id = ?", id)
	if !isOwnerCtx(c) {
		bq = bq.Where("company_id = ?", c.MustGet("company_id"))
	}
	if err := bq.First(&branch).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Cabang tidak ditemukan", err.Error())
		return
	}
	companyID, oldCode, oldHead := branch.CompanyID, branch.Code, branch.IsHeadOffice

	if err := c.ShouldBindJSON(&branch); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	branch.ID = id
	branch.CompanyID = companyID
	branch.IsHeadOffice = oldHead
	branch.Warehouses = nil
	branch.Code = strings.ToUpper(strings.TrimSpace(branch.Code))
	if branch.Code == "" {
		branch.Code = oldCode
	}
	// Cabang yang sudah bertransaksi: kode dikunci, data lain (nama, alamat, izin, apoteker, status) tetap bisa diubah.
	if branch.Code != oldCode {
		if tx := transactionsOf("branch_id", id); len(tx) > 0 {
			utils.SendError(c, http.StatusConflict, "Kode cabang tidak dapat diubah karena cabang sudah memiliki transaksi ("+strings.Join(tx, ", ")+").", nil)
			return
		}
		var dup int64
		database.DB.Model(&models.Branch{}).Where("company_id = ? AND UPPER(code) = ? AND id <> ?", companyID, branch.Code, id).Count(&dup)
		if dup > 0 {
			utils.SendError(c, http.StatusConflict, "Kode cabang "+branch.Code+" sudah dipakai di unit ini", nil)
			return
		}
	}
	if !branch.IsActive && id == c.MustGet("branch_id").(uuid.UUID) {
		utils.SendError(c, http.StatusBadRequest, "Cabang yang sedang dibuka tidak dapat dinonaktifkan", nil)
		return
	}

	database.DB.Save(&branch)
	utils.SendSuccess(c, "Cabang berhasil diperbarui", branch)
}

// Warehouses
func (h *CompanyHandler) GetWarehouses(c *gin.Context) {
	// Gudang milik cabang yang sedang dibuka saja (Owner + "Semua Cabang": semua cabang unit aktif).
	var warehouses []models.Warehouse
	database.DB.Preload("Branch").Where("branch_id IN ?", viewBranchIDs(c)).
		Order("code ASC").Find(&warehouses)

	utils.SendSuccess(c, "Daftar gudang", warehouses)
}

func (h *CompanyHandler) CreateWarehouse(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var wh models.Warehouse
	if err := c.ShouldBindJSON(&wh); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data gudang tidak valid", err.Error())
		return
	}

	if wh.BranchID == uuid.Nil {
		wh.BranchID = c.MustGet("branch_id").(uuid.UUID)
	}
	if !branchBelongsToCompany(wh.BranchID, companyID) || !inViewBranches(c, wh.BranchID) {
		utils.SendError(c, http.StatusBadRequest, "Gudang hanya dapat dibuat / dipindah ke cabang yang sedang dibuka", "branch not in view")
		return
	}
	wh.Name = strings.TrimSpace(wh.Name)
	if wh.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama gudang wajib diisi", nil)
		return
	}
	wh.ID = uuid.Nil

	if isAutoCode(wh.Code) {
		var count int64
		database.DB.Model(&models.Warehouse{}).Where("branch_id = ?", wh.BranchID).Count(&count)
		for i := count + 1; ; i++ {
			wh.Code = fmt.Sprintf("GUD-%02d", i)
			if !warehouseCodeTaken(companyID, wh.Code, uuid.Nil) {
				break
			}
		}
	}
	wh.Code = strings.TrimSpace(wh.Code)
	if warehouseCodeTaken(companyID, wh.Code, uuid.Nil) {
		utils.SendError(c, http.StatusConflict, fmt.Sprintf("Kode gudang \"%s\" sudah digunakan. Gunakan kode lain.", wh.Code), "duplicate code")
		return
	}

	if err := database.DB.Create(&wh).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat gudang", err.Error())
		return
	}

	utils.SendCreated(c, "Gudang berhasil dibuat", wh)
}

func (h *CompanyHandler) UpdateWarehouse(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id IN ?", id, viewBranchIDs(c)).First(&wh).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Gudang tidak ditemukan", err.Error())
		return
	}
	origCode, origCreated := wh.Code, wh.CreatedAt

	if err := c.ShouldBindJSON(&wh); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	wh.ID = id
	wh.CreatedAt = origCreated
	if !branchBelongsToCompany(wh.BranchID, companyID) || !inViewBranches(c, wh.BranchID) {
		utils.SendError(c, http.StatusBadRequest, "Gudang hanya dapat dibuat / dipindah ke cabang yang sedang dibuka", "branch not in view")
		return
	}
	wh.Code = strings.TrimSpace(wh.Code)
	if wh.Code == "" {
		wh.Code = origCode
	}
	if warehouseCodeTaken(companyID, wh.Code, id) {
		utils.SendError(c, http.StatusConflict, fmt.Sprintf("Kode gudang \"%s\" sudah digunakan. Gunakan kode lain.", wh.Code), "duplicate code")
		return
	}

	if err := database.DB.Omit(clause.Associations).Save(&wh).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui gudang", err.Error())
		return
	}
	utils.SendSuccess(c, "Gudang berhasil diperbarui", wh)
}

func (h *CompanyHandler) DeleteWarehouse(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id IN ?", id, viewBranchIDs(c)).First(&wh).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Gudang tidak ditemukan", err.Error())
		return
	}
	if rejectIfInUse(c, id, "Gudang", warehouseRefs) {
		return
	}
	var stockLeft float64
	database.DB.Model(&models.StockBalance{}).Where("warehouse_id = ?", id).Select("COALESCE(SUM(ABS(qty)), 0)").Scan(&stockLeft)
	if stockLeft > 0 {
		utils.SendError(c, http.StatusConflict, "Gudang tidak dapat dihapus karena masih ada saldo stok di dalamnya. Nonaktifkan saja bila tidak dipakai lagi.", "in use")
		return
	}

	tx := database.DB.Begin()
	tx.Where("warehouse_id = ?", id).Delete(&models.WarehouseAccess{})
	tx.Where("warehouse_id = ?", id).Delete(&models.StockBalance{})
	if err := tx.Delete(&wh).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus gudang", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Gudang berhasil dihapus", nil)
}

// companyBranchIDs: subquery id cabang milik perusahaan (gudang terhubung ke cabang, bukan ke perusahaan).
func companyBranchIDs(companyID uuid.UUID) *gorm.DB {
	return database.DB.Model(&models.Branch{}).Select("id").Where("company_id = ?", companyID)
}

func branchBelongsToCompany(branchID, companyID uuid.UUID) bool {
	var n int64
	database.DB.Model(&models.Branch{}).Where("id = ? AND company_id = ?", branchID, companyID).Count(&n)
	return n > 0
}

// warehouseCodeTaken: kode gudang unik di seluruh cabang milik perusahaan.
func warehouseCodeTaken(companyID uuid.UUID, code string, excludeID uuid.UUID) bool {
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	var n int64
	q := database.DB.Model(&models.Warehouse{}).
		Where("branch_id IN (?)", companyBranchIDs(companyID)).
		Where("LOWER(TRIM(code)) = LOWER(?)", code)
	if excludeID != uuid.Nil {
		q = q.Where("id <> ?", excludeID)
	}
	q.Count(&n)
	return n > 0
}
