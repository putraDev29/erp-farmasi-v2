package middleware

import (
	"net/http"
	"strings"
	"time"

	"farmasi/backend/config"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// FileCookie: cookie HttpOnly berisi token sesi, hanya terkirim ke jalur /uploads.
// Dipakai supaya <img src>, tautan dokumen, dan tampilan PDF di browser tetap bisa memuat berkas
// tanpa menaruh token di URL.
const FileCookie = "erp_file"

var fileCookiePaths = []string{"/uploads", "/api/v1/uploads"}

func isSecureRequest(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

// setFileCookie dipasang oleh AuthMiddleware pada permintaan web yang sah (sesi lama pun ikut terpasang).
func setFileCookie(c *gin.Context, token string, claims *utils.JWTClaim) {
	if claims.Client == "mobile" {
		return
	}
	if cur, err := c.Cookie(FileCookie); err == nil && cur == token {
		return
	}
	maxAge := 0
	if claims.ExpiresAt != nil {
		maxAge = int(time.Until(claims.ExpiresAt.Time).Seconds())
	}
	if maxAge <= 0 {
		return
	}
	for _, p := range fileCookiePaths {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: FileCookie, Value: token, Path: p, MaxAge: maxAge,
			HttpOnly: true, Secure: isSecureRequest(c), SameSite: http.SameSiteLaxMode,
		})
	}
}

// UploadAuth: berkas di /uploads hanya untuk sesi login yang masih aktif
// (header Authorization untuk aplikasi HP, cookie erp_file untuk browser).
func UploadAuth(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ""
		if h := c.GetHeader("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		} else if ck, err := c.Cookie(FileCookie); err == nil {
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
