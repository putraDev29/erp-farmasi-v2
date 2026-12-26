package middleware

import (
	"net/http"
	"strings"

	"farmasi/backend/config"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func AuthMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Aplikasi HP & sesi web lama: header Authorization. Web ERP: cookie HttpOnly erp_session.
		rawToken, viaCookie := "", false
		if authHeader := c.GetHeader("Authorization"); authHeader != "" {
			parts := strings.Split(authHeader, " ")
			if len(parts) != 2 || parts[0] != "Bearer" {
				utils.SendError(c, http.StatusUnauthorized, "Invalid token format (Bearer <token>)", nil)
				c.Abort()
				return
			}
			rawToken = parts[1]
		} else if ck, cerr := c.Cookie(SessionCookie); cerr == nil && ck != "" {
			rawToken, viaCookie = ck, true
		}
		if rawToken == "" {
			utils.SendError(c, http.StatusUnauthorized, "Authorization token is required", nil)
			c.Abort()
			return
		}
		// Cookie dikirim otomatis oleh browser, jadi permintaan ubah-data harus dari web ERP sendiri (anti-CSRF).
		if viaCookie {
			switch c.Request.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				if !sameOriginRequest(c) {
					utils.SendError(c, http.StatusForbidden, "Permintaan ditolak: asal permintaan tidak dikenali", nil)
					c.Abort()
					return
				}
			}
		}

		claims, err := utils.ValidateToken(rawToken, cfg.JWTSecret)
		if err != nil {
			utils.SendError(c, http.StatusUnauthorized, "Token is expired or invalid", err.Error())
			c.Abort()
			return
		}

		// Token verifikasi (langkah authenticator) tidak boleh dipakai sebagai token akses.
		// Token tanpa sesi (dibuat sebelum fitur sesi login) wajib login ulang.
		if claims.Purpose != "" || claims.SessionID == "" {
			utils.SendError(c, http.StatusUnauthorized, "Sesi login tidak berlaku. Silakan login ulang.", nil)
			c.Abort()
			return
		}
		sid, err := uuid.Parse(claims.SessionID)
		if err != nil || !SessionActive(sid) {
			utils.SendError(c, http.StatusUnauthorized, "Sesi Anda sudah diakhiri. Silakan login ulang.", nil)
			c.Abort()
			return
		}

		// Peran lapangan tidak boleh memakai web, termasuk sesi web yang sudah terlanjur aktif
		if claims.Client != "mobile" && AppOnlyRoles(claims.Roles) {
			utils.SendError(c, http.StatusUnauthorized, AppOnlyMessage, nil)
			c.Abort()
			return
		}

		// Inject into gin context
		c.Set("session_id", sid)
		c.Set("client", claims.Client)
		c.Set("user_id", claims.UserID)
		c.Set("company_id", claims.CompanyID)
		c.Set("branch_id", claims.BranchID)
		c.Set("username", claims.Username)
		c.Set("email", claims.Email)
		c.Set("roles", claims.Roles)
		if !viaCookie {
			migrateSessionCookie(c, rawToken, claims)
		}

		c.Next()
	}
}

const AppOnlyMessage = "Akun ini hanya bisa dipakai di aplikasi HP."

var appOnlyRoles = map[string]bool{"SALES": true, "SOPIR": true}

// AppOnlyRoles: true bila SEMUA peran pengguna adalah peran aplikasi HP. Punya peran lain → boleh web.
func AppOnlyRoles(roles []string) bool {
	for _, r := range roles {
		if !appOnlyRoles[strings.ToUpper(strings.TrimSpace(r))] {
			return false
		}
	}
	return len(roles) > 0
}

func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRolesVal, exists := c.Get("roles")
		if !exists {
			utils.SendError(c, http.StatusForbidden, "Akses ditolak: peran tidak ditemukan", nil)
			c.Abort()
			return
		}

		userRoles, ok := userRolesVal.([]string)
		if !ok {
			utils.SendError(c, http.StatusForbidden, "Akses ditolak: format peran salah", nil)
			c.Abort()
			return
		}

		for _, ur := range userRoles {
			if ur == "SuperAdmin" {
				c.Next()
				return
			}
			for _, ar := range allowedRoles {
				if ur == ar {
					c.Next()
					return
				}
			}
		}

		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Anda tidak memiliki wewenang untuk aksi ini", nil)
		c.Abort()
	}
}
