package middleware

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// SessionCookie: cookie HttpOnly berisi token sesi untuk browser (web ERP). Token tidak lagi
// disimpan di localStorage, jadi tidak bisa dicuri lewat skrip (XSS). Aplikasi HP tetap memakai
// header Authorization.
const SessionCookie = "erp_session"

func isSecureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

// SetSessionCookie memasang cookie sesi (umur = sisa umur token).
func SetSessionCookie(c *gin.Context, token string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	if token == "" || maxAge <= 0 {
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: isSecureRequest(c), SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie menghapus cookie sesi (keluar).
func ClearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: SessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isSecureRequest(c), SameSite: http.SameSiteLaxMode,
	})
}

// migrateSessionCookie: sesi web lama (token di localStorage, dikirim lewat header) otomatis
// dipindah ke cookie pada permintaan berikutnya, tanpa login ulang.
func migrateSessionCookie(c *gin.Context, token string, claims *utils.JWTClaim) {
	if claims.Client == "mobile" || claims.ExpiresAt == nil {
		return
	}
	if cur, err := c.Cookie(SessionCookie); err == nil && cur == token {
		return
	}
	SetSessionCookie(c, token, claims.ExpiresAt.Time)
}

// sameOriginRequest: untuk permintaan ubah-data berbasis cookie, Origin wajib dari web ERP sendiri
// (host sama dengan server) atau alamat yang terdaftar di CORS_ALLOWED_ORIGINS. Menolak CSRF lintas situs.
func sameOriginRequest(c *gin.Context) bool {
	origin := c.GetHeader("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	return strings.EqualFold(u.Host, host) || (OriginAllowed(origin) && origin != "")
}

// UploadAuth: berkas di /uploads hanya untuk sesi login yang masih aktif
// (header Authorization untuk aplikasi HP, cookie erp_session untuk browser).
func UploadAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ""
		if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		} else if ck, err := c.Cookie(SessionCookie); err == nil {
			token = ck
		}
		if token != "" {
			if claims, err := utils.ValidateToken(token, cfg.JWTSecret); err == nil && claims.Purpose == "" && claims.SessionID != "" {
				if sid, err := uuid.Parse(claims.SessionID); err == nil && SessionActive(sid) {
					c.Header("Cache-Control", "private, max-age=300")
					c.Next()
					return
				}
			}
		}
		c.Header("Cache-Control", "no-store")
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "message": "Login diperlukan untuk membuka berkas ini"})
	}
}
