package handlers

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type unitAuditIssue struct {
	ProductID uuid.UUID `json:"product_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	IssueType string    `json:"issue_type"`
	Severity  string    `json:"severity"` // ERROR | WARNING
	Detail    string    `json:"detail"`
}

// GetUnitConversionAudit scans active products and unit conversions for misconfigurations.
// GET /api/v1/products/unit-audit
func (h *MasterHandler) GetUnitConversionAudit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	var products []models.Product
	if err := database.DB.
		Select("id, code, name, type, base_unit_id").
		Where("company_id = ? AND deleted_at IS NULL", companyID).
		Order("code ASC").
		Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat data item untuk audit satuan", err.Error())
		return
	}

	var units []models.Unit
	if err := database.DB.
		Select("id, code, name").
		Where("company_id = ? AND deleted_at IS NULL", companyID).
		Find(&units).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat data satuan", err.Error())
		return
	}
	unitMap := make(map[uuid.UUID]models.Unit, len(units))
	for _, u := range units {
		unitMap[u.ID] = u
	}
	unitLabel := func(id uuid.UUID) string {
		if u, ok := unitMap[id]; ok {
			if strings.TrimSpace(u.Code) != "" {
				return u.Code
			}
			return u.Name
		}
		return id.String()[:8]
	}

	productIDs := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		productIDs = append(productIDs, p.ID)
	}

	var conversions []models.UnitConversion
	if len(productIDs) > 0 {
		if err := database.DB.
			Select("id, product_id, from_unit_id, to_unit_id, multiplier").
			Where("product_id IN ? AND deleted_at IS NULL", productIDs).
			Find(&conversions).Error; err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memuat data konversi satuan", err.Error())
			return
		}
	}

	convByProduct := make(map[uuid.UUID][]models.UnitConversion, len(products))
	for _, conv := range conversions {
		convByProduct[conv.ProductID] = append(convByProduct[conv.ProductID], conv)
	}

	issues := []unitAuditIssue{}
	for _, p := range products {
		itemType := strings.ToUpper(strings.TrimSpace(p.Type))
		if p.BaseUnitID == nil {
			if itemType != "JASA" && itemType != "BIAYA" {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "NO_BASE_UNIT",
					Severity:  "ERROR",
					Detail:    "Satuan dasar belum ditentukan.",
				})
			}
		} else if _, ok := unitMap[*p.BaseUnitID]; !ok {
			issues = append(issues, unitAuditIssue{
				ProductID: p.ID,
				Code:      p.Code,
				Name:      p.Name,
				IssueType: "MISSING_BASE_UNIT_REF",
				Severity:  "ERROR",
				Detail:    fmt.Sprintf("Satuan dasar (%s) sudah dihapus atau tidak ditemukan.", p.BaseUnitID.String()[:8]),
			})
		}

		seenFrom := map[uuid.UUID]int{}
		for _, conv := range convByProduct[p.ID] {
			seenFrom[conv.FromUnitID]++

			fromMissing := false
			toMissing := false
			if _, ok := unitMap[conv.FromUnitID]; !ok {
				fromMissing = true
			}
			if _, ok := unitMap[conv.ToUnitID]; !ok {
				toMissing = true
			}
			if fromMissing || toMissing {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "MISSING_UNIT_REF",
					Severity:  "ERROR",
					Detail:    fmt.Sprintf("Referensi satuan konversi tidak valid (%s → %s).", unitLabel(conv.FromUnitID), unitLabel(conv.ToUnitID)),
				})
			}

			if conv.Multiplier <= 0 {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "INVALID_MULTIPLIER",
					Severity:  "ERROR",
					Detail:    fmt.Sprintf("Konversi %s memiliki rasio %g (harus > 0).", unitLabel(conv.FromUnitID), conv.Multiplier),
				})
				continue
			}

			if p.BaseUnitID != nil && conv.FromUnitID == *p.BaseUnitID && math.Abs(conv.Multiplier-1) > 1e-6 {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "BASE_UNIT_SELF_CONVERSION",
					Severity:  "ERROR",
					Detail:    fmt.Sprintf("Satuan dasar %s dikonversi ke dirinya sendiri dengan rasio %g (seharusnya 1).", unitLabel(conv.FromUnitID), conv.Multiplier),
				})
			} else if p.BaseUnitID != nil && conv.FromUnitID != *p.BaseUnitID && math.Abs(conv.Multiplier-1) <= 1e-6 {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "SUSPICIOUS_MULTIPLIER",
					Severity:  "WARNING",
					Detail:    fmt.Sprintf("Satuan konversi %s ≠ satuan dasar %s tetapi rasio masih 1.", unitLabel(conv.FromUnitID), unitLabel(*p.BaseUnitID)),
				})
			}
		}

		for fromID, count := range seenFrom {
			if count > 1 {
				issues = append(issues, unitAuditIssue{
					ProductID: p.ID,
					Code:      p.Code,
					Name:      p.Name,
					IssueType: "DUPLICATE_UNIT",
					Severity:  "ERROR",
					Detail:    fmt.Sprintf("Satuan konversi %s tercatat %d kali (duplikat).", unitLabel(fromID), count),
				})
			}
		}
	}

	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Severity != issues[j].Severity {
			return issues[i].Severity == "ERROR"
		}
		return issues[i].Code < issues[j].Code
	})

	errorCount := 0
	warningCount := 0
	for _, it := range issues {
		if it.Severity == "ERROR" {
			errorCount++
		} else {
			warningCount++
		}
	}

	utils.SendSuccess(c, "Audit konversi satuan selesai", gin.H{
		"total_products":    len(products),
		"total_conversions": len(conversions),
		"issue_count":       len(issues),
		"error_count":       errorCount,
		"warning_count":     warningCount,
		"issues":            issues,
	})
}

// GetMarginProfitPreview previews how many products will be affected by bulk margin update.
// GET /api/v1/products/margin-preview?margin_percent=20&update_locked=false
func (h *MasterHandler) GetMarginProfitPreview(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	marginPct, _ := strconv.ParseFloat(strings.TrimSpace(c.Query("margin_percent")), 64)
	updateLocked := strings.EqualFold(c.Query("update_locked"), "true")

	var totalProducts int64
	var affectedCount int64
	var lockedSkippedCount int64
	var zeroCostSkippedCount int64

	base := database.DB.Model(&models.Product{}).Where("company_id = ? AND deleted_at IS NULL", companyID)
	base.Count(&totalProducts)

	database.DB.Model(&models.Product{}).
		Where("company_id = ? AND deleted_at IS NULL AND purchase_price <= 0", companyID).
		Count(&zeroCostSkippedCount)

	if !updateLocked {
		database.DB.Model(&models.Product{}).
			Where("company_id = ? AND deleted_at IS NULL AND purchase_price > 0 AND lock_price_on_sale = true", companyID).
			Count(&lockedSkippedCount)
	}

	affectedQ := database.DB.Model(&models.Product{}).
		Where("company_id = ? AND deleted_at IS NULL AND purchase_price > 0", companyID)
	if !updateLocked {
		affectedQ = affectedQ.Where("lock_price_on_sale = false")
	}
	affectedQ.Count(&affectedCount)

	type sampleRow struct {
		ID                  uuid.UUID `json:"id"`
		Code                string    `json:"code"`
		Name                string    `json:"name"`
		PurchasePrice       float64   `json:"purchase_price"`
		CurrentSellingPrice float64   `json:"current_selling_price"`
		NewSellingPrice     float64   `json:"new_selling_price"`
	}

	samples := []sampleRow{}
	if marginPct > 0 {
		var prods []models.Product
		affectedQ.Select("id, code, name, purchase_price, selling_price").
			Order("code ASC").
			Limit(5).
			Find(&prods)
		for _, p := range prods {
			samples = append(samples, sampleRow{
				ID:                  p.ID,
				Code:                p.Code,
				Name:                p.Name,
				PurchasePrice:       p.PurchasePrice,
				CurrentSellingPrice: p.SellingPrice,
				NewSellingPrice:     math.Round(p.PurchasePrice * (1.0 + marginPct/100.0)),
			})
		}
	}

	utils.SendSuccess(c, "Pratinjau update margin obat", gin.H{
		"margin_percent":          marginPct,
		"total_products":          totalProducts,
		"affected_count":          affectedCount,
		"locked_skipped_count":    lockedSkippedCount,
		"zero_cost_skipped_count": zeroCostSkippedCount,
		"samples":                 samples,
	})
}
