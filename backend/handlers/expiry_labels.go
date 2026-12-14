package handlers

import (
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type expiryLabelRow struct {
	ProductCode   string     `json:"product_code"`
	ProductName   string     `json:"product_name"`
	UnitName      string     `json:"unit_name"`
	BatchNumber   string     `json:"batch_number"`
	ExpiredDate   *time.Time `json:"expired_date"`
	ExpiryBarcode string     `json:"expiry_barcode"`
	Qty           float64    `json:"qty"`
}

// GET /inventory/expiry-labels?source=PURCHASE|ITEM_IN&id=<uuid>
// Data label barcode ED untuk ditempel di setiap kemasan setelah barang diverifikasi Admin.
// Jumlah label bawaan = qty diterima (dalam satuan transaksi, mis. per Box).
func (h *InventoryHandler) GetExpiryLabels(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Query("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID dokumen tidak valid", nil)
		return
	}
	var rows []expiryLabelRow
	var docNo string
	switch strings.ToUpper(c.Query("source")) {
	case "PURCHASE":
		var p struct {
			InvoiceNo          string
			IsVerified         bool
			VerificationStatus string
		}
		database.DB.Raw("SELECT invoice_no, is_verified, verification_status FROM purchases WHERE id = ? AND company_id = ? AND deleted_at IS NULL", id, companyID).Scan(&p)
		if p.InvoiceNo == "" {
			utils.SendError(c, http.StatusNotFound, "Faktur pembelian tidak ditemukan", nil)
			return
		}
		if !p.IsVerified && p.VerificationStatus != "APPROVED" {
			utils.SendError(c, http.StatusBadRequest, "Label ED baru bisa dicetak setelah faktur diverifikasi Admin (batch & ED sudah final)", nil)
			return
		}
		docNo = p.InvoiceNo
		database.DB.Raw(`SELECT pr.code AS product_code, pr.name AS product_name, COALESCE(u.name, '') AS unit_name,
				pi.batch_number, pi.expired_date, COALESCE(pi.expiry_barcode, '') AS expiry_barcode, pi.qty
			FROM purchase_items pi
			JOIN products pr ON pr.id = pi.product_id
			LEFT JOIN units u ON u.id = pi.unit_id
			WHERE pi.purchase_id = ? AND pi.deleted_at IS NULL
			ORDER BY pr.name`, id).Scan(&rows)
	case "ITEM_IN":
		var e struct {
			DocNo  string
			Status string
		}
		database.DB.Raw("SELECT doc_no, status FROM item_entries WHERE id = ? AND company_id = ? AND deleted_at IS NULL", id, companyID).Scan(&e)
		if e.DocNo == "" {
			utils.SendError(c, http.StatusNotFound, "Barang masuk tidak ditemukan", nil)
			return
		}
		if e.Status == "MENUNGGU_VERIFIKASI" {
			utils.SendError(c, http.StatusBadRequest, "Label ED baru bisa dicetak setelah barang masuk diverifikasi Admin", nil)
			return
		}
		docNo = e.DocNo
		database.DB.Raw(`SELECT pr.code AS product_code, pr.name AS product_name, COALESCE(NULLIF(it.unit_name, ''), u.name, '') AS unit_name,
				it.batch_number, it.expired_date, '' AS expiry_barcode, it.qty
			FROM item_entry_items it
			JOIN products pr ON pr.id = it.product_id
			LEFT JOIN units u ON u.id = it.unit_id
			WHERE it.item_entry_id = ? AND it.deleted_at IS NULL
			ORDER BY pr.name`, id).Scan(&rows)
	default:
		utils.SendError(c, http.StatusBadRequest, "Sumber label tidak dikenali (PURCHASE / ITEM_IN)", nil)
		return
	}

	// Label selalu dicetak dalam bentuk pendek YYMMDDBATCH; baris tanpa batch/ED tidak bisa dibuatkan label
	out := make([]expiryLabelRow, 0, len(rows))
	for _, r := range rows {
		if r.ExpiredDate != nil && strings.TrimSpace(r.BatchNumber) != "" {
			r.ExpiryBarcode = services.BuildExpiryBarcode(r.BatchNumber, *r.ExpiredDate)
		}
		if r.ExpiryBarcode != "" {
			out = append(out, r)
		}
	}
	utils.SendSuccess(c, "Data label ED", gin.H{"doc_no": docNo, "rows": out})
}

// productsByLabel: barang yang punya batch & ED sesuai isi label ED (bisa lebih dari satu barang).
func productsByLabel(db *gorm.DB, companyID uuid.UUID, batch, ed string) []models.Product {
	var out []models.Product
	db.Preload("BaseUnit").Where(`company_id = ? AND id IN (SELECT product_id FROM product_batches
		WHERE company_id = ? AND REGEXP_REPLACE(UPPER(batch_number), '[^A-Z0-9.-]', '', 'g') = ?
		AND (TO_CHAR(expired_date, 'YYMMDD') = ? OR RIGHT(expiry_barcode, 7) = ? OR expiry_barcode = ?))`, companyID, companyID, batch, ed, "/"+ed, ed+batch).Order("name").Find(&out)
	return out
}

// GET /inventory/stock-card/by-label?label=YYMMDDBATCH — barang pemilik label ED yang discan di Kartu Stok.
func (h *InventoryHandler) GetProductsByLabel(c *gin.Context) {
	_, batch, ed, ok := services.ParseExpiryBarcode(c.Query("label"))
	if !ok {
		utils.SendError(c, http.StatusBadRequest, "Label ED tidak dikenali", nil)
		return
	}
	utils.SendSuccess(c, "Barang sesuai label ED", productsByLabel(database.DB, c.MustGet("company_id").(uuid.UUID), batch, ed))
}
