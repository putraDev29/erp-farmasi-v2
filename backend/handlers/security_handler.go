package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/database"
	"farmasi/backend/middleware"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
)

// Keamanan login:
//   - Authenticator (TOTP) wajib untuk semua pengguna ERP, di web maupun aplikasi HP.
//     Aplikasi HP hanya untuk peran yang punya layar di HP (Sales, Sopir, Checker, Gudang).
//   - Setiap login yang berhasil membuat sesi (user_sessions) yang bisa dicabut Superadmin.
//   - Kejadian login dikirim sebagai notifikasi ke tab web Superadmin.

const (
	superAdminRole      = "SuperAdmin"
	totpIssuer          = "Farmasi ERP"
	backupCodeCount     = 10
	loginNotifySetting  = "login_notify_mode" // ALL | SUSPICIOUS | OFF
	loginActivityHref   = "/settings/login-activity"
	clientWeb           = "web"
	clientMobile        = "mobile"
	methodPassword      = "password"
	methodAuthenticator = "authenticator"
	methodBackupCode    = "kode_cadangan"
)

// Peran yang boleh login dari aplikasi HP (bisa ditambah lewat Pengaturan > Akses User Mobile).
var mobileRoles = map[string]bool{"SALES": true, "SOPIR": true, "CHECKER": true, "GUDANG": true, "PICKER": true, "PELANGGAN": true}

func clientOf(c *gin.Context) string {
	if strings.EqualFold(c.GetHeader("X-Client"), clientMobile) || strings.HasPrefix(c.Request.UserAgent(), "Dart/") {
		return clientMobile
	}
	return clientWeb
}

func roleNamesOf(u *models.User) []string {
	out := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		out = append(out, r.Name)
	}
	return out
}

// totpRequirement: apakah login ini wajib kode authenticator, atau ditolak (pesan berisi alasan).
func totpRequirement(u *models.User, client string) (bool, string) {
	roles := roleNamesOf(u)
	onlyCustomer := len(roles) > 0
	allMobile := len(roles) > 0
	for _, r := range roles {
		up := strings.ToUpper(r)
		if up != "PELANGGAN" {
			onlyCustomer = false
		}
		if !mobileRoles[up] {
			allMobile = false
		}
	}
	if onlyCustomer {
		return false, "" // akun pelanggan (belanja online), bukan pengguna ERP
	}
	if client == clientMobile {
		if u.ID != uuid.Nil && database.DB != nil {
			if len(mobilePermissionsOf(u)) == 0 {
				return false, "Akun ini tidak punya akses di aplikasi HP. Silakan aktifkan di Akses User Mobile atau login lewat web ERP."
			}
		} else if !allMobile {
			return false, "Akun ini tidak punya akses di aplikasi HP. Silakan login lewat web ERP."
		}
	} else if middleware.AppOnlyRoles(roles) {
		return false, middleware.AppOnlyMessage
	}
	return true, ""
}

// realIP: alamat asli koneksi. Header X-Real-IP dari browser diabaikan (bisa diisi sembarang);
// X-Forwarded-For hanya dipercaya bila permintaan datang dari proxy di server yang sama.
func realIP(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		host = c.Request.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if fwd := strings.TrimSpace(c.GetHeader("X-Forwarded-For")); fwd != "" && ip.IsLoopback() {
			parts := strings.Split(fwd, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
				return last
			}
		}
	}
	if host == "::1" {
		return "127.0.0.1"
	}
	return host
}

// deviceLabel: ringkasan perangkat dari User-Agent, mis. "Chrome • Windows" / "Aplikasi HP".
func deviceLabel(ua, client string) string {
	if client == clientMobile || strings.HasPrefix(ua, "Dart/") {
		return "Aplikasi HP"
	}
	l := strings.ToLower(ua)
	browser := "Browser"
	switch {
	case strings.Contains(l, "edg/"):
		browser = "Edge"
	case strings.Contains(l, "opr/") || strings.Contains(l, "opera"):
		browser = "Opera"
	case strings.Contains(l, "firefox/"):
		browser = "Firefox"
	case strings.Contains(l, "chrome/"):
		browser = "Chrome"
	case strings.Contains(l, "safari/"):
		browser = "Safari"
	case strings.Contains(l, "electron/"):
		browser = "Aplikasi Desktop"
	}
	if strings.Contains(l, "electron/") {
		browser = "Aplikasi Desktop"
	}
	osName := ""
	switch {
	case strings.Contains(l, "android"):
		osName = "Android"
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad"):
		osName = "iPhone/iPad"
	case strings.Contains(l, "windows"):
		osName = "Windows"
	case strings.Contains(l, "mac os"):
		osName = "Mac"
	case strings.Contains(l, "linux"):
		osName = "Linux"
	}
	if osName == "" {
		return browser
	}
	return browser + " • " + osName
}

func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// logLogin mencatat kejadian login ke Log Aktivitas (entity LOGIN), dengan IP asli dan perangkat.
func logLogin(c *gin.Context, u *models.User, username, action, desc, status string) {
	var companyID, userID uuid.UUID
	if u != nil {
		companyID, userID = u.CompanyID, u.ID
		if username == "" {
			username = u.Username
		}
	}
	database.DB.Create(&models.AuditLog{
		CompanyID: companyID, UserID: userID, Category: "SISTEM", Action: action, Entity: "LOGIN",
		EntityID: userID.String(), DocNo: trunc(username, 100), Description: desc, Status: status,
		IPAddress: trunc(realIP(c), 45), UserAgent: trunc(c.Request.UserAgent(), 255),
		ComputerName: trunc(deviceLabel(c.Request.UserAgent(), clientOf(c)), 100), CreatedAt: time.Now(),
	})
}

// ===== Notifikasi ke Superadmin =====

func loginNotifyMode() string {
	var s models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, loginNotifySetting).First(&s).Error == nil {
		switch s.Value {
		case "ALL", "SUSPICIOUS", "OFF":
			return s.Value
		}
	}
	return "ALL"
}

func superAdminIDs(except uuid.UUID) []uuid.UUID {
	var ids []uuid.UUID
	database.DB.Raw(`SELECT DISTINCT u.id FROM users u
		JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE u.deleted_at IS NULL AND u.is_active = true AND r.name = ? AND u.id <> ?`, superAdminRole, except).Scan(&ids)
	return ids
}

// notifyLogin: suspicious=true untuk kejadian yang perlu diwaspadai (gagal, terkunci, perangkat baru, kode cadangan).
func notifyLogin(actor uuid.UUID, event string, suspicious bool, title, body string) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif login] panic: %v", r)
			}
		}()
		mode := loginNotifyMode()
		if mode == "OFF" || (mode == "SUSPICIOUS" && !suspicious) {
			return
		}
		ids := superAdminIDs(actor)
		if len(ids) == 0 {
			return
		}
		level := "info"
		if suspicious {
			level = "warning"
		}
		services.Realtime.SendToUsersWeb(ids, map[string]string{
			"type": "fulfillment_web", "event": "login_" + event, "level": level, "sale_id": uuid.NewString(),
			"title": title, "body": body, "at": time.Now().Format(time.RFC3339), "href": loginActivityHref,
		})
	}()
}

func whoLabel(u *models.User) string {
	roles := strings.Join(roleNamesOf(u), ", ")
	if roles == "" {
		return u.FullName
	}
	return fmt.Sprintf("%s (%s)", u.FullName, roles)
}

// ===== Sesi =====

// startSession: login sah → buat sesi, token akses, catat log, kirim notifikasi.
func (h *AuthHandler) startSession(c *gin.Context, u *models.User, client, method string) (string, error) {
	now := time.Now()
	ua := trunc(c.Request.UserAgent(), 255)
	ip := realIP(c)
	device := deviceLabel(ua, client)

	var seen int64
	database.DB.Model(&models.UserSession{}).Where("user_id = ? AND user_agent = ?", u.ID, ua).Count(&seen)

	// Login HP berlaku lama, tetapi sesi gugur bila HP tidak dipakai MobileIdleHours (dicek middleware.SessionActive)
	tokenHours := h.cfg.JWTExpirationHours
	if client == clientMobile {
		tokenHours = h.cfg.MobileTokenDays * 24
	}
	sess := models.UserSession{
		UserID: u.ID, CompanyID: u.CompanyID, Client: client, Method: method, IPAddress: trunc(ip, 64),
		UserAgent: ua, Device: trunc(device, 100), CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(time.Duration(tokenHours) * time.Hour),
	}
	if err := database.DB.Create(&sess).Error; err != nil {
		return "", err
	}
	token, err := utils.GenerateToken(u.ID, u.CompanyID, u.BranchID, u.Username, u.Email, roleNamesOf(u),
		h.cfg.JWTSecret, tokenHours, sess.ID.String(), client)
	if err != nil {
		return "", err
	}
	u.LastLoginAt = &now
	database.DB.Model(u).Updates(map[string]interface{}{"last_login_at": now, "failed_logins": 0, "locked_until": nil})

	how := map[string]string{methodPassword: "password", methodAuthenticator: "password + authenticator", methodBackupCode: "password + KODE CADANGAN", "daftar": "pendaftaran akun"}[method]
	logLogin(c, u, "", "LOGIN", fmt.Sprintf("Login berhasil (%s) dari %s", how, device), "Sukses")

	newDevice := seen == 0 && client == clientWeb
	hour := now.Hour()
	offHours := hour < 6 || hour >= 22
	body := fmt.Sprintf("%s • %s • IP %s • %s", whoLabel(u), device, ip, now.Format("15:04"))
	switch {
	case method == methodBackupCode:
		notifyLogin(u.ID, "backup_code", true, "Login memakai kode cadangan", body+". HP authenticator mungkin hilang.")
	case newDevice:
		notifyLogin(u.ID, "new_device", true, "Login dari perangkat baru", body)
	case offHours:
		notifyLogin(u.ID, "off_hours", true, "Login di luar jam kerja", body)
	default:
		notifyLogin(u.ID, "ok", false, "Login: "+u.FullName, body)
	}
	// Web: token hanya di cookie HttpOnly (tidak dikirim ke skrip halaman). HP: token lewat respons.
	if client == clientWeb {
		middleware.SetSessionCookie(c, token, sess.ExpiresAt)
		return "", nil
	}
	return token, nil
}

func loginUserPayload(u *models.User) gin.H {
	return gin.H{
		"id":                   u.ID,
		"username":             u.Username,
		"full_name":            u.FullName,
		"email":                u.Email,
		"phone":                u.Phone,
		"roles":                roleNamesOf(u),
		"mobile_permissions":   mobilePermissionsOf(u),
		"company_id":           u.CompanyID,
		"branch_id":            u.BranchID,
		"company":              u.Company,
		"branch":               u.Branch,
		"customer":             customerOfUser(u),
		"is_owner":             u.IsOwner,
		"must_change_password": u.MustChangePassword,
		"totp_enabled":         u.TOTPEnabled,
	}
}

// revokeSessions mencabut sesi aktif (semua sesi user bila sessionID nil).
func revokeSessions(userID uuid.UUID, sessionID *uuid.UUID, by *uuid.UUID, reason string) int64 {
	now := time.Now()
	q := database.DB.Model(&models.UserSession{}).Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now)
	if sessionID != nil {
		q = q.Where("id = ?", *sessionID)
	}
	var ids []uuid.UUID
	q.Pluck("id", &ids)
	if len(ids) == 0 {
		return 0
	}
	database.DB.Model(&models.UserSession{}).Where("id IN ?", ids).
		Updates(map[string]interface{}{"revoked_at": now, "revoked_by": by, "revoke_reason": trunc(reason, 100)})
	middleware.ForgetSession(ids...)
	return int64(len(ids))
}

// ===== Langkah authenticator saat login =====

type mfaRequest struct {
	MFAToken string `json:"mfa_token" binding:"required"`
	Code     string `json:"code"`
}

// mfaUser: user dari token verifikasi, dengan pengecekan aktif & kunci.
func (h *AuthHandler) mfaUser(c *gin.Context, tok string) (*models.User, string, bool) {
	claims, err := utils.ValidateMFAToken(tok, h.cfg.JWTSecret)
	if err != nil {
		utils.SendError(c, http.StatusUnauthorized, "Waktu verifikasi habis. Silakan login ulang.", nil)
		return nil, "", false
	}
	var u models.User
	if err := database.DB.Preload("Roles").Preload("Company").Preload("Branch").First(&u, "id = ?", claims.UserID).Error; err != nil || !u.IsActive {
		utils.SendError(c, http.StatusUnauthorized, "Akun tidak aktif. Hubungi administrator.", nil)
		return nil, "", false
	}
	if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		mins := int(time.Until(*u.LockedUntil).Minutes()) + 1
		utils.SendError(c, http.StatusTooManyRequests, fmt.Sprintf("Akun terkunci. Coba lagi dalam %d menit.", mins), nil)
		return nil, "", false
	}
	return &u, claims.Client, true
}

// codeFailed: kode salah dihitung bersama salah password (5x → akun terkunci 15 menit).
func codeFailed(c *gin.Context, u *models.User, what string) {
	n := u.FailedLogins + 1
	upd := map[string]interface{}{"failed_logins": n}
	msg := fmt.Sprintf("%s salah. Sisa %d percobaan sebelum akun dikunci.", what, maxFailedLogins-n)
	locked := false
	if n >= maxFailedLogins {
		until := time.Now().Add(lockDuration)
		upd["failed_logins"], upd["locked_until"] = 0, until
		msg = fmt.Sprintf("Akun terkunci %d menit karena %d kali salah.", int(lockDuration.Minutes()), maxFailedLogins)
		locked = true
	}
	database.DB.Model(u).Updates(upd)
	logLogin(c, u, "", "OTP_GAGAL", fmt.Sprintf("%s salah ke-%d", what, n), "Gagal")
	body := fmt.Sprintf("%s • %s • IP %s", whoLabel(u), deviceLabel(c.Request.UserAgent(), clientOf(c)), realIP(c))
	if locked {
		logLogin(c, u, "", "LOGIN_TERKUNCI", "Akun terkunci karena kode authenticator salah berulang", "Gagal")
		notifyLogin(u.ID, "locked", true, "Akun terkunci (kode authenticator salah)", body)
	} else if n >= 3 {
		notifyLogin(u.ID, "otp_failed", true, fmt.Sprintf("Kode authenticator salah %d kali", n), body)
	}
	utils.SendError(c, http.StatusUnauthorized, msg, nil)
}

// POST /auth/2fa/setup {mfa_token} — buat rahasia baru (belum aktif) untuk dipindai lewat QR.
func (h *AuthHandler) TOTPSetup(c *gin.Context) {
	var req mfaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Token verifikasi wajib diisi", nil)
		return
	}
	u, _, ok := h.mfaUser(c, req.MFAToken)
	if !ok {
		return
	}
	if u.TOTPEnabled {
		utils.SendError(c, http.StatusConflict, "Authenticator sudah aktif. Masukkan kodenya untuk login.", nil)
		return
	}
	secret, err := utils.NewTOTPSecret()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kode rahasia", nil)
		return
	}
	enc, err := utils.EncryptSecret(secret, h.cfg.TOTPKey)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan kode rahasia", nil)
		return
	}
	database.DB.Model(u).Updates(map[string]interface{}{"totp_secret": enc, "totp_last_counter": 0})
	account := u.Username
	if u.Company != nil && u.Company.Name != "" {
		account = u.Username + " (" + u.Company.Name + ")"
	}
	otpURL := utils.TOTPURL(totpIssuer, account, secret)
	qrPNG := ""
	if png, err := qrcode.Encode(otpURL, qrcode.Medium, 240); err == nil {
		qrPNG = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	utils.SendSuccess(c, "Pindai QR dengan aplikasi authenticator", gin.H{
		"secret":      secret,
		"qr":          qrPNG,
		"otpauth_url": otpURL,
		"issuer":      totpIssuer,
		"account":     account,
	})
}

func (h *AuthHandler) storeBackupCodes(u *models.User) ([]string, error) {
	codes, err := utils.NewBackupCodes(backupCodeCount)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, len(codes))
	for i, cd := range codes {
		hashes[i] = utils.HashBackupCode(u.ID.String(), cd)
	}
	raw, _ := json.Marshal(hashes)
	if err := database.DB.Model(u).Update("totp_backup_codes", string(raw)).Error; err != nil {
		return nil, err
	}
	return codes, nil
}

func (h *AuthHandler) decryptedSecret(u *models.User) (string, bool) {
	if u.TOTPSecret == "" {
		return "", false
	}
	s, err := utils.DecryptSecret(u.TOTPSecret, h.cfg.TOTPKey)
	return s, err == nil
}

// POST /auth/2fa/enable {mfa_token, code} — cocokkan kode pertama, aktifkan, beri kode cadangan, lalu login.
func (h *AuthHandler) TOTPEnable(c *gin.Context) {
	var req mfaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Masukkan kode 6 angka dari aplikasi authenticator", nil)
		return
	}
	u, client, ok := h.mfaUser(c, req.MFAToken)
	if !ok {
		return
	}
	if u.TOTPEnabled {
		utils.SendError(c, http.StatusConflict, "Authenticator sudah aktif. Masukkan kodenya untuk login.", nil)
		return
	}
	secret, ok := h.decryptedSecret(u)
	if !ok {
		utils.SendError(c, http.StatusBadRequest, "Pindai QR terlebih dahulu", nil)
		return
	}
	ctr, valid := utils.VerifyTOTP(secret, req.Code, u.TOTPLastCounter, time.Now())
	if !valid {
		codeFailed(c, u, "Kode authenticator")
		return
	}
	now := time.Now()
	database.DB.Model(u).Updates(map[string]interface{}{"totp_enabled": true, "totp_enabled_at": now, "totp_last_counter": ctr})
	u.TOTPEnabled, u.TOTPEnabledAt = true, &now
	codes, err := h.storeBackupCodes(u)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kode cadangan", nil)
		return
	}
	logLogin(c, u, "", "AKTIF_2FA", "Authenticator diaktifkan", "Info")
	token, err := h.startSession(c, u, client, methodAuthenticator)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sesi login", err.Error())
		return
	}
	utils.SendSuccess(c, "Authenticator aktif", gin.H{"token": token, "user": loginUserPayload(u), "backup_codes": codes})
}

// POST /auth/2fa/verify {mfa_token, code} — kode 6 angka dari aplikasi, atau kode cadangan XXXX-XXXX.
func (h *AuthHandler) TOTPVerify(c *gin.Context) {
	var req mfaRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Code) == "" {
		utils.SendError(c, http.StatusBadRequest, "Masukkan kode dari aplikasi authenticator", nil)
		return
	}
	u, client, ok := h.mfaUser(c, req.MFAToken)
	if !ok {
		return
	}
	if !u.TOTPEnabled {
		utils.SendError(c, http.StatusBadRequest, "Authenticator belum dipasang. Silakan login ulang untuk memasang.", nil)
		return
	}
	code := strings.ReplaceAll(strings.TrimSpace(req.Code), " ", "")
	method := methodAuthenticator
	backupLeft := 0
	if len(code) == 6 && strings.Trim(code, "0123456789") == "" {
		secret, ok := h.decryptedSecret(u)
		if !ok {
			utils.SendError(c, http.StatusInternalServerError, "Data authenticator rusak. Minta Superadmin reset authenticator.", nil)
			return
		}
		ctr, valid := utils.VerifyTOTP(secret, code, u.TOTPLastCounter, time.Now())
		if !valid {
			codeFailed(c, u, "Kode authenticator")
			return
		}
		database.DB.Model(u).Update("totp_last_counter", ctr)
	} else {
		var hashes []string
		_ = json.Unmarshal([]byte(u.TOTPBackupCodes), &hashes)
		want := utils.HashBackupCode(u.ID.String(), code)
		idx := -1
		for i, hs := range hashes {
			if hs == want {
				idx = i
				break
			}
		}
		if idx < 0 {
			codeFailed(c, u, "Kode cadangan")
			return
		}
		hashes = append(hashes[:idx], hashes[idx+1:]...)
		raw, _ := json.Marshal(hashes)
		database.DB.Model(u).Update("totp_backup_codes", string(raw))
		backupLeft = len(hashes)
		method = methodBackupCode
	}
	token, err := h.startSession(c, u, client, method)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sesi login", err.Error())
		return
	}
	resp := gin.H{"token": token, "user": loginUserPayload(u)}
	if method == methodBackupCode {
		resp["backup_codes_left"] = backupLeft
	}
	utils.SendSuccess(c, "Login berhasil", resp)
}

// ===== Untuk pengguna yang sudah login =====

// GET /auth/2fa/status
func (h *AuthHandler) TOTPStatus(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var u models.User
	if err := database.DB.First(&u, "id = ?", userID).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	var hashes []string
	_ = json.Unmarshal([]byte(u.TOTPBackupCodes), &hashes)
	utils.SendSuccess(c, "Status authenticator", gin.H{
		"enabled": u.TOTPEnabled, "enabled_at": u.TOTPEnabledAt, "backup_codes_left": len(hashes),
	})
}

// POST /auth/2fa/backup-codes {code} — buat ulang 10 kode cadangan (kode lama tidak berlaku).
func (h *AuthHandler) RegenerateBackupCodes(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Code string `json:"code"`
	}
	_ = c.ShouldBindJSON(&req)
	var u models.User
	if err := database.DB.Preload("Roles").First(&u, "id = ?", userID).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	if !u.TOTPEnabled {
		utils.SendError(c, http.StatusBadRequest, "Authenticator belum aktif", nil)
		return
	}
	secret, ok := h.decryptedSecret(&u)
	if !ok {
		utils.SendError(c, http.StatusInternalServerError, "Data authenticator rusak", nil)
		return
	}
	ctr, valid := utils.VerifyTOTP(secret, req.Code, u.TOTPLastCounter, time.Now())
	if !valid {
		utils.SendError(c, http.StatusBadRequest, "Kode authenticator salah", nil)
		return
	}
	database.DB.Model(&u).Update("totp_last_counter", ctr)
	codes, err := h.storeBackupCodes(&u)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kode cadangan", nil)
		return
	}
	logLogin(c, &u, "", "KODE_CADANGAN_BARU", "Kode cadangan dibuat ulang", "Info")
	utils.SendSuccess(c, "Kode cadangan baru dibuat. Kode lama tidak berlaku lagi.", gin.H{"backup_codes": codes})
}

// POST /auth/logout — akhiri sesi ini.
func (h *AuthHandler) Logout(c *gin.Context) {
	userID := c.MustGet("user_id").(uuid.UUID)
	sid := c.MustGet("session_id").(uuid.UUID)
	revokeSessions(userID, &sid, &userID, "Keluar")
	var u models.User
	if database.DB.First(&u, "id = ?", userID).Error == nil {
		logLogin(c, &u, "", "LOGOUT", "Keluar dari sistem", "Info")
	}
	middleware.ClearSessionCookie(c)
	utils.SendSuccess(c, "Sudah keluar", nil)
}

// ===== Pantau Aktivitas Login (khusus Superadmin) =====

type SecurityHandler struct{}

func NewSecurityHandler() *SecurityHandler { return &SecurityHandler{} }

// GET /security/login-activity?from=&to=&user_id=&result=&q=&page=&limit=
func (h *SecurityHandler) LoginActivity(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	// "Login Session": catatan lama pencatat otomatis (tanpa hasil & pengguna yang benar), tidak ditampilkan
	q := database.DB.Table("audit_logs a").Where("a.entity = ? AND a.description <> ?", "LOGIN", "Login Session")
	if from := c.Query("from"); from != "" {
		q = q.Where("a.created_at >= ?", from)
	}
	if to := c.Query("to"); to != "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			q = q.Where("a.created_at < ?", t.AddDate(0, 0, 1))
		}
	}
	if uid := c.Query("user_id"); uid != "" {
		q = q.Where("a.user_id = ?", uid)
	}
	switch c.Query("result") {
	case "ok":
		q = q.Where("a.action = ?", "LOGIN")
	case "failed":
		q = q.Where("a.action IN ?", []string{"LOGIN_GAGAL", "OTP_GAGAL", "LOGIN_TERKUNCI", "LOGIN_DITOLAK"})
	case "logout":
		q = q.Where("a.action IN ?", []string{"LOGOUT", "SESI_DICABUT"})
	case "security":
		q = q.Where("a.action IN ?", []string{"AKTIF_2FA", "RESET_2FA", "KODE_CADANGAN_BARU", "SESI_DICABUT"})
	}
	if kw := strings.TrimSpace(c.Query("q")); kw != "" {
		like := "%" + strings.ToLower(kw) + "%"
		q = q.Where("(LOWER(a.doc_no) LIKE ? OR LOWER(a.ip_address) LIKE ? OR LOWER(a.description) LIKE ? OR LOWER(COALESCE(u.full_name,'')) LIKE ?)", like, like, like, like)
	}
	q = q.Joins("LEFT JOIN users u ON u.id = a.user_id")
	var total int64
	q.Count(&total)
	type row struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		Action      string    `json:"action"`
		Status      string    `json:"status"`
		Description string    `json:"description"`
		Username    string    `json:"username"`
		FullName    string    `json:"full_name"`
		IPAddress   string    `json:"ip_address"`
		Device      string    `json:"device"`
		UserAgent   string    `json:"user_agent"`
		CompanyName string    `json:"company_name"`
	}
	var rows []row
	q.Select(`a.id, a.created_at, a.action, a.status, a.description, a.doc_no AS username, COALESCE(u.full_name,'') AS full_name,
			a.ip_address, a.computer_name AS device, a.user_agent, COALESCE(co.name,'') AS company_name`).
		Joins("LEFT JOIN companies co ON co.id = a.company_id").
		Order("a.created_at DESC").Offset((page - 1) * limit).Limit(limit).Scan(&rows)

	// Ringkasan 24 jam terakhir
	since := time.Now().Add(-24 * time.Hour)
	var sum struct {
		Ok     int64 `json:"ok"`
		Failed int64 `json:"failed"`
		Locked int64 `json:"locked"`
	}
	database.DB.Raw(`SELECT COUNT(*) FILTER (WHERE action = 'LOGIN') AS ok,
			COUNT(*) FILTER (WHERE action IN ('LOGIN_GAGAL','OTP_GAGAL','LOGIN_DITOLAK')) AS failed,
			COUNT(*) FILTER (WHERE action = 'LOGIN_TERKUNCI') AS locked
		FROM audit_logs WHERE entity = 'LOGIN' AND description <> 'Login Session' AND created_at >= ?`, since).Scan(&sum)
	var active int64
	database.DB.Model(&models.UserSession{}).Where("revoked_at IS NULL AND expires_at > ?", time.Now()).Count(&active)

	utils.SendSuccess(c, "Aktivitas login", gin.H{
		"rows": rows, "total": total, "page": page, "limit": limit,
		"summary": gin.H{"ok_24h": sum.Ok, "failed_24h": sum.Failed, "locked_24h": sum.Locked, "active_sessions": active},
	})
}

// GET /security/sessions — sesi yang masih aktif.
func (h *SecurityHandler) ActiveSessions(c *gin.Context) {
	type row struct {
		ID         uuid.UUID `json:"id"`
		UserID     uuid.UUID `json:"user_id"`
		Username   string    `json:"username"`
		FullName   string    `json:"full_name"`
		Client     string    `json:"client"`
		Method     string    `json:"method"`
		IPAddress  string    `json:"ip_address"`
		Device     string    `json:"device"`
		CreatedAt  time.Time `json:"created_at"`
		LastSeenAt time.Time `json:"last_seen_at"`
		ExpiresAt  time.Time `json:"expires_at"`
		Company    string    `json:"company"`
		Roles      string    `json:"roles"`
	}
	var rows []row
	database.DB.Raw(`SELECT s.id, s.user_id, u.username, u.full_name, s.client, s.method, s.ip_address, s.device,
			s.created_at, s.last_seen_at, s.expires_at, COALESCE(co.name,'') AS company,
			COALESCE((SELECT string_agg(r.name, ', ') FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), '') AS roles
		FROM user_sessions s JOIN users u ON u.id = s.user_id
		LEFT JOIN companies co ON co.id = s.company_id
		WHERE s.revoked_at IS NULL AND s.expires_at > ?
		ORDER BY s.last_seen_at DESC`, time.Now()).Scan(&rows)
	cur, _ := c.Get("session_id")
	utils.SendSuccess(c, "Sesi aktif", gin.H{"rows": rows, "current_session_id": cur})
}

// POST /security/sessions/:id/revoke — paksa keluar satu sesi.
func (h *SecurityHandler) RevokeSession(c *gin.Context) {
	sid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID sesi tidak valid", nil)
		return
	}
	if cur, ok := c.Get("session_id"); ok && cur.(uuid.UUID) == sid {
		utils.SendError(c, http.StatusBadRequest, "Ini sesi Anda sendiri. Gunakan menu Keluar.", nil)
		return
	}
	var s models.UserSession
	if err := database.DB.First(&s, "id = ?", sid).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Sesi tidak ditemukan", nil)
		return
	}
	by := c.MustGet("user_id").(uuid.UUID)
	if revokeSessions(s.UserID, &sid, &by, "Dipaksa keluar oleh Superadmin") == 0 {
		utils.SendError(c, http.StatusConflict, "Sesi sudah berakhir", nil)
		return
	}
	var u models.User
	if database.DB.First(&u, "id = ?", s.UserID).Error == nil {
		logLogin(c, &u, "", "SESI_DICABUT", fmt.Sprintf("Dipaksa keluar oleh %s (%s, IP %s)", c.GetString("username"), s.Device, s.IPAddress), "Info")
	}
	utils.SendSuccess(c, "Sesi diakhiri. Pengguna harus login ulang.", nil)
}

// GET /security/users — status authenticator semua pengguna.
func (h *SecurityHandler) UsersTwoFA(c *gin.Context) {
	type row struct {
		ID            uuid.UUID  `json:"id"`
		Username      string     `json:"username"`
		FullName      string     `json:"full_name"`
		IsActive      bool       `json:"is_active"`
		Company       string     `json:"company"`
		Roles         string     `json:"roles"`
		TOTPEnabled   bool       `json:"totp_enabled"`
		TOTPEnabledAt *time.Time `json:"totp_enabled_at"`
		BackupLeft    int        `json:"backup_codes_left"`
		LastLoginAt   *time.Time `json:"last_login_at"`
		LockedUntil   *time.Time `json:"locked_until"`
		Sessions      int        `json:"active_sessions"`
	}
	var rows []row
	database.DB.Raw(`SELECT u.id, u.username, u.full_name, u.is_active, COALESCE(co.name,'') AS company,
			COALESCE((SELECT string_agg(r.name, ', ') FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id), '') AS roles,
			u.totp_enabled, u.totp_enabled_at,
			CASE WHEN COALESCE(u.totp_backup_codes,'') = '' THEN 0 ELSE json_array_length(u.totp_backup_codes::json) END AS backup_left,
			u.last_login_at, u.locked_until,
			(SELECT COUNT(*) FROM user_sessions s WHERE s.user_id = u.id AND s.revoked_at IS NULL AND s.expires_at > ?) AS sessions
		FROM users u LEFT JOIN companies co ON co.id = u.company_id
		WHERE u.deleted_at IS NULL
		ORDER BY u.is_active DESC, u.full_name`, time.Now()).Scan(&rows)
	utils.SendSuccess(c, "Status authenticator pengguna", rows)
}

// POST /security/users/:id/reset-2fa — HP authenticator hilang/rusak: hapus pasangan lama, akhiri semua sesinya.
// Saat login berikutnya pengguna memindai QR baru.
func (h *SecurityHandler) ResetUserTOTP(c *gin.Context) {
	uid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID pengguna tidak valid", nil)
		return
	}
	var u models.User
	if err := database.DB.First(&u, "id = ?", uid).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	by := c.MustGet("user_id").(uuid.UUID)
	if by == uid {
		utils.SendError(c, http.StatusBadRequest, "Authenticator sendiri tidak bisa direset dari sini. Minta Superadmin lain, atau pakai kode cadangan.", nil)
		return
	}
	database.DB.Model(&u).Updates(map[string]interface{}{
		"totp_enabled": false, "totp_secret": "", "totp_enabled_at": nil, "totp_last_counter": 0, "totp_backup_codes": "",
	})
	n := revokeSessions(uid, nil, &by, "Reset authenticator")
	logLogin(c, &u, "", "RESET_2FA", fmt.Sprintf("Authenticator direset oleh %s; %d sesi diakhiri", c.GetString("username"), n), "Info")
	utils.SendSuccess(c, fmt.Sprintf("Authenticator %s direset. Saat login berikutnya ia memindai QR baru.", u.FullName), gin.H{"sessions_revoked": n})
}

// POST /security/users/:id/revoke-sessions — paksa keluar semua sesi seorang pengguna.
func (h *SecurityHandler) RevokeUserSessions(c *gin.Context) {
	uid, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID pengguna tidak valid", nil)
		return
	}
	by := c.MustGet("user_id").(uuid.UUID)
	if by == uid {
		utils.SendError(c, http.StatusBadRequest, "Tidak bisa memaksa keluar akun sendiri", nil)
		return
	}
	var u models.User
	if err := database.DB.First(&u, "id = ?", uid).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengguna tidak ditemukan", nil)
		return
	}
	n := revokeSessions(uid, nil, &by, "Dipaksa keluar oleh Superadmin")
	logLogin(c, &u, "", "SESI_DICABUT", fmt.Sprintf("Semua sesi (%d) diakhiri oleh %s", n, c.GetString("username")), "Info")
	utils.SendSuccess(c, fmt.Sprintf("%d sesi diakhiri", n), gin.H{"sessions_revoked": n})
}

// GET/PUT /security/settings {notify_mode}
func (h *SecurityHandler) GetSettings(c *gin.Context) {
	utils.SendSuccess(c, "Pengaturan keamanan", gin.H{"notify_mode": loginNotifyMode()})
}

func (h *SecurityHandler) UpdateSettings(c *gin.Context) {
	var req struct {
		NotifyMode string `json:"notify_mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.NotifyMode != "ALL" && req.NotifyMode != "SUSPICIOUS" && req.NotifyMode != "OFF") {
		utils.SendError(c, http.StatusBadRequest, "Pilihan notifikasi tidak valid", nil)
		return
	}
	var s models.Setting
	if database.DB.Where("company_id = ? AND key = ?", uuid.Nil, loginNotifySetting).First(&s).Error == nil {
		database.DB.Model(&s).Update("value", req.NotifyMode)
	} else {
		database.DB.Create(&models.Setting{CompanyID: uuid.Nil, Key: loginNotifySetting, Value: req.NotifyMode, Group: "SECURITY", Description: "Notifikasi login ke Superadmin: ALL / SUSPICIOUS / OFF"})
	}
	utils.SendSuccess(c, "Pengaturan disimpan", gin.H{"notify_mode": req.NotifyMode})
}

// sessionOK: dipakai koneksi WebSocket (token lewat query).
func sessionOK(sid string) bool {
	id, err := uuid.Parse(sid)
	return err == nil && middleware.SessionActive(id)
}

// EmergencyResetTOTP: dipanggil dari baris perintah server (main.go reset-2fa <username>).
func EmergencyResetTOTP(username string) error {
	var u models.User
	if err := database.DB.Where("username = ? OR email = ?", username, username).First(&u).Error; err != nil {
		return fmt.Errorf("pengguna %q tidak ditemukan", username)
	}
	database.DB.Model(&u).Updates(map[string]interface{}{
		"totp_enabled": false, "totp_secret": "", "totp_enabled_at": nil, "totp_last_counter": 0, "totp_backup_codes": "",
		"failed_logins": 0, "locked_until": nil,
	})
	n := revokeSessions(u.ID, nil, nil, "Reset authenticator darurat (server)")
	database.DB.Create(&models.AuditLog{
		CompanyID: u.CompanyID, UserID: u.ID, Category: "SISTEM", Action: "RESET_2FA", Entity: "LOGIN",
		EntityID: u.ID.String(), DocNo: u.Username, Description: fmt.Sprintf("Reset authenticator DARURAT lewat perintah server; %d sesi diakhiri", n),
		Status: "Info", IPAddress: "server", ComputerName: "Perintah server", CreatedAt: time.Now(),
	})
	fmt.Printf("Authenticator %s (%s) direset. %d sesi diakhiri. Login berikutnya akan meminta pindai QR baru.\n", u.FullName, u.Username, n)
	return nil
}

// MigrateTOTPSecrets: rahasia authenticator yang masih terenkripsi dengan kunci lama (JWT secret bawaan)
// dienkripsi ulang dengan TOTP_SECRET_KEY, supaya pengguna tidak perlu memindai QR ulang setelah kunci diganti.
func MigrateTOTPSecrets(cfg *config.Config) {
	var users []models.User
	database.DB.Select("id", "username", "totp_secret").Where("COALESCE(totp_secret, '') <> ''").Find(&users)
	moved := 0
	for _, u := range users {
		if _, err := utils.DecryptSecret(u.TOTPSecret, cfg.TOTPKey); err == nil {
			continue
		}
		for _, old := range []string{config.LegacyJWTSecret, cfg.JWTSecret} {
			plain, err := utils.DecryptSecret(u.TOTPSecret, old)
			if err != nil {
				continue
			}
			if enc, err := utils.EncryptSecret(plain, cfg.TOTPKey); err == nil {
				database.DB.Model(&models.User{}).Where("id = ?", u.ID).Update("totp_secret", enc)
				moved++
			}
			break
		}
	}
	if moved > 0 {
		log.Printf("[Keamanan] %d rahasia authenticator dienkripsi ulang dengan TOTP_SECRET_KEY", moved)
	}
}
