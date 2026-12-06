package handlers

import (
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Pemisahan data per cabang.
//
// User biasa: hanya melihat data cabangnya sendiri (branch_id di token).
// Owner: melihat cabang aktif, atau semua cabang unit aktif bila mengirim header
// "X-Branch-View: all" (pilihan "Semua Cabang" di header aplikasi).
// Transaksi baru selalu dicatat ke cabang aktif.

const ctxViewBranchIDs = "view_branch_ids"

func wantsAllBranches(c *gin.Context) bool {
	return strings.EqualFold(c.GetHeader("X-Branch-View"), "all") || strings.EqualFold(c.Query("branch_view"), "all")
}

// viewBranchIDs: cabang yang datanya ditampilkan pada request ini (selalu milik unit usaha aktif).
func viewBranchIDs(c *gin.Context) []uuid.UUID {
	if v, ok := c.Get(ctxViewBranchIDs); ok {
		if ids, ok := v.([]uuid.UUID); ok {
			return ids
		}
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	ids := []uuid.UUID{branchID}

	if wantsAllBranches(c) && isOwnerCtx(c) {
		var all []uuid.UUID
		database.DB.Model(&models.Branch{}).Where("company_id = ?", companyID).Pluck("id", &all)
		if len(all) > 0 {
			ids = all
		}
	}
	c.Set(ctxViewBranchIDs, ids)
	return ids
}

// isOwnerCtx: user yang login adalah Owner (boleh melihat semua unit & cabang).
func isOwnerCtx(c *gin.Context) bool {
	if v, ok := c.Get("is_owner"); ok {
		return v.(bool)
	}
	owner := false
	if uid, ok := c.Get("user_id"); ok {
		var user models.User
		if database.DB.Select("id", "is_owner").First(&user, "id = ?", uid).Error == nil {
			owner = user.IsOwner
		}
	}
	c.Set("is_owner", owner)
	return owner
}

// branchScope: GORM scope "kolom branch_id IN cabang yang dilihat".
// column contoh: "sales.branch_id" atau "branch_id".
func branchScope(c *gin.Context, column string) func(*gorm.DB) *gorm.DB {
	ids := viewBranchIDs(c)
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(column+" IN ?", ids)
	}
}

// viewWarehouseIDs: subquery id gudang milik cabang yang dilihat.
func viewWarehouseIDs(c *gin.Context) *gorm.DB {
	return database.DB.Model(&models.Warehouse{}).Select("id").Where("branch_id IN ?", viewBranchIDs(c))
}

// warehouseScope: GORM scope "kolom warehouse_id IN gudang cabang yang dilihat".
func warehouseScope(c *gin.Context, column string) func(*gorm.DB) *gorm.DB {
	sub := viewWarehouseIDs(c)
	return func(db *gorm.DB) *gorm.DB {
		return db.Where(column+" IN (?)", sub)
	}
}

// inViewBranches: cabang termasuk cabang yang sedang dibuka user.
func inViewBranches(c *gin.Context, branchID uuid.UUID) bool {
	for _, id := range viewBranchIDs(c) {
		if id == branchID {
			return true
		}
	}
	return false
}
