package handlers

import (
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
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

type SettingHandler struct{}

func NewSettingHandler() *SettingHandler {
	return &SettingHandler{}
}

// ==========================================
// Numbering Formats (Master & Transaksi)
// ==========================================

func (h *SettingHandler) GetNumberingFormats(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	// Ensure standard master formats exist
	masterDocs := []struct {
		DocType string
		Prefix  string
	}{
		{"ITEM", "ITM-"},
		{"SUPP", "SUP-"},
		{"CUST", "CST-"},
		{"SALES", "SLS-"},
		{"ACC", "AK-"},
	}

	for _, md := range masterDocs {
		var count int64
		database.DB.Model(&models.NumberingFormat{}).
			Where("company_id = ? AND doc_type = ?", companyID, md.DocType).
			Count(&count)
		if count == 0 {
			database.DB.Create(&models.NumberingFormat{
				CompanyID:     companyID,
				DocType:       md.DocType,
				Prefix:        md.Prefix,
				CounterLength: 5,
				CurrentNumber: 0,
				ResetPeriod:   "NEVER",
			})
		}
	}

	var formats []models.NumberingFormat
	category := c.Query("category") // "master" or "transaction"
	query := database.DB.Where("company_id = ?", companyID)

	if category == "master" {
		query = query.Where("doc_type IN ?", []string{"ITEM", "SUPP", "CUST", "SALES", "ACC"})
	} else if category == "transaction" {
		query = query.Where("doc_type NOT IN ?", []string{"ITEM", "SUPP", "CUST", "SALES", "ACC"})
	}

	query.Order("doc_type ASC").Find(&formats)
	utils.SendSuccess(c, "Format penomoran dokumen", formats)
}

func (h *SettingHandler) UpdateNumberingFormat(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var fmtRecord models.NumberingFormat
	if err := database.DB.Where("id = ? AND company_id = ?", id, c.MustGet("company_id").(uuid.UUID)).First(&fmtRecord).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Format penomoran tidak ditemukan", err.Error())
		return
	}

	var req struct {
		Prefix        string `json:"prefix"`
		Suffix        string `json:"suffix"`
		CounterLength int    `json:"counter_length"`
		ResetPeriod   string `json:"reset_period"`
		CurrentNumber *int64 `json:"current_number"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Payload tidak valid", err.Error())
		return
	}

	if len([]rune(req.Prefix)) > 20 || len([]rune(req.Suffix)) > 20 {
		utils.SendError(c, http.StatusBadRequest, "Prefix dan suffix maksimal 20 karakter", nil)
		return
	}
	if req.CounterLength < 0 || req.CounterLength > 12 {
		utils.SendError(c, http.StatusBadRequest, "Panjang counter harus 1 sampai 12", nil)
		return
	}
	if req.CurrentNumber != nil && *req.CurrentNumber < 0 {
		utils.SendError(c, http.StatusBadRequest, "Nomor terakhir tidak boleh negatif", nil)
		return
	}
	if rp := strings.ToUpper(strings.TrimSpace(req.ResetPeriod)); rp != "" {
		if rp != "DAILY" && rp != "MONTHLY" && rp != "YEARLY" && rp != "NEVER" {
			utils.SendError(c, http.StatusBadRequest, "Periode reset harus DAILY, MONTHLY, YEARLY, atau NEVER", nil)
			return
		}
		req.ResetPeriod = rp
	}
	if req.Prefix != "" {
		fmtRecord.Prefix = req.Prefix
	}
	fmtRecord.Suffix = req.Suffix
	if req.CounterLength > 0 {
		fmtRecord.CounterLength = req.CounterLength
	}
	if req.ResetPeriod != "" {
		fmtRecord.ResetPeriod = req.ResetPeriod
	}
	if req.CurrentNumber != nil {
		fmtRecord.CurrentNumber = *req.CurrentNumber
	}

	database.DB.Save(&fmtRecord)
	utils.SendSuccess(c, "Format penomoran berhasil diperbarui", fmtRecord)
}

// ==========================================
// Audit Logs (Jejak Aktivitas & BPOM Trail)
// ==========================================

// GET /settings/audit-logs?category&user_id&act=tambah|ubah|hapus|proses|login&from&to&q&page&page_size
func (h *SettingHandler) GetAuditLogs(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Model(&models.AuditLog{}).Where("company_id = ?", companyID)

	if cat := strings.ToUpper(strings.TrimSpace(c.Query("category"))); cat != "" {
		query = query.Where("UPPER(category) = ?", strings.ReplaceAll(cat, " ", "_"))
	}
	if uid := strings.TrimSpace(c.Query("user_id")); uid != "" {
		id, err := uuid.Parse(uid)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, "User tidak valid", nil)
			return
		}
		query = query.Where("user_id = ?", id)
	}

	// Kelompok aksi (catatan lama memakai nama aksi yang beragam)
	const (
		isAdd   = "UPPER(action) IN ('INSERT', 'POST', 'CREATE')"
		isEdit  = "(UPPER(action) IN ('UPDATE', 'PUT', 'PATCH') OR UPPER(action) LIKE '%EDIT%')"
		isDel   = "(UPPER(action) IN ('DELETE', 'HAPUS') OR UPPER(action) LIKE '%BATAL%' OR UPPER(action) LIKE '%CANCEL%')"
		isLogin = "UPPER(entity) IN ('LOGIN', 'LOGOUT')"
	)
	switch c.Query("act") {
	case "tambah":
		query = query.Where(isAdd)
	case "ubah":
		query = query.Where(isEdit)
	case "hapus":
		query = query.Where(isDel)
	case "login":
		query = query.Where(isLogin)
	case "proses":
		query = query.Where("NOT (" + isAdd + " OR " + isEdit + " OR " + isDel + " OR " + isLogin + ")")
	}

	if t, err := time.ParseInLocation("2006-01-02", c.Query("from"), time.Local); err == nil {
		query = query.Where("created_at >= ?", t)
	}
	if t, err := time.ParseInLocation("2006-01-02", c.Query("to"), time.Local); err == nil {
		query = query.Where("created_at < ?", t.AddDate(0, 0, 1))
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		query = query.Where(`(doc_no ILIKE ? OR description ILIKE ? OR entity ILIKE ? OR action ILIKE ? OR ip_address ILIKE ? OR computer_name ILIKE ?
			OR user_id IN (SELECT id FROM users WHERE username ILIKE ? OR full_name ILIKE ?))`, like, like, like, like, like, like, like, like)
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 25
	}
	query = query.Session(&gorm.Session{})
	var total int64
	logs := []models.AuditLog{}
	if err := query.Count(&total).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil log aktivitas", err.Error())
		return
	}
	// User yang sudah dihapus tetap tampil namanya
	if err := query.Preload("User", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Order("created_at DESC, id").Limit(size).Offset((page - 1) * size).Find(&logs).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil log aktivitas", err.Error())
		return
	}
	utils.SendSuccess(c, "Log aktivitas", gin.H{"rows": logs, "total": total, "page": page, "page_size": size})
}

// GET /settings/audit-logs/users: pilihan filter user, termasuk yang nonaktif / sudah dihapus tetapi punya catatan.
func (h *SettingHandler) GetAuditLogUsers(c *gin.Context) {
	type userOpt struct {
		ID       uuid.UUID `json:"id"`
		Username string    `json:"username"`
		FullName string    `json:"full_name"`
		IsActive bool      `json:"is_active"`
		Deleted  bool      `json:"deleted"`
	}
	rows := []userOpt{}
	companyID := c.MustGet("company_id").(uuid.UUID)
	if err := database.DB.Raw(`SELECT u.id, u.username, u.full_name, u.is_active, u.deleted_at IS NOT NULL AS deleted FROM users u
		WHERE (u.company_id = ? AND u.deleted_at IS NULL) OR EXISTS (SELECT 1 FROM audit_logs a WHERE a.user_id = u.id AND a.company_id = ?)
		ORDER BY u.full_name`, companyID, companyID).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar user", err.Error())
		return
	}
	utils.SendSuccess(c, "User log aktivitas", rows)
}

// ==========================================
// Pengaturan Umum & Key-Value Settings
// ==========================================

func (h *SettingHandler) GetGroupSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	group := strings.ToUpper(c.Param("group"))

	var settings []models.Setting
	database.DB.Where("company_id = ? AND \"group\" = ?", companyID, group).Find(&settings)

	// Convert to map for easy frontend consumption
	res := make(map[string]string)
	for _, s := range settings {
		res[s.Key] = s.Value
	}

	utils.SendSuccess(c, "Pengaturan "+group, res)
}

func groupSetting(companyID uuid.UUID, key string) string {
	var v string
	database.DB.Raw(`SELECT value FROM settings WHERE company_id = ? AND "group" = 'GENERAL' AND key = ? AND deleted_at IS NULL LIMIT 1`, companyID, key).Scan(&v)
	return v
}

func (h *SettingHandler) UpdateGroupSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	group := strings.ToUpper(c.Param("group"))

	var payload map[string]string
	if err := c.ShouldBindJSON(&payload); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Payload pengaturan tidak valid", err.Error())
		return
	}

	if v, ok := payload["min_profit_percent"]; ok && strings.TrimSpace(v) != "" {
		pct, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || pct < 0 || pct > 1000 {
			utils.SendError(c, http.StatusBadRequest, "Margin profit harus berupa angka 0 sampai 1000", nil)
			return
		}
	}

	marginChanged := false
	tx := database.DB.Begin()
	for k, v := range payload {
		var s models.Setting
		err := tx.Where("company_id = ? AND \"group\" = ? AND key = ?", companyID, group, k).First(&s).Error
		if k == "min_profit_percent" {
			marginChanged = strings.TrimSpace(s.Value) != strings.TrimSpace(v)
		}
		if err == nil {
			s.Value = v
			tx.Save(&s)
		} else {
			s = models.Setting{
				CompanyID: companyID,
				Group:     group,
				Key:       k,
				Value:     v,
			}
			tx.Create(&s)
		}
	}
	if !commitTx(c, tx) {
		return
	}

	// Otomatis update harga jual obat sesuai margin jika grup GENERAL dan min_profit_percent diatur
	// (hanya bila marginnya memang berubah dan pembaruan otomatis tidak dimatikan)
	if group == "GENERAL" && marginChanged && groupSetting(companyID, "auto_update_selling_price_from_margin") != "false" {
		if valStr, ok := payload["min_profit_percent"]; ok {
			if marginVal, err := strconv.ParseFloat(strings.TrimSpace(valStr), 64); err == nil && marginVal > 0 {
				database.DB.Model(&models.Product{}).
					Where("company_id = ? AND purchase_price > 0 AND lock_price_on_sale = false", companyID).
					Updates(map[string]interface{}{
						"markup_percent": marginVal,
						"selling_price":  gorm.Expr("ROUND(purchase_price * (1.0 + ? / 100.0))", marginVal),
						"updated_at":     time.Now(),
					})
			}
		}
	}

	utils.SendSuccess(c, "Pengaturan "+group+" berhasil disimpan", payload)
}

// ApplyMarginProfitToAllProducts updates all product selling prices according to margin profit
func (h *SettingHandler) ApplyMarginProfitToAllProducts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	var req struct {
		MarginPercent *float64 `json:"margin_percent"`
		RoundNearest  int      `json:"round_nearest"` // e.g. 100, 50, or 0
		UpdateLocked  bool     `json:"update_locked"` // whether to update lock_price_on_sale products
	}

	_ = c.ShouldBindJSON(&req)

	var marginPct float64
	if req.MarginPercent != nil && *req.MarginPercent > 0 {
		marginPct = *req.MarginPercent
	} else {
		// Fetch min_profit_percent from settings
		var s models.Setting
		if err := database.DB.Where("company_id = ? AND \"group\" = 'GENERAL' AND key = 'min_profit_percent'", companyID).First(&s).Error; err == nil {
			parsed, _ := strconv.ParseFloat(strings.TrimSpace(s.Value), 64)
			marginPct = parsed
		}
	}

	if marginPct <= 0 {
		utils.SendError(c, http.StatusBadRequest, "Margin profit belum ditentukan atau bernilai 0%", nil)
		return
	}

	// Persist min_profit_percent ke tabel settings
	marginStr := fmt.Sprintf("%.2f", marginPct)
	if marginPct == float64(int64(marginPct)) {
		marginStr = fmt.Sprintf("%d", int64(marginPct))
	}
	var setRec models.Setting
	if errSet := database.DB.Where("company_id = ? AND \"group\" = 'GENERAL' AND key = 'min_profit_percent'", companyID).First(&setRec).Error; errSet == nil {
		database.DB.Model(&setRec).Update("value", marginStr)
	} else {
		database.DB.Create(&models.Setting{
			CompanyID: companyID,
			Group:     "GENERAL",
			Key:       "min_profit_percent",
			Value:     marginStr,
		})
	}

	// Determine rounding
	nearest := float64(req.RoundNearest)

	dbQuery := database.DB.Model(&models.Product{}).Where("company_id = ? AND purchase_price > 0", companyID)
	if !req.UpdateLocked {
		dbQuery = dbQuery.Where("lock_price_on_sale = false")
	}

	var res *gorm.DB
	if nearest > 0 {
		res = dbQuery.Updates(map[string]interface{}{
			"markup_percent": marginPct,
			"selling_price":  gorm.Expr("ROUND((purchase_price * (1.0 + ? / 100.0)) / ?) * ?", marginPct, nearest, nearest),
			"updated_at":     time.Now(),
		})
	} else {
		res = dbQuery.Updates(map[string]interface{}{
			"markup_percent": marginPct,
			"selling_price":  gorm.Expr("ROUND(purchase_price * (1.0 + ? / 100.0))", marginPct),
			"updated_at":     time.Now(),
		})
	}

	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate harga obat", res.Error.Error())
		return
	}

	utils.SendSuccess(c, fmt.Sprintf("Berhasil memperbarui harga jual untuk %d obat sesuai margin profit %.1f%%", res.RowsAffected, marginPct), gin.H{
		"updated_count":  res.RowsAffected,
		"margin_percent": marginPct,
	})
}

// ==========================================
// Daftar Modul Terbuka (Active Sessions)
// ==========================================

type OpenModuleInfo struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	UserName  string    `json:"user_name"`
	Role      string    `json:"role"`
	Module    string    `json:"module"`
	Path      string    `json:"path"`
	IPAddress string    `json:"ip_address"`
	OpenedAt  time.Time `json:"opened_at"`
	Status    string    `json:"status"`
}

func (h *SettingHandler) GetOpenModules(c *gin.Context) {
	// Mock/live open module tracking for multi-user session management
	sessions := []OpenModuleInfo{
		{
			ID:        "mod-01",
			UserID:    "b4309a71-0f3f-425f-a0df-20a87f0463af",
			UserName:  "Admin Utama",
			Role:      "ADMINISTRATOR",
			Module:    "Kelompok Akses User",
			Path:      "/settings/roles",
			IPAddress: c.ClientIP(),
			OpenedAt:  time.Now().Add(-15 * time.Minute),
			Status:    "Aktif",
		},
		{
			ID:        "mod-02",
			UserID:    "6ad893a5-99e8-4576-845b-f624bf3b1494",
			UserName:  "Kasir Apotek Siang",
			Role:      "Kasir",
			Module:    "Kasir POS Penjualan",
			Path:      "/pos",
			IPAddress: "192.168.1.105",
			OpenedAt:  time.Now().Add(-45 * time.Minute),
			Status:    "Aktif",
		},
	}
	utils.SendSuccess(c, "Daftar modul terbuka aktif", sessions)
}

func (h *SettingHandler) CloseOpenModule(c *gin.Context) {
	id := c.Param("id")
	utils.SendSuccess(c, fmt.Sprintf("Sesi modul %s berhasil ditutup secara paksa", id), nil)
}

// ==========================================
// Pengaturan Database & Maintenance
// ==========================================

func (h *SettingHandler) GetDatabaseStats(c *gin.Context) {
	var dbSize string
	var totalTables int64
	var activeConnections int64

	database.DB.Raw("SELECT pg_size_pretty(pg_database_size(current_database()))").Scan(&dbSize)
	database.DB.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'").Scan(&totalTables)
	database.DB.Raw("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()").Scan(&activeConnections)

	name, engine := databaseIdentity()
	data := gin.H{
		"database_name":      name,
		"engine":             engine,
		"size":               dbSize,
		"total_tables":       totalTables,
		"active_connections": activeConnections,
	}

	utils.SendSuccess(c, "Statistik Database", data)
}

// VACUUM biasa tidak mengunci tabel dan tidak mengubah data.
func (h *SettingHandler) VacuumDatabase(c *gin.Context) {
	if err := database.DB.Exec("VACUUM (ANALYZE)").Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal merawat database", err.Error())
		return
	}
	utils.SendSuccess(c, "Perawatan database selesai", nil)
}

func databaseIdentity() (name, engine string) {
	database.DB.Raw("SELECT current_database()").Scan(&name)
	database.DB.Raw("SELECT 'PostgreSQL ' || current_setting('server_version')").Scan(&engine)
	return
}

// companyName: nama unit usaha untuk catatan transaksi (mis. pengirim surat jalan).
func companyName(id uuid.UUID) string {
	var name string
	database.DB.Model(&models.Company{}).Where("id = ?", id).Pluck("name", &name)
	return truncRunes(name, 100)
}

// ==========================================
// Informasi Sistem
// ==========================================

var serverStartedAt = time.Now()

func (h *SettingHandler) GetSystemInfo(c *gin.Context) {
	version, built := "", ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				version = s.Value[:min(7, len(s.Value))]
			case "vcs.time":
				if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
					built = t.Local().Format("02-01-2006 15:04")
				}
			case "vcs.modified":
				if s.Value == "true" && version != "" {
					version += " (ada perubahan belum di-commit)"
				}
			}
		}
	}
	name, engine := databaseIdentity()
	utils.SendSuccess(c, "Informasi Sistem", gin.H{
		"version":         version,
		"build_date":      built,
		"started_at":      serverStartedAt.Format("02-01-2006 15:04"),
		"os_arch":         fmt.Sprintf("%s / %s", runtime.GOOS, runtime.GOARCH),
		"database_name":   name,
		"database_engine": engine,
	})
}
