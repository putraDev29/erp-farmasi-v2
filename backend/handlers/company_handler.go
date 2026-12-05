package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	var companies []models.Company
	database.DB.Preload("Branches.Warehouses").Find(&companies)
	utils.SendSuccess(c, "Daftar perusahaan", companies)
}

func (h *CompanyHandler) UpdateCompany(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var comp models.Company
	if err := database.DB.First(&comp, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Perusahaan tidak ditemukan", err.Error())
		return
	}

	if err := c.ShouldBindJSON(&comp); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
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

	origName := filepath.Base(fileHeader.Filename)
	cleanExt := strings.ToLower(filepath.Ext(origName))
	storedFileName := fmt.Sprintf("asset_%d%s", time.Now().UnixNano(), cleanExt)
	destPath := filepath.Join(uploadDir, storedFileName)

	if err := c.SaveUploadedFile(fileHeader, destPath); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan file", err.Error())
		return
	}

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
	database.DB.Where("company_id = ?", companyID).Preload("Warehouses").Find(&branches)
	utils.SendSuccess(c, "Daftar cabang", branches)
}

func (h *CompanyHandler) CreateBranch(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var branch models.Branch
	if err := c.ShouldBindJSON(&branch); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data cabang tidak valid", err.Error())
		return
	}

	branch.CompanyID = companyID
	if err := database.DB.Create(&branch).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat cabang", err.Error())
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
	if err := database.DB.First(&branch, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Cabang tidak ditemukan", err.Error())
		return
	}

	if err := c.ShouldBindJSON(&branch); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	database.DB.Save(&branch)
	utils.SendSuccess(c, "Cabang berhasil diperbarui", branch)
}

// Warehouses
func (h *CompanyHandler) GetWarehouses(c *gin.Context) {
	branchID := c.MustGet("branch_id").(uuid.UUID)
	all := c.Query("all")

	var warehouses []models.Warehouse
	query := database.DB.Preload("Branch")
	if all != "true" {
		query = query.Where("branch_id = ?", branchID)
	}
	query.Find(&warehouses)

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
	if !branchBelongsToCompany(wh.BranchID, companyID) {
		utils.SendError(c, http.StatusBadRequest, "Cabang tidak valid", "branch not in company")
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
	if err := database.DB.Where("id = ? AND branch_id IN (?)", id, companyBranchIDs(companyID)).First(&wh).Error; err != nil {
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
	if !branchBelongsToCompany(wh.BranchID, companyID) {
		utils.SendError(c, http.StatusBadRequest, "Cabang tidak valid", "branch not in company")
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
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id IN (?)", id, companyBranchIDs(companyID)).First(&wh).Error; err != nil {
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
	tx.Commit()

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
