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
	"gorm.io/gorm"
)

const maxItemWeight = 99999999 // gram, batas kolom products.weight

// productNeedsWeight: jasa dan biaya tidak punya berat.
func productNeedsWeight(p *models.Product) bool {
	switch strings.ToUpper(p.Type) {
	case "JASA", "BIAYA", "NON_INVENTORY":
		return false
	}
	return true
}

// maxActualWeight: batas wajar berat timbang (gram) = 100 ton.
const maxActualWeight = 100_000_000

// actualWeightGram mengubah berat timbang (kg, boleh kosong) ke gram.
func actualWeightGram(kg *float64) (float64, string) {
	if kg == nil {
		return 0, ""
	}
	g := *kg * 1000
	if g < 0 || g > maxActualWeight {
		return 0, "Berat timbang tidak valid"
	}
	return g, ""
}

// GET /products/weights?missing=1&search= — daftar item & berat satuan terkecil untuk diisi sekaligus.
func (h *MasterHandler) GetProductWeights(c *gin.Context) {
	q := database.DB.Table("products p").Joins("LEFT JOIN units u ON u.id = p.base_unit_id").
		Where("p.company_id = ? AND p.deleted_at IS NULL AND UPPER(p.type) NOT IN ('JASA', 'BIAYA', 'NON_INVENTORY')", c.MustGet("company_id").(uuid.UUID))
	if c.Query("missing") == "1" {
		q = q.Where("p.weight <= 0")
	}
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		q = q.Where("p.name ILIKE ? OR p.code ILIKE ?", "%"+s+"%", "%"+s+"%")
	}
	rows := []struct {
		ID     uuid.UUID `json:"id"`
		Code   string    `json:"code"`
		Name   string    `json:"name"`
		Unit   string    `json:"unit"`
		Units  string    `json:"units"` // isi satuan lain, mis. "Box = 10"
		Weight float64   `json:"weight"`
	}{}
	err := q.Select(`p.id, p.code, p.name, COALESCE(u.name, '') AS unit, p.weight,
		COALESCE((SELECT string_agg(fu.name || ' = ' || TRIM_SCALE(uc.multiplier), ', ' ORDER BY uc.multiplier) FROM unit_conversions uc
			JOIN units fu ON fu.id = uc.from_unit_id WHERE uc.product_id = p.id AND uc.deleted_at IS NULL AND uc.from_unit_id IS DISTINCT FROM p.base_unit_id), '') AS units`).
		Order("p.name, p.code").Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat berat item", err.Error())
		return
	}
	utils.SendSuccess(c, "Berat item", rows)
}

// PUT /products/weights {items: [{id, weight}]} — isi berat banyak item sekaligus (gram per satuan terkecil).
func (h *MasterHandler) SaveProductWeights(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: berat master item diisi oleh Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Items []struct {
			ID     uuid.UUID `json:"id"`
			Weight float64   `json:"weight"`
		} `json:"items"`
	}
	if c.ShouldBindJSON(&req) != nil || len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Belum ada berat yang diisi", nil)
		return
	}
	ids := make([]uuid.UUID, 0, len(req.Items))
	for _, it := range req.Items {
		if it.Weight < 0.01 || it.Weight > maxItemWeight {
			utils.SendError(c, http.StatusBadRequest, "Berat harus lebih dari 0 gram", nil)
			return
		}
		ids = append(ids, it.ID)
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		for _, it := range req.Items {
			res := tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", it.ID, companyID).Update("weight", it.Weight)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return fmt.Errorf("item tidak ditemukan")
			}
		}
		return models.FillMissingWeights(tx, ids...)
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal menyimpan berat: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("Berat %d item tersimpan", len(ids)), nil)
}

// GET /products/unit-weights?ids= — berat (gram) tiap satuan item, untuk menghitung total berat di form sebelum disimpan.
func (h *MasterHandler) GetUnitWeights(c *gin.Context) {
	var ids []uuid.UUID
	for _, s := range strings.Split(c.Query("ids"), ",") {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil {
			ids = append(ids, id)
		}
	}
	rows := []struct {
		ProductID  uuid.UUID  `json:"product_id"`
		UnitID     *uuid.UUID `json:"unit_id"` // kosong = berat satuan terkecil
		Weight     float64    `json:"weight"`
		Length     float64    `json:"length"` // cm, satuan terkecil
		Width      float64    `json:"width"`
		Height     float64    `json:"height"`
		Multiplier float64    `json:"multiplier"` // isi satuan ini
	}{}
	if len(ids) > 0 {
		companyID := c.MustGet("company_id").(uuid.UUID)
		if err := database.DB.Raw(`SELECT p.id AS product_id, NULL::uuid AS unit_id, p.weight, p.length, p.width, p.height, 1 AS multiplier FROM products p WHERE p.company_id = ? AND p.id IN ?
			UNION ALL
			SELECT p.id, uc.from_unit_id, p.weight * uc.multiplier, p.length, p.width, p.height, uc.multiplier FROM products p JOIN unit_conversions uc ON uc.product_id = p.id
			WHERE p.company_id = ? AND p.id IN ? AND uc.deleted_at IS NULL AND uc.multiplier > 0 AND uc.from_unit_id IS DISTINCT FROM p.base_unit_id`,
			companyID, ids, companyID, ids).Scan(&rows).Error; err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memuat berat item", err.Error())
			return
		}
	}
	utils.SendSuccess(c, "Berat per satuan", rows)
}
