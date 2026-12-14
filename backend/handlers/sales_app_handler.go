package handlers

// Endpoint aplikasi HP Sales lapangan: cari pelanggan & obat, buat SO (lewat POST /sales/orders,
// sumber SALES_APP), dan pantau status pesanan sampai dikirim.

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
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

// salesRepOfUser: master Sales yang terhubung ke akun login (opsional).
func salesRepOfUser(companyID, userID uuid.UUID) *uuid.UUID {
	// Dibaca lewat model: Raw().Scan(&uuid.UUID) selalu menghasilkan UUID kosong.
	var rep models.SalesRepresentative
	if err := database.DB.Select("id").Where("company_id = ? AND user_id = ?", companyID, userID).Limit(1).Find(&rep).Error; err != nil || rep.ID == uuid.Nil {
		return nil
	}
	return &rep.ID
}

// salesOwnOrders: akun Sales hanya boleh mengubah / menghapus pesanan buatannya sendiri (melihat: lihat sales_scope.go).
func salesOwnOrders(c *gin.Context) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if isUserSales(c) {
			return db.Where("created_by = ?", c.MustGet("user_id").(uuid.UUID))
		}
		return db
	}
}

// pushSalesOrderWeb: pesanan baru dari HP Sales → pop-up & lonceng di web ERP.
func pushSalesOrderWeb(orderID uuid.UUID) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif web SO sales] panic: %v", r)
			}
		}()
		var so models.SalesOrder
		if err := database.DB.Preload("Customer").Preload("SalesRep").Preload("User").Preload("Items").First(&so, "id = ?", orderID).Error; err != nil {
			return
		}
		sales, customer := "Sales", "-"
		if so.SalesRep != nil {
			sales = so.SalesRep.Name
		} else if so.User != nil {
			sales = so.User.FullName
		}
		if so.Customer != nil {
			customer = so.Customer.Name
		}
		services.Realtime.SendToCompanyWeb(so.CompanyID, map[string]string{
			"type": "fulfillment_web", "kind": "sales_order", "href": "/sales/orders", "event": "sales_order_new", "level": "info",
			"sale_id": so.ID.String(), "invoice_no": so.OrderNo, "title": "Pesanan baru dari Sales " + sales,
			"body": fmt.Sprintf("%s • %s • %d obat • %s. Menunggu diproses Admin.", so.OrderNo, customer, len(so.Items), formatRp(so.TotalAmount)),
			"at":   time.Now().Format(time.RFC3339),
		})
	}()
}

// GET /sales-app/form — nama sales yang terhubung ke akun (pilihan lain memakai /warehouses & /sp-types).
func (h *SalesHandler) SalesAppForm(c *gin.Context) {
	s := newSalesScope(c.MustGet("company_id").(uuid.UUID), c.MustGet("user_id").(uuid.UUID), true)
	out := gin.H{"sales_code": "", "sales_name": "", "level": "", "has_team": s.hasTeam}
	if s.rep != nil {
		out["sales_code"], out["sales_name"], out["level"] = s.rep.Code, s.rep.Name, normSalesLevel(s.rep.Level)
	}
	utils.SendSuccess(c, "Data form pesanan", out)
}

// GET /sales-app/customers?search=
func (h *SalesHandler) SalesAppCustomers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := strings.TrimSpace(c.Query("search"))
	type row struct {
		ID            uuid.UUID `json:"id"`
		Code          string    `json:"code"`
		Name          string    `json:"name"`
		Address       string    `json:"address"`
		City          string    `json:"city"`
		Phone         string    `json:"phone"`
		PharmacyType  string    `json:"pharmacy_type"`
		ApjName       string    `json:"apj_name"`
		ApjSipaNo     string    `json:"apj_sipa_no"`
		CreditLimit   float64   `json:"credit_limit"`
		Outstanding   float64   `json:"outstanding"`
		UnshippedNota int       `json:"unshipped_nota"`
	}
	q := `SELECT c.id, c.code, c.name, COALESCE(c.address, '') AS address, COALESCE(c.city, '') AS city, COALESCE(c.phone, '') AS phone,
			COALESCE(c.pharmacy_type, '') AS pharmacy_type, c.credit_limit,
			COALESCE(c.apj_name, '') AS apj_name, COALESCE(c.apjs_ip_a_number, '') AS apj_sipa_no,
			COALESCE((SELECT SUM(s.remaining_amount) FROM sales s WHERE s.customer_id = c.id AND s.deleted_at IS NULL AND s.status <> 'CANCELLED'), 0) AS outstanding,
			(SELECT COUNT(*) FROM sales s WHERE s.customer_id = c.id AND s.deleted_at IS NULL AND COALESCE(s.fulfillment_status, '') <> ''
				AND s.status NOT IN ('DIKIRIM', 'SELESAI', 'DITERIMA', 'CANCELLED')) AS unshipped_nota
		FROM customers c WHERE c.company_id = ? AND c.deleted_at IS NULL AND c.is_active = true`
	args := []interface{}{companyID}
	if s := queryScope(c); s != nil {
		q += " AND ?"
		args = append(args, s.customer("c"))
	}
	if search != "" {
		q += " AND (c.name ILIKE ? OR c.code ILIKE ? OR c.city ILIKE ?)"
		args = append(args, "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	q += " ORDER BY c.name LIMIT 50"
	var rows []row
	database.DB.Raw(q, args...).Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Pelanggan", rows)
}

// GET /sales-app/products?search=&warehouse_id=&drug_class= — harga jual & stok siap jual (stok - dipesan) di gudang terpilih.
// min_price: batas harga dari pengaturan (HPP / margin minimum); di bawahnya aplikasi memberi peringatan seperti form web.
func (h *SalesHandler) SalesAppProducts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := strings.TrimSpace(c.Query("search"))
	type row struct {
		ID        uuid.UUID `json:"id"`
		Code      string    `json:"code"`
		Name      string    `json:"name"`
		UnitID    uuid.UUID `json:"unit_id"`
		UnitName  string    `json:"unit_name"`
		Price     float64   `json:"price"`
		Stock     float64   `json:"stock"`
		Category  string    `json:"category"`
		DrugClass string    `json:"drug_class"`
		Brand     string    `json:"brand"`
		Rack      string    `json:"rack"`
		MinPrice  float64   `json:"min_price"`
		Weight    float64   `json:"weight"` // gram per satuan terkecil
	}
	setting := func(key string) string {
		var v string
		database.DB.Raw(`SELECT value FROM settings WHERE company_id = ? AND "group" = 'GENERAL' AND key = ? AND deleted_at IS NULL LIMIT 1`, companyID, key).Scan(&v)
		return v
	}
	minFactor := 0.0
	if setting("confirm_price_below_hpp") == "true" {
		minFactor = 1
	}
	if m, err := strconv.ParseFloat(setting("min_profit_percent"), 64); err == nil && m > 0 {
		minFactor = 1 + m/100
	}
	whStock, whHeld, whExp := "", "", ""
	args := []interface{}{minFactor}
	if wh, err := uuid.Parse(c.Query("warehouse_id")); err == nil {
		whStock, whHeld, whExp = " AND sb.warehouse_id = ?", " AND hs.warehouse_id = ?", " AND xb.warehouse_id = ?"
		args = append(args, wh, wh, wh)
	}
	args = append(args, companyID)
	q := `SELECT p.id, p.code, p.name, p.base_unit_id AS unit_id, COALESCE(u.name, 'Pcs') AS unit_name, p.selling_price AS price, p.weight,
			COALESCE(b.name, '') AS brand, COALESCE(p.rack, '') AS rack, ROUND(p.purchase_price * ?::numeric, 2) AS min_price,
			GREATEST(0, COALESCE((SELECT SUM(sb.qty - sb.reserved_qty) FROM stock_balances sb WHERE sb.product_id = p.id` + whStock + `), 0)
			- ` + services.HeldStockSQL("p.id", whHeld) + ` - ` + services.ExpiredStockSQL("p.id", whExp) + `) AS stock,
			COALESCE(cat.name, '') AS category, COALESCE(p.drug_classification, '') AS drug_class
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands b ON b.id = p.brand_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active = true AND p.base_unit_id IS NOT NULL
			AND COALESCE(p.distribution_channel, 'ALL') <> 'APOTEK_ONLY'`
	if dc := strings.ToUpper(strings.TrimSpace(c.Query("drug_class"))); dc != "" {
		q += " AND UPPER(p.drug_classification) = ?"
		args = append(args, dc)
	}
	if search != "" {
		q += " AND (p.name ILIKE ? OR p.code ILIKE ? OR p.barcode = ?)"
		args = append(args, "%"+search+"%", "%"+search+"%", search)
	}
	q += " ORDER BY p.name LIMIT 60"
	var rows []row
	if err := database.DB.Raw(q, args...).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat obat", err.Error())
		return
	}
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Obat", rows)
}

type salesAppOrder struct {
	ID                uuid.UUID  `json:"id"`
	OrderNo           string     `json:"order_no"`
	Date              time.Time  `json:"date"`
	CustomerName      string     `json:"customer_name"`
	TotalAmount       float64    `json:"total_amount"`
	ItemCount         int        `json:"item_count"`
	Status            string     `json:"status"`
	Notes             string     `json:"notes"`
	InvoiceNo         string     `json:"invoice_no"`
	FulfillmentStatus string     `json:"fulfillment_status"`
	SaleStatus        string     `json:"sale_status"`
	PickerName        string     `json:"picker_name"`
	CheckerName       string     `json:"checker_name"`
	ShippedAt         *time.Time `json:"shipped_at"`
	ReceivedDate      *time.Time `json:"received_date"`
	Courier           string     `json:"courier"`
	Stage             string     `json:"stage"`       // SO_MASUK, DIPROSES, PICKING, PENGECEKAN, SIAP_KIRIM, DIKIRIM, SELESAI, BATAL
	StageLabel        string     `json:"stage_label"` // teks untuk ditampilkan
	Source            string     `json:"source"`      // SALES_APP = dari HP, SALES_WEB = dari web ERP
	SalesName         string     `json:"sales_name"`
	CanEdit           bool       `json:"can_edit"` // pesanan sendiri yang belum diproses Admin
}

// canEditSQL: pesanan buatan akun ini, belum jadi faktur & belum diproses (aturan sama dengan salesOrderLockMsg).
const canEditSQL = `(so.created_by = ? AND UPPER(so.status) NOT IN ('APPROVED', 'DIKIRIM', 'DITERIMA', 'SELESAI', 'COMPLETED')
			AND NOT EXISTS (SELECT 1 FROM sales sl WHERE sl.sales_order_id = so.id AND sl.deleted_at IS NULL AND sl.status NOT IN ('CANCELLED', 'BATAL'))) AS can_edit`

func salesAppStage(o *salesAppOrder) {
	switch {
	case strings.EqualFold(o.Status, "BATAL") || strings.EqualFold(o.Status, "CANCELLED"):
		o.Stage, o.StageLabel = "BATAL", "Dibatalkan"
	case o.ReceivedDate != nil || o.SaleStatus == "SELESAI":
		o.Stage, o.StageLabel = "SELESAI", "Diterima pelanggan"
	case o.SaleStatus == "DIKIRIM":
		o.Stage, o.StageLabel = "DIKIRIM", "Dalam pengiriman"
	case o.FulfillmentStatus == ffReady:
		o.Stage, o.StageLabel = "SIAP_KIRIM", "Siap kirim"
	case o.FulfillmentStatus == ffWaitChk || o.FulfillmentStatus == ffChecking || o.FulfillmentStatus == ffWaitPrint:
		o.Stage, o.StageLabel = "PENGECEKAN", "Pengecekan barang"
	case o.FulfillmentStatus == ffPicking || o.FulfillmentStatus == ffRevise:
		o.Stage, o.StageLabel = "PICKING", "Barang sedang diambil"
	case o.FulfillmentStatus == ffWaitPick || o.InvoiceNo != "":
		o.Stage, o.StageLabel = "DIPROSES", "Diproses Admin, menunggu picker"
	default:
		o.Stage, o.StageLabel = "SO_MASUK", "SO masuk, menunggu Admin"
	}
}

// GET /sales-app/orders?scope=me — pesanan sales ini (SPV / Manager: termasuk timnya).
func (h *SalesHandler) SalesAppOrders(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	scope := queryScope(c)
	if scope == nil { // akun non-sales: hanya pesanan buatannya
		scope = newSalesScope(companyID, userID, false)
	}
	var rows []salesAppOrder
	database.DB.Raw(`SELECT so.id, so.order_no, so.date, COALESCE(cu.name, '') AS customer_name, so.total_amount, so.status, COALESCE(so.notes, '') AS notes,
			(SELECT COUNT(*) FROM sales_order_items i WHERE i.sales_order_id = so.id AND i.deleted_at IS NULL) AS item_count,
			COALESCE(s.invoice_no, '') AS invoice_no, COALESCE(s.fulfillment_status, '') AS fulfillment_status, COALESCE(s.status, '') AS sale_status,
			COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name, s.warehouse_shipped_at AS shipped_at,
			s.received_date, COALESCE(s.delivery_courier, '') AS courier, COALESCE(so.source, '') AS source,
			COALESCE((SELECT r.name FROM sales_representatives r WHERE r.id = so.sales_rep_id), (SELECT u.full_name FROM users u WHERE u.id = so.created_by), '') AS sales_name, `+canEditSQL+`
		FROM sales_orders so LEFT JOIN customers cu ON cu.id = so.customer_id
		LEFT JOIN sales s ON s.id = so.sale_invoice_id AND s.deleted_at IS NULL
		WHERE so.company_id = ? AND ? AND so.deleted_at IS NULL AND so.date > NOW() - INTERVAL '90 days'
		ORDER BY so.created_at DESC LIMIT 200`, userID, companyID, scope.order("so")).Scan(&rows)
	for i := range rows {
		salesAppStage(&rows[i])
	}
	if rows == nil {
		rows = []salesAppOrder{}
	}
	utils.SendSuccess(c, "Pesanan saya", rows)
}

// GET /sales-app/orders/:id — detail pesanan + item.
func (h *SalesHandler) SalesAppOrderDetail(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	scope := salesScopeOf(c)
	if scope == nil {
		scope = newSalesScope(companyID, userID, false)
	}
	var so models.SalesOrder
	if err := database.DB.Preload("Customer").Preload("Items.Product").Preload("Items.Unit").
		Where("id = ? AND company_id = ?", id, companyID).Where(scope.order("sales_orders")).First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan tidak ditemukan", nil)
		return
	}
	var o salesAppOrder
	database.DB.Raw(`SELECT so.id, so.order_no, so.date, COALESCE((SELECT cu.name FROM customers cu WHERE cu.id = so.customer_id), '') AS customer_name, so.total_amount, so.status, COALESCE(s.invoice_no, '') AS invoice_no,
			COALESCE(s.fulfillment_status, '') AS fulfillment_status, COALESCE(s.status, '') AS sale_status,
			COALESCE(s.picker_name, '') AS picker_name, COALESCE(s.checker_name, '') AS checker_name, s.warehouse_shipped_at AS shipped_at,
			s.received_date, COALESCE(s.delivery_courier, '') AS courier, COALESCE(so.source, '') AS source,
			COALESCE((SELECT r.name FROM sales_representatives r WHERE r.id = so.sales_rep_id), (SELECT u.full_name FROM users u WHERE u.id = so.created_by), '') AS sales_name, `+canEditSQL+`
		FROM sales_orders so LEFT JOIN sales s ON s.id = so.sale_invoice_id AND s.deleted_at IS NULL WHERE so.id = ?`, userID, id).Scan(&o)
	salesAppStage(&o)
	var cancels []models.SaleItemCancel
	if so.SaleInvoiceID != nil {
		database.DB.Where("sale_id = ?", *so.SaleInvoiceID).Order("created_at").Find(&cancels)
	}
	utils.SendSuccess(c, "Detail pesanan", gin.H{"order": so, "progress": o, "cancellations": cancels})
}
