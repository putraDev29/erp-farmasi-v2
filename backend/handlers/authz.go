package handlers

import (
	"net/http"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Hak akses untuk aksi sensitif (kelola user, peran, unit usaha, pengaturan sistem).
// Admin sistem = Owner, peran SuperAdmin, atau peran ADMINISTRATOR.
// Memberi / mengubah peran SuperAdmin atau ADMINISTRATOR hanya boleh oleh SuperAdmin / Owner.

var privilegedRoles = map[string]bool{"SUPERADMIN": true, "ADMINISTRATOR": true}

func ctxRoles(c *gin.Context) []string {
	if v, ok := c.Get("roles"); ok {
		if r, ok := v.([]string); ok {
			return r
		}
	}
	return nil
}

func hasRole(c *gin.Context, name string) bool {
	for _, r := range ctxRoles(c) {
		if strings.EqualFold(r, name) {
			return true
		}
	}
	return false
}

// isSuperOrOwner: SuperAdmin atau Owner.
func isSuperOrOwner(c *gin.Context) bool {
	return hasRole(c, "SuperAdmin") || isOwnerCtx(c)
}

// isSystemAdmin: SuperAdmin, ADMINISTRATOR, atau Owner.
func isSystemAdmin(c *gin.Context) bool {
	return isSuperOrOwner(c) || hasRole(c, "ADMINISTRATOR")
}

// RequireSystemAdmin: middleware untuk rute kelola user/peran/unit/pengaturan.
func RequireSystemAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !isSystemAdmin(c) {
			utils.SendError(c, http.StatusForbidden, "Akses ditolak: hanya Administrator yang dapat melakukan aksi ini", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

// rolesArePrivileged: true bila salah satu ID peran adalah SuperAdmin / ADMINISTRATOR.
func rolesArePrivileged(ids []string) bool {
	var parsed []uuid.UUID
	for _, s := range ids {
		if id, err := uuid.Parse(s); err == nil {
			parsed = append(parsed, id)
		}
	}
	if len(parsed) == 0 {
		return false
	}
	var names []string
	database.DB.Model(&models.Role{}).Where("id IN ?", parsed).Pluck("name", &names)
	for _, n := range names {
		if privilegedRoles[strings.ToUpper(n)] {
			return true
		}
	}
	return false
}

// userIsPrivileged: user target memegang peran SuperAdmin / ADMINISTRATOR atau Owner.
func userIsPrivileged(userID uuid.UUID) bool {
	var n int64
	database.DB.Raw(`SELECT COUNT(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ? AND UPPER(r.name) IN ('SUPERADMIN','ADMINISTRATOR')`, userID).Scan(&n)
	if n > 0 {
		return true
	}
	var u models.User
	return database.DB.Select("id", "is_owner").First(&u, "id = ?", userID).Error == nil && u.IsOwner
}

// roleIsPrivileged: peran SuperAdmin / ADMINISTRATOR / peran sistem.
func roleIsPrivileged(roleID uuid.UUID) bool {
	var r models.Role
	if database.DB.First(&r, "id = ?", roleID).Error != nil {
		return false
	}
	return r.IsSystem || privilegedRoles[strings.ToUpper(r.Name)]
}
