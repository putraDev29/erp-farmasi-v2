package handlers

// Aturan resep di kasir & faktur eceran (unit Apotek maupun PBF): wajib resep hanya untuk obat yang ditandai
// "Wajib Resep" di master item (antibiotik, dll.), narkotika, dan psikotropika. Dua golongan terakhir hanya lewat menu Resep Dokter.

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

const docResep = "RESEP" // document_type berkas resep (sales_order, sale, prescription)

// needsRx: obat keras (label merah), boleh dijual eceran bila resepnya dilampirkan.
func needsRx(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))
	return class == "OBAT_KERAS" || class == "KERAS"
}

// strictRxClasses: tidak dijual di kasir maupun aplikasi, hanya lewat menu Resep Dokter.
var strictRxClasses = []string{"NARKOTIKA", "PSIKOTROPIKA", "PREKURSOR", "OOT", "OBAT_KHUSUS_RS"}

func isStrictRx(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))
	for _, s := range strictRxClasses {
		if s == class {
			return true
		}
	}
	return false
}

// kasirBlocked: golongan yang tidak dijual di kasir, hanya lewat menu Resep Dokter.
func kasirBlocked(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))
	return class == "NARKOTIKA" || class == "PSIKOTROPIKA"
}

// mustHaveRx: penjualan eceran obat ini harus disertai resep.
func mustHaveRx(p *models.Product) bool {
	return p.RequiresPrescription || kasirBlocked(p.DrugClassification)
}

func isApotekCompany(tx *gorm.DB, companyID uuid.UUID) bool {
	var bt string
	tx.Raw("SELECT business_type FROM companies WHERE id = ?", companyID).Scan(&bt)
	return strings.EqualFold(bt, "APOTEK")
}

// hasResep: ada berkas resep pada salah satu dokumen.
func hasResep(tx *gorm.DB, companyID uuid.UUID, ids ...uuid.UUID) bool {
	var n int64
	tx.Model(&models.DocumentAttachment{}).Where("company_id = ? AND document_type = ? AND entity_id IN ?", companyID, docResep, ids).Count(&n)
	return n > 0
}

// checkRetailRx memeriksa penjualan langsung. pos = kasir / eceran; selain itu hanya faktur apotek ke pelanggan umum.
// docIDs: dokumen yang boleh memuat resepnya. Hasil kosong = boleh dijual.
func checkRetailRx(tx *gorm.DB, companyID, customerID uuid.UUID, pos bool, items []CheckoutItem, docIDs ...uuid.UUID) string {
	if !pos {
		var facility bool
		tx.Raw("SELECT COALESCE(is_pharmacy_facility, false) FROM customers WHERE id = ?", customerID).Scan(&facility)
		if facility { // sarana farmasi memakai Surat Pesanan, bukan resep
			return ""
		}
	}
	rx := ""
	for _, it := range items {
		var p models.Product
		if tx.Select("id, name, drug_classification, requires_prescription, is_sold_in_pharmacy, distribution_channel").First(&p, it.ProductID).Error != nil {
			continue
		}
		if pos && (!p.IsSoldInPharmacy || p.DistributionChannel == "PBF_ONLY") {
			return fmt.Sprintf("Obat '%s' tidak dijual eceran di kasir.", p.Name)
		}
		if kasirBlocked(p.DrugClassification) {
			return fmt.Sprintf("Obat '%s' tergolong %s dan tidak boleh dijual eceran. Gunakan menu Resep Dokter di unit Apotek.", p.Name, p.DrugClassification)
		}
		if mustHaveRx(&p) && rx == "" {
			rx = p.Name
		}
	}
	if rx == "" {
		return ""
	}
	if !hasResep(tx, companyID, docIDs...) {
		return fmt.Sprintf("Obat '%s' wajib resep. Unggah foto atau PDF resep dokter dulu.", rx)
	}
	return ""
}

type customerBranch struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Address string    `json:"address"`
	Phone   string    `json:"phone"`
}

// customerBranches: cabang apotek aktif yang punya gudang aktif.
func customerBranches(companyID uuid.UUID) ([]customerBranch, error) {
	rows := []customerBranch{}
	err := database.DB.Raw(`SELECT b.id, b.name, COALESCE(b.address, '') AS address, COALESCE(b.phone, '') AS phone FROM branches b
		WHERE b.company_id = ? AND b.deleted_at IS NULL AND b.is_active = true
			AND EXISTS (SELECT 1 FROM warehouses w WHERE w.branch_id = b.id AND w.deleted_at IS NULL AND w.is_active = true)
		ORDER BY b.is_head_office DESC, b.name`, companyID).Scan(&rows).Error
	return rows, err
}

// GET /customer-app/branches — pilihan cabang apotek untuk pelanggan umum; kosong untuk pelanggan PBF.
func (h *SalesHandler) CustomerAppBranches(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if !isApotekCompany(database.DB, companyID) {
		utils.SendSuccess(c, "Cabang apotek", []customerBranch{})
		return
	}
	rows, err := customerBranches(companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat cabang apotek", err.Error())
		return
	}
	utils.SendSuccess(c, "Cabang apotek", rows)
}

// orderWarehouse: gudang pengirim pesanan aplikasi. Pelanggan umum (apotek) wajib memilih cabang.
func orderWarehouse(companyID uuid.UUID, retail bool, branchID string) (*models.Warehouse, string) {
	if !retail {
		if wh := marketplaceWarehouse(companyID, nil); wh != nil {
			return wh, ""
		}
		return nil, "Gudang belum diatur. Hubungi Admin."
	}
	id, err := uuid.Parse(branchID)
	if err != nil {
		return nil, "Pilih cabang apotek dulu"
	}
	rows, _ := customerBranches(companyID)
	for _, b := range rows {
		if b.ID == id {
			if wh := marketplaceWarehouse(companyID, &id); wh != nil {
				return wh, ""
			}
		}
	}
	return nil, "Cabang apotek ini sedang tidak melayani pesanan. Pilih cabang lain."
}
