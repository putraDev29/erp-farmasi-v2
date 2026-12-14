package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Retur untuk aplikasi HP gudang: daftar ringkas + notifikasi.
// Gudang hanya memeriksa fisik (centang item → Verifikasi / Tidak Sesuai); semua isian tetap oleh Admin.

type gudangReturnItem struct {
	Name      string     `json:"name"`
	Code      string     `json:"code"`
	Qty       float64    `json:"qty"`
	Unit      string     `json:"unit"`
	Weight    float64    `json:"unit_weight"` // gram per satuan
	Batch     string     `json:"batch"`
	Expired   *time.Time `json:"expired_date"`
	Condition string     `json:"condition"`
	Reason    string     `json:"reason"`
}

type gudangReturnRow struct {
	ID             uuid.UUID          `json:"id"`
	Kind           string             `json:"kind"` // SALES (dari pelanggan) | PURCHASE (ke supplier)
	ReturnNo       string             `json:"return_no"`
	Date           time.Time          `json:"date"`
	Partner        string             `json:"partner"`
	DeliveryMethod string             `json:"delivery_method"`
	Status         string             `json:"status"`
	Reason         string             `json:"reason"`
	WarehouseNotes string             `json:"warehouse_notes"`
	VerifiedAt     *time.Time         `json:"verified_at"`
	VerifiedBy     string             `json:"verified_by"`
	Items          []gudangReturnItem `json:"items"`
}

// GET /warehouse/returns?kind=SALES|PURCHASE&days=30
// Retur DRAFT (menunggu cek gudang) selalu tampil; selebihnya dibatasi periode.
func (h *SalesHandler) GetGudangReturns(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)
	rows := []gudangReturnRow{}
	if c.DefaultQuery("kind", "SALES") == "PURCHASE" {
		var list []models.PurchaseReturn
		database.DB.Scopes(branchScope(c, "purchase_returns.branch_id")).
			Where("company_id = ? AND status NOT IN ('CANCELLED') AND (status = 'DRAFT' OR date >= ?)", companyID, since).
			Preload("Supplier").Preload("WarehouseVerifier").Preload("Items.Product").Preload("Items.Unit").
			Order("date DESC").Limit(200).Find(&list)
		for _, r := range list {
			row := gudangReturnRow{ID: r.ID, Kind: "PURCHASE", ReturnNo: r.ReturnNo, Date: r.Date, DeliveryMethod: r.DeliveryMethod,
				Status: r.Status, Reason: r.Reason, WarehouseNotes: r.WarehouseNotes, VerifiedAt: r.WarehouseVerifiedAt, Items: []gudangReturnItem{}}
			if r.Supplier != nil {
				row.Partner = r.Supplier.Name
			}
			if r.WarehouseVerifier != nil {
				row.VerifiedBy = r.WarehouseVerifier.FullName
			}
			for _, it := range r.Items {
				gi := gudangReturnItem{Qty: it.Qty, Weight: it.UnitWeight, Batch: it.BatchNumber, Expired: it.ExpiredDate, Condition: it.ItemCondition, Reason: it.Reason}
				if it.Product != nil {
					gi.Name, gi.Code = it.Product.Name, it.Product.Code
				}
				if it.Unit != nil {
					gi.Unit = it.Unit.Name
				}
				row.Items = append(row.Items, gi)
			}
			rows = append(rows, row)
		}
	} else {
		var list []models.SalesReturn
		database.DB.Scopes(branchScope(c, "sales_returns.branch_id")).
			Where("company_id = ? AND (status = 'DRAFT' OR date >= ?)", companyID, since).
			Preload("Customer").Preload("WarehouseVerifier").Preload("Items.Product").Preload("Items.Unit").
			Order("date DESC").Limit(200).Find(&list)
		for _, r := range list {
			row := gudangReturnRow{ID: r.ID, Kind: "SALES", ReturnNo: r.ReturnNo, Date: r.Date, DeliveryMethod: r.DeliveryMethod,
				Status: r.Status, Reason: r.Reason, WarehouseNotes: r.WarehouseNotes, VerifiedAt: r.WarehouseVerifiedAt, Items: []gudangReturnItem{}}
			if r.Customer != nil {
				row.Partner = r.Customer.Name
			}
			if r.WarehouseVerifier != nil {
				row.VerifiedBy = r.WarehouseVerifier.FullName
			}
			for _, it := range r.Items {
				gi := gudangReturnItem{Qty: it.Qty, Weight: it.UnitWeight, Batch: it.BatchNumber, Expired: it.ExpiredDate, Condition: it.Condition, Reason: it.Reason}
				if it.Product != nil {
					gi.Name, gi.Code = it.Product.Name, it.Product.Code
				}
				if it.Unit != nil {
					gi.Unit = it.Unit.Name
				}
				row.Items = append(row.Items, gi)
			}
			rows = append(rows, row)
		}
	}
	utils.SendSuccess(c, "Retur gudang", rows)
}

type returnNotif struct {
	CompanyID uuid.UUID
	ReturnNo  string
	Partner   string
	ItemCount int
	Verifier  string
	Notes     string
}

func loadReturnNotif(kind string, id uuid.UUID) returnNotif {
	var n returnNotif
	if kind == "PURCHASE" {
		database.DB.Raw(`SELECT r.company_id, r.return_no, COALESCE(s.name,'') AS partner,
				(SELECT COUNT(*) FROM purchase_return_items i WHERE i.purchase_return_id = r.id AND i.deleted_at IS NULL) AS item_count,
				COALESCE(u.full_name, u.username, '') AS verifier, COALESCE(r.warehouse_notes,'') AS notes
			FROM purchase_returns r LEFT JOIN suppliers s ON s.id = r.supplier_id LEFT JOIN users u ON u.id = r.warehouse_verified_by
			WHERE r.id = ?`, id).Scan(&n)
	} else {
		database.DB.Raw(`SELECT r.company_id, r.return_no, COALESCE(c.name,'') AS partner,
				(SELECT COUNT(*) FROM sales_return_items i WHERE i.sales_return_id = r.id AND i.deleted_at IS NULL) AS item_count,
				COALESCE(u.full_name, u.username, '') AS verifier, COALESCE(r.warehouse_notes,'') AS notes
			FROM sales_returns r LEFT JOIN customers c ON c.id = r.customer_id LEFT JOIN users u ON u.id = r.warehouse_verified_by
			WHERE r.id = ?`, id).Scan(&n)
	}
	return n
}

// pushReturnToGudang: retur baru → HP gudang (WS + FCM).
func pushReturnToGudang(kind string, id uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif retur] panic: %v", r)
			}
		}()
		n := loadReturnNotif(kind, id)
		if n.ReturnNo == "" {
			return
		}
		recipients := usersWithRole(n.CompanyID, "GUDANG")
		if len(recipients) == 0 {
			return
		}
		title := "Retur dari pelanggan: cek fisik " + n.ReturnNo
		if kind == "PURCHASE" {
			title = "Retur ke supplier: siapkan & cek " + n.ReturnNo
		}
		body := fmt.Sprintf("%s • %d item. Periksa di menu Retur.", n.Partner, n.ItemCount)
		data := map[string]string{
			"type": "fulfillment", "event": "return_check", "stage": "RETURN_" + kind, "sale_id": id.String(),
			"invoice_no": n.ReturnNo, "status": "DRAFT", "title": title, "body": body, "by": "",
		}
		services.Realtime.SendToUsers(recipients, data)
		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id IN ?", recipients).Pluck("token", &tokens)
		if len(tokens) == 0 {
			return
		}
		if invalid := services.FCM.Send(tokens, services.PushMessage{Title: title, Body: body, Tag: id.String(), Data: data}); len(invalid) > 0 {
			database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
		}
	}()
}

// pushReturnWeb: gudang selesai cek retur → notif web ERP.
func pushReturnWeb(kind string, id uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif web retur] panic: %v", r)
			}
		}()
		n := loadReturnNotif(kind, id)
		if n.ReturnNo == "" {
			return
		}
		href, label := "/sales/returns", "Retur penjualan"
		if kind == "PURCHASE" {
			href, label = "/purchasing/returns", "Retur pembelian"
		}
		level, title := "success", label+" sudah dicek gudang"
		if len(n.Notes) >= 12 && n.Notes[:12] == "TIDAK SESUAI" {
			level, title = "warning", label+" TIDAK SESUAI (gudang)"
		}
		body := fmt.Sprintf("%s • %s • %d item dicek %s. Menunggu persetujuan Admin.", n.ReturnNo, n.Partner, n.ItemCount, n.Verifier)
		if n.Notes != "" {
			body += " Catatan: " + n.Notes
		}
		services.Realtime.SendToCompanyWeb(n.CompanyID, map[string]string{
			"type": "fulfillment_web", "kind": "return", "href": href, "event": "return_verified", "level": level,
			"sale_id": id.String(), "invoice_no": n.ReturnNo, "title": title, "body": body, "at": time.Now().Format(time.RFC3339),
		})
	}()
}

var _ = http.StatusOK
