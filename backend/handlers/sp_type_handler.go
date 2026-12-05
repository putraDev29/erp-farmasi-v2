package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Format cetak SP yang tersedia di aplikasi (DokumenSPModal).
var spFormTemplates = map[string]bool{
	"REGULER": true, "OOT": true, "PREKURSOR": true, "NARKOTIKA": true, "PSIKOTROPIKA": true,
}

// Data awal: sama dengan pilihan yang sebelumnya tertulis langsung di form.
var defaultSPTypes = []models.SPType{
	{Code: "REGULER", Name: "SP REGULER", DrugClassification: "", FormTemplate: "REGULER", ForPurchase: true, ForSales: true, SortOrder: 1, IsActive: true,
		Description: "Obat bebas, bebas terbatas, keras & alkes"},
	{Code: "OOT", Name: "SP OOT", DrugClassification: "OOT", FormTemplate: "OOT", ForPurchase: true, ForSales: true, SortOrder: 2, IsActive: true,
		Description: "Obat-obat tertentu yang sering disalahgunakan"},
	{Code: "PREKURSOR", Name: "SP PREKURSOR", DrugClassification: "PREKURSOR", FormTemplate: "PREKURSOR", ForPurchase: true, ForSales: true, SortOrder: 3, IsActive: true,
		Description: "Obat mengandung prekursor farmasi"},
	{Code: "PSIKOTROPIKA", Name: "SP PSIKOTROPIKA", DrugClassification: "PSIKOTROPIKA", FormTemplate: "PSIKOTROPIKA", ForPurchase: true, ForSales: true, SortOrder: 4, IsActive: false,
		Description: "Aktifkan bila izin PBF mencakup psikotropika"},
	{Code: "NARKOTIKA", Name: "SP NARKOTIKA", DrugClassification: "NARKOTIKA", FormTemplate: "NARKOTIKA", ForPurchase: true, ForSales: true, SortOrder: 5, IsActive: false,
		Description: "Aktifkan bila izin PBF mencakup narkotika"},
}

// Tabel yang menyimpan kode jenis SP.
var spTypeUsages = []struct{ table, column, label string }{
	{"purchase_orders", "sp_type", "pesanan pembelian"},
	{"sales_orders", "customer_sp_type", "pesanan penjualan"},
	{"sales", "customer_sp_type", "faktur penjualan"},
}

func ensureDefaultSPTypes(companyID uuid.UUID) {
	var count int64
	database.DB.Unscoped().Model(&models.SPType{}).Where("company_id = ?", companyID).Count(&count)
	if count > 0 {
		return
	}
	for _, d := range defaultSPTypes {
		rec := d
		rec.CompanyID = companyID
		database.DB.Create(&rec)
	}
}

func spTypeUsage(companyID uuid.UUID, code string) []string {
	var out []string
	for _, u := range spTypeUsages {
		var n int64
		database.DB.Table(u.table).
			Where("company_id = ? AND UPPER("+u.column+") = ? AND deleted_at IS NULL", companyID, strings.ToUpper(code)).
			Count(&n)
		if n > 0 {
			out = append(out, fmt.Sprintf("%d %s", n, u.label))
		}
	}
	return out
}

func normalizeSPType(rec *models.SPType) string {
	rec.Code = strings.ToUpper(strings.TrimSpace(rec.Code))
	rec.Name = strings.TrimSpace(rec.Name)
	rec.DrugClassification = strings.ToUpper(strings.TrimSpace(rec.DrugClassification))
	rec.FormTemplate = strings.ToUpper(strings.TrimSpace(rec.FormTemplate))
	if rec.FormTemplate == "" {
		rec.FormTemplate = "REGULER"
	}
	if rec.Code == "" {
		return "Kode jenis SP wajib diisi"
	}
	if rec.Name == "" {
		rec.Name = "SP " + rec.Code
	}
	if !spFormTemplates[rec.FormTemplate] {
		return "Format cetak SP tidak dikenal: " + rec.FormTemplate
	}
	if !rec.ForPurchase && !rec.ForSales {
		return "Jenis SP harus dipakai di pembelian, penjualan, atau keduanya"
	}
	return ""
}

// GetSPTypes: ?active=true untuk yang aktif saja, ?usage=purchase|sales untuk filter pemakaian.
func (h *MasterHandler) GetSPTypes(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	ensureDefaultSPTypes(companyID)

	query := database.DB.Where("company_id = ?", companyID)
	if search := strings.ToLower(strings.TrimSpace(c.Query("search"))); search != "" {
		p := "%" + search + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", p, p, p)
	}
	if c.Query("active") == "true" {
		query = query.Where("is_active = ?", true)
	}
	switch c.Query("usage") {
	case "purchase":
		query = query.Where("for_purchase = ?", true)
	case "sales":
		query = query.Where("for_sales = ?", true)
	}

	var list []models.SPType
	query.Order("sort_order ASC, code ASC").Find(&list)
	utils.SendSuccess(c, "Daftar jenis SP", list)
}

func (h *MasterHandler) CreateSPType(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rec models.SPType
	if err := c.ShouldBindJSON(&rec); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data jenis SP tidak valid", err.Error())
		return
	}
	rec.ID = uuid.Nil
	rec.CompanyID = companyID
	if msg := normalizeSPType(&rec); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, "invalid")
		return
	}
	if rejectDuplicateCode(c, &models.SPType{}, companyID, rec.Code, uuid.Nil, "jenis SP") {
		return
	}
	if err := database.DB.Create(&rec).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jenis SP", err.Error())
		return
	}
	utils.SendCreated(c, "Jenis SP berhasil dibuat", rec)
}

func (h *MasterHandler) UpdateSPType(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rec models.SPType
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&rec).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Jenis SP tidak ditemukan", err.Error())
		return
	}
	orig := rec
	if err := c.ShouldBindJSON(&rec); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data jenis SP tidak valid", err.Error())
		return
	}
	rec.ID, rec.CompanyID, rec.CreatedAt = orig.ID, orig.CompanyID, orig.CreatedAt
	if msg := normalizeSPType(&rec); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, "invalid")
		return
	}
	if rec.Code != strings.ToUpper(orig.Code) {
		if used := spTypeUsage(companyID, orig.Code); len(used) > 0 {
			utils.SendError(c, http.StatusConflict,
				fmt.Sprintf("Kode \"%s\" sudah dipakai di %s, jadi kodenya tidak bisa diubah. Ubah nama/keterangan saja, atau nonaktifkan.", orig.Code, strings.Join(used, ", ")),
				"in use")
			return
		}
		if rejectDuplicateCode(c, &models.SPType{}, companyID, rec.Code, rec.ID, "jenis SP") {
			return
		}
	}
	if err := database.DB.Save(&rec).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengubah jenis SP", err.Error())
		return
	}
	utils.SendSuccess(c, "Jenis SP berhasil diubah", rec)
}

func (h *MasterHandler) DeleteSPType(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rec models.SPType
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&rec).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Jenis SP tidak ditemukan", err.Error())
		return
	}
	if used := spTypeUsage(companyID, rec.Code); len(used) > 0 {
		utils.SendError(c, http.StatusConflict,
			fmt.Sprintf("Jenis SP \"%s\" masih dipakai di %s. Nonaktifkan saja bila tidak ingin dipakai lagi.", rec.Code, strings.Join(used, ", ")),
			"in use")
		return
	}
	if err := database.DB.Delete(&rec).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus jenis SP", err.Error())
		return
	}
	utils.SendSuccess(c, "Jenis SP berhasil dihapus", nil)
}
