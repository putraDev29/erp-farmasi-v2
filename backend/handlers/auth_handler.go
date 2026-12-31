package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type AuthHandler struct {
	cfg *config.Config
}

func NewAuthHandler(cfg *config.Config) *AuthHandler {
	return &AuthHandler{cfg: cfg}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Username dan password wajib diisi", err.Error())
		return
	}

	var user models.User
	if err := database.DB.Preload("Roles").Preload("Company").Preload("Branch").
		Where("username = ? OR email = ?", req.Username, req.Username).First(&user).Error; err != nil {
		logLogin(c, nil, req.Username, "LOGIN_GAGAL", "Username tidak dikenal", "Gagal")
		utils.SendError(c, http.StatusUnauthorized, "Username atau password salah", nil)
		return
	}

	if !user.IsActive {
		logLogin(c, &user, req.Username, "LOGIN_DITOLAK", "Akun nonaktif mencoba login", "Gagal")
		utils.SendError(c, http.StatusForbidden, "Akun Anda dinonaktifkan. Hubungi administrator.", nil)
		return
	}
	if user.LockedUntil != nil && user.LockedUntil.After(time.Now()) {
		mins := int(time.Until(*user.LockedUntil).Minutes()) + 1
		logLogin(c, &user, req.Username, "LOGIN_DITOLAK", "Mencoba login saat akun terkunci", "Gagal")
		utils.SendError(c, http.StatusTooManyRequests, fmt.Sprintf("Akun terkunci karena %d kali salah password. Coba lagi dalam %d menit, atau minta Admin reset password.", maxFailedLogins, mins), nil)
		return
	}

	// Hanya password milik akun itu sendiri (tidak ada password cadangan)
	if !utils.CheckPasswordHash(req.Password, user.PasswordHash) {
		loginFailed(c, &user, req.Username)
		return
	}
	// Password lolos: bila tidak memenuhi aturan (mis. password lama yang lemah), wajib diganti
	mustChange := user.MustChangePassword || utils.ValidatePassword(req.Password, user.Username) != nil
	database.DB.Model(&user).Update("must_change_password", mustChange)
	user.MustChangePassword = mustChange

	client := clientOf(c)
	needTOTP, blocked := totpRequirement(&user, client)
	if blocked != "" {
		logLogin(c, &user, "", "LOGIN_DITOLAK", "Login ditolak: "+blocked, "Gagal")
		utils.SendError(c, http.StatusForbidden, blocked, nil)
		return
	}
	if needTOTP {
		// Langkah kedua: kode authenticator (atau pasang authenticator bila belum)
		mfaToken, err := utils.GenerateMFAToken(user.ID, client, h.cfg.JWTSecret)
		if err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sesi verifikasi", err.Error())
			return
		}
		if user.TOTPEnabled {
			utils.SendSuccess(c, "Masukkan kode dari aplikasi authenticator", gin.H{"mfa_required": true, "mfa_token": mfaToken, "full_name": user.FullName})
		} else {
			utils.SendSuccess(c, "Pasang aplikasi authenticator untuk melanjutkan", gin.H{"mfa_setup_required": true, "mfa_token": mfaToken, "full_name": user.FullName})
		}
		return
	}

	token, err := h.startSession(c, &user, client, methodPassword)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sesi login", err.Error())
		return
	}
	utils.SendSuccess(c, "Login berhasil", gin.H{"token": token, "user": loginUserPayload(&user)})
}

const (
	maxFailedLogins = 5
	lockDuration    = 15 * time.Minute
)

// loginFailed: catat salah password, kunci akun 15 menit setelah 5 kali berturut-turut.
func loginFailed(c *gin.Context, user *models.User, username string) {
	n := user.FailedLogins + 1
	upd := map[string]interface{}{"failed_logins": n}
	msg := fmt.Sprintf("Username atau password salah. Sisa %d percobaan sebelum akun dikunci.", maxFailedLogins-n)
	if n >= maxFailedLogins {
		until := time.Now().Add(lockDuration)
		upd["failed_logins"], upd["locked_until"] = 0, until
		msg = fmt.Sprintf("Akun terkunci %d menit karena %d kali salah password. Minta Admin reset password bila lupa.", int(lockDuration.Minutes()), maxFailedLogins)
	} else if n < 3 {
		msg = "Username atau password salah"
	}
	database.DB.Model(user).Updates(upd)
	logLogin(c, user, username, "LOGIN_GAGAL", fmt.Sprintf("Salah password ke-%d", n), "Gagal")
	body := fmt.Sprintf("%s • %s • IP %s", whoLabel(user), deviceLabel(c.Request.UserAgent(), clientOf(c)), realIP(c))
	if n >= maxFailedLogins {
		logLogin(c, user, username, "LOGIN_TERKUNCI", "Akun terkunci karena salah password berulang", "Gagal")
		notifyLogin(user.ID, "locked", true, "Akun terkunci (salah password)", body)
	} else if n >= 3 {
		notifyLogin(user.ID, "failed", true, fmt.Sprintf("Salah password %d kali", n), body)
	}
	utils.SendError(c, http.StatusUnauthorized, msg, nil)
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

// ChangePassword: pengguna mengganti password sendiri (wajib saat login pertama / password lemah).
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Isi password lama dan password baru", nil)
		return
	}
	var user models.User
	if err := database.DB.First(&user, "id = ?", userID).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	if !utils.CheckPasswordHash(req.OldPassword, user.PasswordHash) {
		utils.SendError(c, http.StatusBadRequest, "Password lama salah", nil)
		return
	}
	if req.NewPassword == req.OldPassword {
		utils.SendError(c, http.StatusBadRequest, "Password baru harus berbeda dari password lama", nil)
		return
	}
	if err := utils.ValidatePassword(req.NewPassword, user.Username); err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	hash, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses password", nil)
		return
	}
	database.DB.Model(&user).Updates(map[string]interface{}{"password_hash": hash, "must_change_password": false, "failed_logins": 0, "locked_until": nil})
	database.DB.Create(&models.AuditLog{
		CompanyID: user.CompanyID, UserID: user.ID, Category: "SISTEM", Action: "GANTI_PASSWORD", Entity: "USER",
		EntityID: user.ID.String(), DocNo: user.Username, Description: "Ganti password sendiri", Status: "Info",
		IPAddress: utils.GetClientIP(c), UserAgent: c.Request.UserAgent(), ComputerName: utils.GetComputerName(c), CreatedAt: time.Now(),
	})
	utils.SendSuccess(c, "Password berhasil diganti", nil)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		utils.SendError(c, http.StatusUnauthorized, "Tidak terotentikasi", nil)
		return
	}

	userID := userIDVal.(uuid.UUID)
	var user models.User
	if err := database.DB.Preload("Roles.Permissions").Preload("Company").Preload("Branch").
		Where("id = ?", userID).First(&user).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}

	var roleNames []string
	var roleIDs []uuid.UUID
	var permNames []string
	permMap := make(map[string]bool)

	for _, r := range user.Roles {
		roleNames = append(roleNames, r.Name)
		roleIDs = append(roleIDs, r.ID)
		for _, p := range r.Permissions {
			if !permMap[p.Name] {
				permMap[p.Name] = true
				permNames = append(permNames, p.Name)
			}
		}
	}

	var modulePerms []models.RoleModulePermission
	if len(roleIDs) > 0 {
		database.DB.Where("role_id IN ?", roleIDs).Find(&modulePerms)
	}

	// Check if this user is a customer / has linked customer record
	customer := customerOfUser(&user)

	utils.SendSuccess(c, "Data pengguna", gin.H{
		"id":                   user.ID,
		"username":             user.Username,
		"full_name":            user.FullName,
		"email":                user.Email,
		"phone":                user.Phone,
		"company_id":           user.CompanyID,
		"branch_id":            user.BranchID,
		"roles":                roleNames,
		"permissions":          permNames,
		"module_permissions":   modulePerms,
		"mobile_permissions":   mobilePermissionsOf(&user),
		"company":              user.Company,
		"branch":               user.Branch,
		"customer":             customer,
		"is_owner":             user.IsOwner,
		"must_change_password": user.MustChangePassword,
	})
}

type RegisterCustomerRequest struct {
	Username     string `json:"username" binding:"required"`
	Password     string `json:"password" binding:"required"`
	FullName     string `json:"full_name" binding:"required"`
	Email        string `json:"email"`
	Phone        string `json:"phone" binding:"required"`
	CustomerType string `json:"customer_type"` // UMUM (eceran, unit Apotek) atau PBF (sarana farmasi, unit PBF); kosong = PBF
	BusinessName string `json:"business_name"` // wajib untuk PBF
	PharmacyType string `json:"pharmacy_type"` // APOTEK, KLINIK, RUMAH_SAKIT, PBF
	Address      string `json:"address"`
	City         string `json:"city"`
	Province     string `json:"province"`
}

func (h *AuthHandler) RegisterCustomer(c *gin.Context) {
	var req RegisterCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data registrasi pelanggan tidak lengkap", err.Error())
		return
	}

	// 1. Unit usaha & cabang: pelanggan umum (B2C) ke unit Apotek, sarana farmasi (B2B) ke unit PBF
	var company models.Company
	unit := "PBF"
	switch strings.ToUpper(strings.TrimSpace(req.CustomerType)) {
	case "", "PBF":
		if strings.TrimSpace(req.BusinessName) == "" {
			utils.SendError(c, http.StatusBadRequest, "Nama sarana / usaha wajib diisi", nil)
			return
		}
	case "UMUM":
		unit = "APOTEK"
		if strings.TrimSpace(req.Address) == "" {
			utils.SendError(c, http.StatusBadRequest, "Alamat wajib diisi", nil)
			return
		}
	default:
		utils.SendError(c, http.StatusBadRequest, "Pilih jenis pelanggan: Pelanggan Umum atau PBF", nil)
		return
	}
	if err := database.DB.Where("is_active = true AND business_type = ?", unit).Order("created_at").Limit(1).Take(&company).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Unit "+unit+" belum tersedia. Hubungi Admin.", err.Error())
		return
	}
	var branch models.Branch
	if err := database.DB.Where("company_id = ? AND is_active = true", company.ID).Order("is_head_office DESC, created_at").First(&branch).Error; err != nil {
		branch.ID = uuid.Nil
	}

	// 2. Check if username or email already exists
	var existingUser models.User
	query := database.DB.Where("username = ?", req.Username)
	if req.Email != "" {
		query = database.DB.Where("username = ? OR email = ?", req.Username, req.Email)
	}
	if err := query.First(&existingUser).Error; err == nil {
		utils.SendError(c, http.StatusConflict, "Username atau email sudah digunakan. Silakan gunakan yang lain.", nil)
		return
	}

	if err := utils.ValidatePassword(req.Password, req.Username); err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// 3. Hash password
	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses keamanan password", err.Error())
		return
	}

	// 4. Ensure PELANGGAN role exists
	var role models.Role
	if err := database.DB.Where("name = 'PELANGGAN'").First(&role).Error; err != nil {
		role = models.Role{
			Name:        "PELANGGAN",
			Description: "Role Pelanggan Mobile App (Pemesanan Obat & Registrasi Sarana)",
		}
		_ = database.DB.Create(&role).Error
	}

	// Email boleh kosong, tetapi kolom email akun harus unik: akun tanpa email diberi alamat internal
	userEmail := strings.TrimSpace(req.Email)
	if userEmail == "" {
		userEmail = strings.ToLower(req.Username) + "@pelanggan.local"
	}

	// 5. Create user
	user := models.User{
		CompanyID:    company.ID,
		BranchID:     branch.ID,
		Username:     req.Username,
		Email:        userEmail,
		Phone:        req.Phone,
		FullName:     req.FullName,
		PasswordHash: hashedPassword,
		IsActive:     true,
	}
	if err := database.DB.Create(&user).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat akun pelanggan", err.Error())
		return
	}

	if role.ID != uuid.Nil {
		_ = database.DB.Model(&user).Association("Roles").Append(&role)
	}

	// 6. Generate Customer Code (e.g. PL-00001)
	custCode := nextAutoCode(&models.Customer{}, company.ID, "PL-%05d")

	pharmType := req.PharmacyType
	if pharmType == "" {
		pharmType = "APOTEK"
	}

	// 7. Create Customer Record
	customer := models.Customer{
		CompanyID:          company.ID,
		UserID:             &user.ID,
		Code:               custCode,
		Name:               req.BusinessName,
		ContactPerson:      req.FullName,
		Phone:              req.Phone,
		Email:              req.Email,
		Address:            req.Address,
		City:               req.City,
		Province:           req.Province,
		PharmacyType:       pharmType,
		IsPharmacyFacility: true,
		CustomerStatus:     "Menunggu Verifikasi",
		IsVerified:         false,
		IsActive:           true,
	}
	if unit == "APOTEK" {
		// Pelanggan umum tidak punya izin sarana, jadi tidak perlu verifikasi
		customer.Name = req.FullName
		customer.PharmacyType = "UMUM"
		customer.IsPharmacyFacility = false
		customer.CustomerStatus = "Terdaftar"
	}
	if err := database.DB.Create(&customer).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat data sarana pelanggan", err.Error())
		return
	}

	if unit == "APOTEK" {
		pushCustomerWeb(&customer, "customer_new", "info", "Pelanggan umum baru mendaftar", customer.Name+" mendaftar dari aplikasi.")
	} else {
		pushCustomerWeb(&customer, "customer_new", "warning", "Pelanggan baru mendaftar", customer.Name+" mendaftar dari aplikasi. Menunggu verifikasi Admin.")
	}

	// 8. Sesi login + token
	roleNames := []string{"PELANGGAN"}
	user.Roles = []models.Role{{Name: "PELANGGAN"}}
	token, err := h.startSession(c, &user, clientOf(c), "daftar")
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat token login", err.Error())
		return
	}

	utils.SendCreated(c, "Registrasi akun pelanggan berhasil", gin.H{
		"token": token,
		"user": gin.H{
			"id":         user.ID,
			"username":   user.Username,
			"full_name":  user.FullName,
			"email":      user.Email,
			"phone":      user.Phone,
			"roles":      roleNames,
			"company_id": user.CompanyID,
			"branch_id":  user.BranchID,
			"customer":   customer,
		},
	})
}
