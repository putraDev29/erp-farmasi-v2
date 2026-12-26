package handlers

import (
	"net/http"
	"sort"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// GET /products/unit-options?product_ids=a,b — pilihan satuan tiap obat (satuan dasar + konversi) beserta isi,
// harga jual, dan harga beli per satuan. Dipakai kolom Satuan di form pembelian.
func (h *MasterHandler) GetProductUnitOptions(c *gin.Context) {
	ids := []uuid.UUID{}
	for _, s := range strings.Split(c.Query("product_ids"), ",") {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil {
			ids = append(ids, id)
		}
	}
	type row struct {
		ProductID   uuid.UUID    `json:"product_id"`
		UnitOptions []unitOption `json:"unit_options"`
	}
	out := []row{}
	if len(ids) == 0 {
		utils.SendSuccess(c, "Pilihan satuan", out)
		return
	}
	var products []models.Product
	if err := database.DB.Select("id, base_unit_id, selling_price, purchase_price").
		Where("company_id = ? AND id IN ?", c.MustGet("company_id").(uuid.UUID), ids).Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat satuan", err.Error())
		return
	}
	for i := range products {
		p := &products[i]
		r := row{ProductID: p.ID}
		if p.BaseUnitID != nil {
			var bu models.Unit
			if database.DB.Select("id, name").First(&bu, "id = ?", *p.BaseUnitID).Error == nil {
				r.UnitOptions = append(r.UnitOptions, unitOption{UnitID: bu.ID.String(), Name: bu.Name, Multiplier: 1, SellingPrice: p.SellingPrice, PurchasePrice: p.PurchasePrice})
			}
		}
		var conv []models.UnitConversion
		database.DB.Where("product_id = ? AND multiplier > 0", p.ID).Find(&conv)
		for _, u := range conv {
			var un models.Unit
			if database.DB.Select("id, name").First(&un, "id = ?", u.FromUnitID).Error != nil {
				continue
			}
			r.UnitOptions = append(r.UnitOptions, unitOption{UnitID: un.ID.String(), Name: un.Name,
				Multiplier: ffUnitMultiplier(database.DB, p.ID, u.FromUnitID), SellingPrice: u.SellingPrice, PurchasePrice: u.PurchasePrice})
		}
		sort.SliceStable(r.UnitOptions, func(a, b int) bool { return r.UnitOptions[a].Multiplier < r.UnitOptions[b].Multiplier })
		out = append(out, r)
	}
	utils.SendSuccess(c, "Pilihan satuan", out)
}
