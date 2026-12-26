package handlers

import (
	"database/sql"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UserHandler struct{}

func NewUserHandler() *UserHandler {
	return &UserHandler{}
}

func (h *UserHandler) GetUsers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := strings.TrimSpace(c.Query("q"))
	roleID := strings.TrimSpace(c.Query("role_id"))
	status := strings.TrimSpace(c.Query("status"))

	query := database.DB.Where("company_id = ?", companyID).
		Preload("Roles").Preload("Branch").
		Order("created_at DESC")

	if q != "" {
		search := "%" + strings.ToLower(q) + "%"
		query = query.Where("LOWER(username) LIKE ? OR LOWER(full_name) LIKE ? OR LOWER(email) LIKE ? OR phone LIKE ?",
			search, search, search, search)
	}

	if status == "active" {
		query = query.Where("is_active = ?", true)
	} else if status == "inactive" {
		query = query.Where("is_active = ?", false)
	}

	var users []models.User
	query.Find(&users)

	// Filter by role if requested
	if roleID != "" {
		if rUUID, err := uuid.Parse(roleID); err == nil {
			var filtered []models.User
			for _, u := range users {
				for _, r := range u.Roles {
					if r.ID == rUUID {
						filtered = append(filtered, u)
						break
					}
				}
			}
			users = filtered
		}
	}

	utils.SendSuccess(c, "Daftar pengguna", users)
}

type CreateUserRequest struct {
	Username            string    `json:"username" binding:"required"`
	Email               string    `json:"email" binding:"required"`
	Password            string    `json:"password" binding:"required"`
	FullName            string    `json:"full_name" binding:"required"`
	Phone               string    `json:"phone"`
	BranchID            uuid.UUID `json:"branch_id" binding:"required"`
	RoleIDs             []string  `json:"role_ids"`
	LoginPeriodActive   bool      `json:"login_period_active"`
	LoginPeriodFrom     string    `json:"login_period_from"`
	LoginPeriodTo       string    `json:"login_period_to"`
	LoginWithShift      bool      `json:"login_with_shift"`
	WaDeviceID          string    `json:"wa_device_id"`
	WarehouseAccessType string    `json:"warehouse_access_type"`
	IsOwner             bool      `json:"is_owner"`
}

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{3,50}$`)

// validateNewUserIdentity: username tanpa spasi (3–50 huruf/angka/. _ -), email berformat benar, nama tidak kosong.
func validateNewUserIdentity(username, email, fullName string) string {
	if !usernameRe.MatchString(username) {
		return "Username 3–50 karakter, hanya huruf, angka, titik, garis bawah, atau strip (tanpa spasi)"
	}
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "Format email tidak valid"
	}
	if strings.TrimSpace(fullName) == "" {
		return "Nama lengkap wajib diisi"
	}
	return ""
}

// validRoleIDs: semua peran yang dikirim harus ada. Peran yang tidak dikenal sebelumnya diabaikan diam-diam,
// sehingga pengguna baru tanpa peran atau (saat ubah) kehilangan semua peran lamanya.
func validRoleIDs(ids []string) string {
	for _, s := range ids {
		id, err := uuid.Parse(s)
		var n int64
		if err != nil {
			return "ID peran tidak valid"
		}
		database.DB.Model(&models.Role{}).Where("id = ?", id).Count(&n)
		if n == 0 {
			return "Peran tidak ditemukan"
		}
	}
	return ""
}

// branchInCompany: cabang harus milik unit usaha user (data PBF & Apotek terpisah).
func branchInCompany(branchID, companyID uuid.UUID) bool {
	var n int64
	database.DB.Model(&models.Branch{}).Where("id = ? AND company_id = ?", branchID, companyID).Count(&n)
	return n > 0
}

func (h *UserHandler) CreateUser(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pengguna tidak lengkap", err.Error())
		return
	}
	req.Username, req.Email, req.FullName = strings.TrimSpace(req.Username), strings.TrimSpace(req.Email), strings.TrimSpace(req.FullName)
	if msg := validateNewUserIdentity(req.Username, req.Email, req.FullName); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if msg := validRoleIDs(req.RoleIDs); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	if !branchInCompany(req.BranchID, companyID) {
		utils.SendError(c, http.StatusBadRequest, "Cabang tidak ditemukan di unit usaha ini", nil)
		return
	}
	if rolesArePrivileged(req.RoleIDs) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya SuperAdmin yang dapat memberi peran SuperAdmin / ADMINISTRATOR", nil)
		return
	}
	if req.IsOwner && !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Owner yang dapat membuat user Owner", nil)
		return
	}

	if err := utils.ValidatePassword(req.Password, req.Username); err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	hashedPwd, err := utils.HashPassword(req.Password)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses kata sandi", err.Error())
		return
	}

	user := models.User{
		CompanyID:           companyID,
		BranchID:            req.BranchID,
		Username:            req.Username,
		Email:               req.Email,
		PasswordHash:        hashedPwd,
		MustChangePassword:  true, // password dari Admin: pengguna wajib ganti saat login pertama
		FullName:            req.FullName,
		Phone:               req.Phone,
		IsActive:            true,
		LoginPeriodActive:   req.LoginPeriodActive,
		LoginPeriodFrom:     req.LoginPeriodFrom,
		LoginPeriodTo:       req.LoginPeriodTo,
		LoginWithShift:      req.LoginWithShift,
		WaDeviceID:          req.WaDeviceID,
		WarehouseAccessType: req.WarehouseAccessType,
		IsOwner:             req.IsOwner,
	}

	tx := database.DB.Begin()
	if err := tx.Create(&user).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Username atau email sudah digunakan", err.Error())
		return
	}

	for _, rIDStr := range req.RoleIDs {
		if rID, err := uuid.Parse(rIDStr); err == nil {
			var role models.Role
			if err := tx.First(&role, rID).Error; err == nil {
				tx.Model(&user).Association("Roles").Append(&role)
			}
		}
	}

	if !commitTx(c, tx) {
		return
	}

	// Reload with relations
	database.DB.Preload("Roles").Preload("Branch").First(&user, user.ID)
	utils.SendCreated(c, "Pengguna berhasil dibuat", user)
}

func (h *UserHandler) UpdateUser(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var user models.User
	if err := database.DB.First(&user, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", err.Error())
		return
	}
	if user.CompanyID != c.MustGet("company_id").(uuid.UUID) && !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Pengguna ini milik unit usaha lain", nil)
		return
	}

	var updateData struct {
		IsOwner             *bool    `json:"is_owner"`
		FullName            string   `json:"full_name"`
		Phone               string   `json:"phone"`
		IsActive            *bool    `json:"is_active"`
		Password            string   `json:"password"`
		BranchID            *string  `json:"branch_id"`
		RoleIDs             []string `json:"role_ids"`
		LoginPeriodActive   *bool    `json:"login_period_active"`
		LoginPeriodFrom     string   `json:"login_period_from"`
		LoginPeriodTo       string   `json:"login_period_to"`
		LoginWithShift      *bool    `json:"login_with_shift"`
		WaDeviceID          string   `json:"wa_device_id"`
		WarehouseAccessType string   `json:"warehouse_access_type"`
	}

	if err := c.ShouldBindJSON(&updateData); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pembaruan tidak valid", err.Error())
		return
	}

	if msg := validRoleIDs(updateData.RoleIDs); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if updateData.FullName != "" {
		user.FullName = updateData.FullName
	}
	if updateData.Phone != "" {
		user.Phone = updateData.Phone
	}
	if updateData.IsActive != nil && *updateData.IsActive != user.IsActive {
		utils.SendError(c, http.StatusBadRequest, "Pakai tombol Nonaktifkan / Aktifkan di Daftar User (khusus SuperAdmin)", nil)
		return
	}
	if updateData.Password != "" {
		if err := utils.ValidatePassword(updateData.Password, user.Username); err != nil {
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		hashed, _ := utils.HashPassword(updateData.Password)
		user.PasswordHash = hashed
		// Reset oleh Admin: buka kunci & wajib ganti saat login berikutnya (kecuali mengganti password sendiri)
		user.FailedLogins, user.LockedUntil = 0, nil
		if uid, ok := c.Get("user_id"); !ok || uid.(uuid.UUID) != user.ID {
			user.MustChangePassword = true
		}
	}
	if updateData.BranchID != nil {
		if bID, err := uuid.Parse(*updateData.BranchID); err == nil {
			if !branchInCompany(bID, user.CompanyID) {
				utils.SendError(c, http.StatusBadRequest, "Cabang tidak ditemukan di unit usaha pengguna ini", nil)
				return
			}
			user.BranchID = bID
		}
	}
	if updateData.IsOwner != nil && *updateData.IsOwner != user.IsOwner {
		if !isOwnerCtx(c) {
			utils.SendError(c, http.StatusForbidden, "Hanya Owner yang dapat mengubah status Owner", nil)
			return
		}
		if !*updateData.IsOwner && user.ID == c.MustGet("user_id").(uuid.UUID) {
			utils.SendError(c, http.StatusBadRequest, "Anda tidak dapat mencabut status Owner diri sendiri", nil)
			return
		}
		user.IsOwner = *updateData.IsOwner
	}
	if updateData.LoginPeriodActive != nil {
		user.LoginPeriodActive = *updateData.LoginPeriodActive
	}
	if updateData.LoginPeriodFrom != "" {
		user.LoginPeriodFrom = updateData.LoginPeriodFrom
	}
	if updateData.LoginPeriodTo != "" {
		user.LoginPeriodTo = updateData.LoginPeriodTo
	}
	if updateData.LoginWithShift != nil {
		user.LoginWithShift = *updateData.LoginWithShift
	}
	if updateData.WaDeviceID != "" {
		user.WaDeviceID = updateData.WaDeviceID
	}
	if updateData.WarehouseAccessType != "" {
		user.WarehouseAccessType = updateData.WarehouseAccessType
	}

	if (userIsPrivileged(user.ID) || rolesArePrivileged(updateData.RoleIDs)) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya SuperAdmin yang dapat mengubah akun atau peran SuperAdmin / ADMINISTRATOR", nil)
		return
	}
	if updateData.RoleIDs != nil && user.ID == c.MustGet("user_id").(uuid.UUID) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Anda tidak dapat mengubah peran akun sendiri", nil)
		return
	}

	tx := database.DB.Begin()
	if err := tx.Save(&user).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui pengguna", err.Error())
		return
	}

	if updateData.RoleIDs != nil {
		tx.Model(&user).Association("Roles").Clear()
		for _, rIDStr := range updateData.RoleIDs {
			if rID, err := uuid.Parse(rIDStr); err == nil {
				var role models.Role
				if err := tx.First(&role, rID).Error; err == nil {
					tx.Model(&user).Association("Roles").Append(&role)
				}
			}
		}
	}
	if !commitTx(c, tx) {
		return
	}

	database.DB.Preload("Roles").Preload("Branch").First(&user, user.ID)
	utils.SendSuccess(c, "Data pengguna diperbarui", user)
}

// userHasTransactions: pernah membuat transaksi, memegang nota, mengantar, atau terhubung ke data sales.
func userHasTransactions(id uuid.UUID) bool {
	found := true // gagal memeriksa = anggap ada
	database.DB.Raw(`SELECT EXISTS (SELECT 1 FROM sales WHERE created_by = @u OR picker_id = @u OR checker_id = @u OR warehouse_shipped_by = @u)
		OR EXISTS (SELECT 1 FROM sales_orders WHERE created_by = @u) OR EXISTS (SELECT 1 FROM purchases WHERE created_by = @u)
		OR EXISTS (SELECT 1 FROM purchase_orders WHERE created_by = @u) OR EXISTS (SELECT 1 FROM sales_deliveries WHERE created_by = @u OR driver_id = @u)
		OR EXISTS (SELECT 1 FROM cash_transactions WHERE created_by = @u) OR EXISTS (SELECT 1 FROM journals WHERE created_by = @u)
		OR EXISTS (SELECT 1 FROM sales_representatives WHERE user_id = @u)`, sql.Named("u", id)).Scan(&found)
	return found
}

// SetUserActive: PUT /users/:id/active {is_active, reason}, khusus SuperAdmin.
// Karyawan / sales resign: akun tidak bisa login dan tidak bisa dipilih untuk tugas baru. Data transaksi, data sales,
// peran, dan laporan tidak disentuh sama sekali.
func (h *UserHandler) SetUserActive(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		IsActive *bool  `json:"is_active"`
		Reason   string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.IsActive == nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak lengkap", nil)
		return
	}
	var user models.User
	if err := database.DB.First(&user, "id = ?", id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	by := c.MustGet("user_id").(uuid.UUID)
	reason := truncRunes(strings.TrimSpace(req.Reason), 255)
	switch {
	case user.CompanyID != c.MustGet("company_id").(uuid.UUID) && !isOwnerCtx(c):
		utils.SendError(c, http.StatusForbidden, "Pengguna ini milik unit usaha lain", nil)
		return
	case user.ID == by:
		utils.SendError(c, http.StatusBadRequest, "Anda tidak dapat menonaktifkan akun sendiri", nil)
		return
	case user.IsOwner && !isOwnerCtx(c):
		utils.SendError(c, http.StatusForbidden, "Akun Owner hanya dapat diubah oleh Owner", nil)
		return
	case !*req.IsActive && reason == "":
		utils.SendError(c, http.StatusBadRequest, "Isi alasan, misalnya: resign", nil)
		return
	}
	upd := map[string]interface{}{"is_active": true, "deactivated_at": nil, "deactivated_reason": "", "failed_logins": 0, "locked_until": nil}
	if !*req.IsActive {
		upd = map[string]interface{}{"is_active": false, "deactivated_at": time.Now(), "deactivated_reason": reason}
	}
	if err := database.DB.Model(&user).Updates(upd).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	if *req.IsActive {
		utils.SendSuccess(c, user.FullName+" aktif kembali", nil)
		return
	}
	revokeSessions(user.ID, nil, &by, "Akun dinonaktifkan") // langsung keluar dari web & HP

	// Tugas yang masih dipegang perlu dialihkan Admin
	var open []string
	database.DB.Raw(`SELECT DISTINCT s.invoice_no FROM sales s LEFT JOIN sales_deliveries sd ON sd.company_id = s.company_id
			AND sd.delivery_no = s.delivery_order_no AND s.delivery_order_no <> '' AND sd.deleted_at IS NULL
		WHERE s.deleted_at IS NULL AND s.status <> 'CANCELLED' AND ((s.picker_id = @u AND s.fulfillment_status = 'PICKING')
			OR (s.checker_id = @u AND s.fulfillment_status IN ('CEK', 'MENUNGGU_CETAK')) OR (sd.driver_id = @u AND s.status = 'DIKIRIM' AND sd.proof_at IS NULL))
		ORDER BY 1`, sql.Named("u", user.ID)).Scan(&open)
	msg := user.FullName + " dinonaktifkan. Data transaksi dan laporan tidak berubah."
	if len(open) > 0 {
		msg += " Masih memegang nota: " + strings.Join(open, ", ") + ". Alihkan lewat menu Picking / Pengiriman."
	}
	utils.SendSuccess(c, msg, gin.H{"open_tasks": open})
}

func (h *UserHandler) DeleteUser(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var user models.User
	if err := database.DB.First(&user, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", err.Error())
		return
	}
	if user.CompanyID != c.MustGet("company_id").(uuid.UUID) && !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Pengguna ini milik unit usaha lain", nil)
		return
	}
	if userIsPrivileged(user.ID) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya SuperAdmin yang dapat menghapus akun SuperAdmin / ADMINISTRATOR", nil)
		return
	}
	if user.ID == c.MustGet("user_id").(uuid.UUID) {
		utils.SendError(c, http.StatusForbidden, "Anda tidak dapat menghapus akun sendiri", nil)
		return
	}
	if userHasTransactions(user.ID) {
		utils.SendError(c, http.StatusConflict, "User ini sudah punya data transaksi, jadi tidak bisa dihapus. Minta SuperAdmin menonaktifkan supaya data & laporannya tetap utuh.", nil)
		return
	}

	tx := database.DB.Begin()
	tx.Model(&user).Association("Roles").Clear()
	tx.Model(&user).Association("BranchAccesses").Clear()
	tx.Model(&user).Association("WarehouseAccesses").Clear()
	if err := tx.Delete(&user).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus pengguna", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Pengguna berhasil dihapus", nil)
}

// ==========================================
// Roles & Permissions (Kelompok Akses User)
// ==========================================

func (h *UserHandler) GetRoles(c *gin.Context) {
	// Ensure ADMINISTRATOR role exists
	var adminRole models.Role
	if err := database.DB.Where("name = ?", "ADMINISTRATOR").First(&adminRole).Error; err != nil {
		adminRole = models.Role{
			Name:        "ADMINISTRATOR",
			Description: "Akses penuh ke seluruh modul sistem apotek dan POS",
			IsSystem:    true,
		}
		database.DB.Create(&adminRole)
		EnsureDefaultRolePermissions(adminRole.ID, "ADMINISTRATOR")
	}

	var roles []models.Role
	database.DB.Order("is_system DESC, name ASC").Find(&roles)

	// Ensure permissions exist for each role
	for _, r := range roles {
		EnsureDefaultRolePermissions(r.ID, r.Name)
	}

	utils.SendSuccess(c, "Daftar kelompok akses", roles)
}

type RoleRequest struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

func (h *UserHandler) CreateRole(c *gin.Context) {
	var req RoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Nama kelompok akses wajib diisi", err.Error())
		return
	}

	trimmedName := strings.TrimSpace(req.Name)
	if trimmedName == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama kelompok akses tidak boleh kosong", "")
		return
	}
	if len([]rune(trimmedName)) > 50 || len([]rune(strings.TrimSpace(req.Description))) > 255 {
		utils.SendError(c, http.StatusBadRequest, "Nama maksimal 50 karakter dan keterangan maksimal 255 karakter", nil)
		return
	}

	var existing models.Role
	if err := database.DB.Where("LOWER(name) = ?", strings.ToLower(trimmedName)).First(&existing).Error; err == nil {
		utils.SendError(c, http.StatusBadRequest, "Nama kelompok akses sudah ada", nil)
		return
	}

	role := models.Role{
		Name:        trimmedName,
		Description: strings.TrimSpace(req.Description),
		IsSystem:    false,
	}

	if err := database.DB.Create(&role).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kelompok akses", err.Error())
		return
	}

	// Seed default permissions
	EnsureDefaultRolePermissions(role.ID, role.Name)

	utils.SendCreated(c, "Kelompok akses berhasil dibuat", role)
}

func (h *UserHandler) UpdateRole(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var role models.Role
	if err := database.DB.First(&role, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Kelompok akses tidak ditemukan", err.Error())
		return
	}
	if roleIsPrivileged(role.ID) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Peran sistem hanya dapat diubah oleh SuperAdmin", nil)
		return
	}

	var req RoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pembaruan tidak valid", err.Error())
		return
	}

	trimmedName := strings.TrimSpace(req.Name)
	if len([]rune(trimmedName)) > 50 || len([]rune(strings.TrimSpace(req.Description))) > 255 {
		utils.SendError(c, http.StatusBadRequest, "Nama maksimal 50 karakter dan keterangan maksimal 255 karakter", nil)
		return
	}
	if role.IsSystem && trimmedName != "" && trimmedName != role.Name {
		// kode memeriksa peran sistem lewat namanya; mengganti nama memutus pemeriksaan itu
		utils.SendError(c, http.StatusForbidden, "Nama kelompok akses sistem tidak dapat diubah", nil)
		return
	}
	if trimmedName != "" && trimmedName != role.Name {
		// check uniqueness
		var duplicate models.Role
		if err := database.DB.Where("LOWER(name) = ? AND id != ?", strings.ToLower(trimmedName), id).First(&duplicate).Error; err == nil {
			utils.SendError(c, http.StatusBadRequest, "Nama kelompok akses sudah digunakan", nil)
			return
		}
		role.Name = trimmedName
	}

	if req.Description != "" {
		role.Description = strings.TrimSpace(req.Description)
	}

	if err := database.DB.Save(&role).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui kelompok akses", err.Error())
		return
	}

	utils.SendSuccess(c, "Kelompok akses diperbarui", role)
}

func (h *UserHandler) DeleteRole(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var role models.Role
	if err := database.DB.First(&role, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Kelompok akses tidak ditemukan", err.Error())
		return
	}
	if roleIsPrivileged(role.ID) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Peran sistem hanya dapat diubah oleh SuperAdmin", nil)
		return
	}

	if role.IsSystem || strings.ToUpper(role.Name) == "ADMINISTRATOR" || strings.ToUpper(role.Name) == "SUPERADMIN" {
		utils.SendError(c, http.StatusForbidden, "Kelompok akses sistem tidak dapat dihapus", nil)
		return
	}

	// Check if assigned to any user
	var userCount int64
	database.DB.Table("user_roles").Where("role_id = ?", id).Count(&userCount)
	if userCount > 0 {
		utils.SendError(c, http.StatusConflict, "Kelompok akses ini masih digunakan oleh pengguna aktif dan tidak dapat dihapus", nil)
		return
	}

	tx := database.DB.Begin()
	tx.Where("role_id = ?", id).Delete(&models.RoleModulePermission{})
	tx.Model(&role).Association("Permissions").Clear()
	if err := tx.Delete(&role).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus kelompok akses", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Kelompok akses berhasil dihapus", nil)
}

func (h *UserHandler) GetRolePermissions(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var role models.Role
	if err := database.DB.First(&role, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Kelompok akses tidak ditemukan", err.Error())
		return
	}

	perms := EnsureDefaultRolePermissions(role.ID, role.Name)
	utils.SendSuccess(c, "Data hak akses modul", perms)
}

type UpdatePermissionItem struct {
	ID                    *uuid.UUID `json:"id"`
	Category              string     `json:"category"`
	Module                string     `json:"module"`
	CanOpen               bool       `json:"can_open"`
	CanCreate             bool       `json:"can_create"`
	CanEdit               bool       `json:"can_edit"`
	CanDelete             bool       `json:"can_delete"`
	LockTransactionNumber bool       `json:"lock_transaction_number"`
	LockDate              bool       `json:"lock_date"`
	Value                 int        `json:"value"`
}

func (h *UserHandler) UpdateRolePermissions(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var role models.Role
	if err := database.DB.First(&role, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Kelompok akses tidak ditemukan", err.Error())
		return
	}
	if roleIsPrivileged(role.ID) && !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Peran sistem hanya dapat diubah oleh SuperAdmin", nil)
		return
	}

	var items []UpdatePermissionItem
	if err := c.ShouldBindJSON(&items); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Format payload hak akses tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	for _, item := range items {
		if item.ID != nil && *item.ID != uuid.Nil {
			tx.Model(&models.RoleModulePermission{}).
				Where("id = ? AND role_id = ?", *item.ID, id).
				Updates(map[string]interface{}{
					"can_open":                item.CanOpen,
					"can_create":              item.CanCreate,
					"can_edit":                item.CanEdit,
					"can_delete":              item.CanDelete,
					"lock_transaction_number": item.LockTransactionNumber,
					"lock_date":               item.LockDate,
					"value":                   item.Value,
				})
		} else {
			// Find by role_id + category + module
			var existing models.RoleModulePermission
			err := tx.Where("role_id = ? AND category = ? AND module = ?", id, item.Category, item.Module).First(&existing).Error
			if err == nil {
				tx.Model(&existing).Updates(map[string]interface{}{
					"can_open":                item.CanOpen,
					"can_create":              item.CanCreate,
					"can_edit":                item.CanEdit,
					"can_delete":              item.CanDelete,
					"lock_transaction_number": item.LockTransactionNumber,
					"lock_date":               item.LockDate,
					"value":                   item.Value,
				})
			} else {
				p := models.RoleModulePermission{
					RoleID:                id,
					Category:              item.Category,
					Module:                item.Module,
					CanOpen:               item.CanOpen,
					CanCreate:             item.CanCreate,
					CanEdit:               item.CanEdit,
					CanDelete:             item.CanDelete,
					LockTransactionNumber: item.LockTransactionNumber,
					LockDate:              item.LockDate,
					Value:                 item.Value,
				}
				tx.Create(&p)
			}
		}
	}
	if !commitTx(c, tx) {
		return
	}
	ForgetModulePerms() // hak baru langsung berlaku di server

	var updatedList []models.RoleModulePermission
	database.DB.Where("role_id = ?", id).Order("category ASC, id ASC").Find(&updatedList)

	utils.SendSuccess(c, "Hak akses berhasil disimpan", updatedList)
}

func (h *UserHandler) GetPermissions(c *gin.Context) {
	var perms []models.Permission
	database.DB.Find(&perms)
	utils.SendSuccess(c, "Daftar wewenang", perms)
}
