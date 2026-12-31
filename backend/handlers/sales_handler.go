package handlers

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SalesHandler struct{}

func NewSalesHandler() *SalesHandler {
	return &SalesHandler{}
}

func getUserRoles(c *gin.Context) []string {
	rolesVal, exists := c.Get("roles")
	if !exists {
		return nil
	}
	roles, ok := rolesVal.([]string)
	if !ok {
		return nil
	}
	return roles
}

func isUserGudang(c *gin.Context) bool {
	username, _ := c.Get("username")
	if uStr, ok := username.(string); ok && strings.ToLower(uStr) == "gudang" {
		return true
	}
	roles := getUserRoles(c)
	for _, r := range roles {
		up := strings.ToUpper(r)
		if strings.Contains(up, "GUDANG") || strings.Contains(up, "PICKER") {
			return true
		}
	}
	return false
}

// ==========================================
// 1. SALES ORDERS (SO)
// ==========================================

func (h *SalesHandler) GetSalesOrders(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Scopes(branchScope(c, "sales_orders.branch_id")).Where("sales_orders.company_id = ?", companyID)
	if s := queryScope(c); s != nil {
		query = query.Where(s.order("sales_orders"))
	}

	if search := c.Query("search"); search != "" {
		query = query.Joins("LEFT JOIN customers ON customers.id = sales_orders.customer_id").
			Where("sales_orders.order_no ILIKE ? OR customers.name ILIKE ? OR customers.code ILIKE ? OR sales_orders.notes ILIKE ? OR sales_orders.customer_sp_number ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if status := c.Query("status"); status != "" && status != "Semua" {
		query = query.Where("sales_orders.status = ?", status)
	}

	if orderType := c.Query("type"); orderType != "" && orderType != "all" && orderType != "Semua" {
		query = query.Where("sales_orders.type = ?", strings.ToUpper(orderType))
	}

	if source := c.Query("source"); source != "" && source != "all" && source != "Semua" {
		query = query.Where("sales_orders.source IN ?", strings.Split(strings.ToUpper(source), ","))
	}

	if processStatus := c.Query("process_status"); processStatus != "" && processStatus != "Semua" {
		if processStatus == "PROCESSED" {
			query = query.Where("sales_orders.sale_invoice_id IS NOT NULL OR sales_orders.process_status ILIKE '%faktur%'")
		} else if processStatus == "UNPROCESSED" {
			query = query.Where("sales_orders.sale_invoice_id IS NULL AND (sales_orders.process_status NOT ILIKE '%faktur%' OR sales_orders.process_status IS NULL)")
		} else {
			query = query.Where("sales_orders.process_status = ?", processStatus)
		}
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		query = query.Where("sales_orders.warehouse_id = ?", warehouseID)
	}

	if customerID := c.Query("customer_id"); customerID != "" && customerID != "all" {
		query = query.Where("sales_orders.customer_id = ?", customerID)
	}

	if hasDebt := c.Query("has_debt"); hasDebt == "true" {
		query = query.Where("sales_orders.remaining_amount > 0")
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("sales_orders.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("sales_orders.date <= ?", inclusiveEndDate(endDate))
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	switch strings.ToLower(sortBy) {
	case "no_transaksi", "order_no", "code", "kode":
		query = query.Order("sales_orders.order_no " + sortDir)
	case "pelanggan", "customer", "name", "nama":
		query = query.Order("(SELECT cs.name FROM customers cs WHERE cs.id = sales_orders.customer_id) " + sortDir)
	case "total":
		query = query.Order("sales_orders.total_amount " + sortDir)
	case "created_at", "waktu_input", "terbaru":
		query = query.Order("sales_orders.created_at " + sortDir)
	default:
		query = query.Order("sales_orders.created_at " + sortDir + ", sales_orders.date " + sortDir)
	}

	var sos []models.SalesOrder
	if err := query.Preload("Warehouse").
		Preload("Customer").
		Preload("SalesRep").
		Preload("User").
		Preload("User.Roles").
		Preload("Modifier").
		Preload("Modifier.Roles").
		Preload("AdminApprover").
		Preload("WarehouseShipper").
		Preload("Sale").
		Preload("Items.Product").
		Preload("Items.Unit").
		Find(&sos).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar pesanan penjualan", err.Error())
		return
	}

	for i := range sos {
		fillOrderStage(&sos[i])
	}
	utils.SendSuccess(c, "Daftar pesanan penjualan (SO)", sos)
}

func (h *SalesHandler) GetSalesOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder // batas data akun sales: SalesDataGuard
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Warehouse").
		Preload("Customer").
		Preload("SalesRep").
		Preload("User").
		Preload("AdminApprover").
		Preload("WarehouseShipper").
		Preload("Sale").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.WarehouseID != nil {
		own := uuid.Nil
		if so.SaleInvoiceID != nil {
			own = *so.SaleInvoiceID
		}
		for i := range so.Items {
			attachStock(so.Items[i].Product, *so.WarehouseID, own)
		}
	}
	utils.SendSuccess(c, "Detail pesanan penjualan", so)
}

func (h *SalesHandler) CreateSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak memiliki wewenang untuk membuat pesanan penjualan (Sales Order). Proses ini dilakukan oleh Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		ID                  string       `json:"id"` // ID draf dari form web: dokumen SP sudah diunggah ke ID ini sebelum disimpan
		WarehouseID         *uuid.UUID   `json:"warehouse_id"`
		CustomerID          *uuid.UUID   `json:"customer_id"`
		SalesRepID          *uuid.UUID   `json:"sales_rep_id"`
		Date                *time.Time   `json:"date"`
		ExpectedDate        *time.Time   `json:"expected_date"`
		Status              string       `json:"status"`
		Type                string       `json:"type"`
		Source              string       `json:"source"`
		MarketplaceStore    string       `json:"marketplace_store"`
		MarketplaceOrderNo  string       `json:"marketplace_order_no"`
		Notes               string       `json:"notes"`
		TaxPercent          float64      `json:"tax_percent"`
		TaxInclude          bool         `json:"tax_include"`
		Discount            float64      `json:"discount"`
		DiscountPercent     float64      `json:"discount_percent"`
		NotaDiscountPercent float64      `json:"nota_discount_percent"`
		ShippingFee         float64      `json:"shipping_fee"`
		PaidAmount          float64      `json:"paid_amount"` // DP / Uang Muka
		CashAccountID       *uuid.UUID   `json:"cash_account_id"`
		CustomerSPNumber    string       `json:"customer_sp_number"`
		CustomerSPDate      *time.Time   `json:"customer_sp_date"`
		DeliveryDate        *time.Time   `json:"delivery_date"`
		DeliveryMethod      string       `json:"delivery_method"`
		CustomerSPType      string       `json:"customer_sp_type"`
		PBFOriginInvoiceNo  string       `json:"pbf_origin_invoice_no"`
		ComputerName        string       `json:"computer_name"`
		MergeOrderIDs       *[]uuid.UUID `json:"merge_order_ids"` // gabung pengiriman; kosong (tidak dikirim) = tidak diubah
		Items               []struct {
			ProductID   uuid.UUID  `json:"product_id" binding:"required"`
			UnitID      uuid.UUID  `json:"unit_id" binding:"required"`
			Qty         float64    `json:"qty" binding:"required"`
			UnitPrice   float64    `json:"unit_price" binding:"required"`
			Discount    float64    `json:"discount"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
		} `json:"items" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pesanan penjualan tidak valid", err.Error())
		return
	}

	if isUserSales(c) {
		req.PaidAmount = 0 // DP hanya dicatat Admin / kasir
	}
	if req.CustomerID != nil && denyCustomerScope(c, *req.CustomerID) {
		return
	}

	tx := database.DB.Begin()

	soNo, err := services.GenerateDocNumber(tx, companyID, "SO")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor SO", err.Error())
		return
	}

	var subtotal float64
	for _, it := range req.Items {
		subtotal += (it.Qty * it.UnitPrice) - it.Discount
	}

	taxAmount, taxAddOn := salesTax(subtotal-req.Discount, req.TaxPercent, req.TaxInclude)
	totalAmount := subtotal - req.Discount + taxAddOn + req.ShippingFee
	remainingAmount := math.Max(0, totalAmount-req.PaidAmount)

	// Kontrol CDOB PBF: izin sarana, golongan obat, SP khusus, plafon kredit
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		lines := make([]saleLine, 0, len(req.Items))
		for _, it := range req.Items {
			lines = append(lines, saleLine{ProductID: it.ProductID, Qty: it.Qty, UnitPrice: it.UnitPrice, Discount: it.Discount})
		}
		if msg := checkPBFSale(tx, companyID, *req.CustomerID, lines, req.CustomerSPType, req.CustomerSPNumber, remainingAmount, nil); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
	}

	orderDate := time.Now()
	if req.Date != nil {
		orderDate = *req.Date
	}
	status := "PENDING"
	if req.Status != "" && req.Status != "Select..." {
		status = req.Status
	}

	orderType := "BACKOFFICE"
	if req.Type != "" {
		orderType = strings.ToUpper(req.Type)
	} else if strings.ToUpper(req.Source) == "MARKETPLACE" || strings.ToUpper(req.Source) == "MOBILE" {
		orderType = "MARKETPLACE"
	}

	orderSource := "BACKOFFICE"
	if req.Source != "" {
		orderSource = strings.ToUpper(req.Source)
	} else if orderType == "MARKETPLACE" {
		orderSource = "MOBILE"
	}

	// Akun Sales: SO selalu masuk sebagai "SO Masuk" menunggu Admin. SALES_APP = dari HP, SALES_WEB = dari web ERP.
	if isUserSales(c) {
		if orderSource == "SALES_APP" {
			req.MarketplaceStore = "Aplikasi Sales"
		} else {
			orderSource = "SALES_WEB"
			req.MarketplaceStore = "Sales (Web ERP)"
		}
		orderType, status = "BACKOFFICE", "PENDING"
		req.SalesRepID = salesRepOfUser(companyID, userID)
	}

	mpStore := req.MarketplaceStore
	if mpStore == "" && (orderType == "MARKETPLACE" || orderSource == "MOBILE" || orderSource == "MARKETPLACE") {
		mpStore = "Mobile App Apotek"
	}

	mpOrderNo := req.MarketplaceOrderNo
	if mpOrderNo == "" && req.CustomerSPNumber != "" {
		mpOrderNo = req.CustomerSPNumber
	}

	whID := req.WarehouseID
	if whID == nil || *whID == uuid.Nil {
		var defaultWh models.Warehouse
		if err := tx.Where("branch_id = ?", branchID).Order("created_at").First(&defaultWh).Error; err == nil {
			whID = &defaultWh.ID
		}
	}

	var paymentStatus string
	if req.PaidAmount >= totalAmount {
		paymentStatus = "PAID"
		remainingAmount = 0
	} else if req.PaidAmount > 0 {
		paymentStatus = "PARTIAL"
	} else {
		paymentStatus = "TEMPO"
		remainingAmount = totalAmount
	}

	spNumber := req.CustomerSPNumber
	if spNumber == "" {
		if spNo, err := services.GenerateDocNumber(tx, companyID, "SP"); err == nil && spNo != "" {
			spNumber = spNo
		} else {
			spNumber = fmt.Sprintf("SP/%s", strings.TrimPrefix(soNo, "SO/"))
		}
	}
	spDate := req.CustomerSPDate
	if spDate == nil {
		nowDate := time.Now()
		spDate = &nowDate
	}
	spType := req.CustomerSPType
	if spType == "" {
		spType = "REGULER"
	}

	var soCustID uuid.UUID
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		soCustID = *req.CustomerID
	} else {
		var defCust models.Customer
		if err := tx.Where("company_id = ? AND (code = '01' OR code = 'PL0015' OR LOWER(name) LIKE '%cash%' OR LOWER(name) LIKE '%umum%')", companyID).First(&defCust).Error; err == nil && defCust.ID != uuid.Nil {
			soCustID = defCust.ID
		} else {
			defCust = models.Customer{
				CompanyID:    companyID,
				Code:         "PL0015",
				Name:         "CASH / UMUM",
				PharmacyType: "UMUM",
			}
			tx.Create(&defCust)
			soCustID = defCust.ID
		}
	}

	soDeliveryMethod := "DIKIRIM"
	if strings.ToUpper(req.DeliveryMethod) == "DIAMBIL" {
		soDeliveryMethod = "DIAMBIL"
	}

	so := models.SalesOrder{
		CompanyID:      companyID,
		BranchID:       branchID,
		WarehouseID:    whID,
		CustomerID:     soCustID,
		SalesRepID:     req.SalesRepID,
		OrderNo:        soNo,
		Date:           orderDate,
		ExpectedDate:   req.ExpectedDate,
		DeliveryMethod: soDeliveryMethod,
		DeliveryDate: func() *time.Time {
			if req.DeliveryDate != nil {
				return req.DeliveryDate
			}
			return req.CustomerSPDate
		}(),
		Status:              status,
		ProcessStatus:       "Belum Proses",
		PaymentStatus:       paymentStatus,
		DPAmount:            req.PaidAmount,
		CashAccountID:       req.CashAccountID,
		Subtotal:            subtotal,
		TaxPercent:          req.TaxPercent,
		TaxInclude:          req.TaxInclude,
		TaxAmount:           taxAmount,
		Discount:            req.Discount,
		DiscountPercent:     req.DiscountPercent,
		NotaDiscountPercent: req.NotaDiscountPercent,
		ShippingFee:         req.ShippingFee,
		TotalAmount:         totalAmount,
		PaidAmount:          req.PaidAmount,
		RemainingAmount:     remainingAmount,
		Notes:               req.Notes,
		Type:                orderType,
		Source:              orderSource,
		MarketplaceStore:    mpStore,
		MarketplaceOrderNo:  mpOrderNo,
		CustomerSPNumber:    spNumber,
		CustomerSPDate:      spDate,
		CustomerSPType:      spType,
		PBFOriginInvoiceNo:  req.PBFOriginInvoiceNo,
		ComputerName:        getComputerName(c, req.ComputerName),
		CreatedBy:           userID,
	}

	if draftID, errID := uuid.Parse(req.ID); errID == nil {
		so.ID = draftID
	}

	if req.MergeOrderIDs != nil {
		merge, errMerge := mergeOrderIDsValue(tx, companyID, soCustID, so.ID, *req.MergeOrderIDs)
		if errMerge != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, errMerge.Error(), nil)
			return
		}
		so.MergeOrderIDs = merge
	}

	if err := tx.Create(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat SO", err.Error())
		return
	}

	for _, it := range req.Items {
		item := models.SalesOrderItem{
			SalesOrderID: so.ID,
			ProductID:    it.ProductID,
			UnitID:       it.UnitID,
			Qty:          it.Qty,
			DeliveredQty: 0,
			UnitPrice:    it.UnitPrice,
			Discount:     it.Discount,
			TotalAmount:  (it.Qty * it.UnitPrice) - it.Discount,
			BatchNumber:  it.BatchNumber,
			ExpiredDate:  it.ExpiredDate,
		}
		if errItem := tx.Create(&item).Error; errItem != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan item pesanan", errItem.Error())
			return
		}
	}
	if msg, errStock := checkOrderStockTx(tx, &so); errStock != nil || msg != "" {
		tx.Rollback()
		if errStock != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errStock.Error())
		} else {
			utils.SendError(c, http.StatusBadRequest, msg, nil)
		}
		return
	}

	// If customer paid a DP (Uang Muka) on Sales Order, create double-entry journal for DP
	if req.PaidAmount > 0 {
		cashAccountCode := "1-1110" // Default Kas
		if req.CashAccountID != nil {
			var acc models.Account
			if errAcc := tx.First(&acc, *req.CashAccountID).Error; errAcc == nil && acc.Code != "" {
				cashAccountCode = acc.Code
			}
		}

		journalEntries := []services.JournalEntryParam{
			{
				AccountCode: cashAccountCode,
				Debit:       req.PaidAmount,
				Credit:      0,
				Description: fmt.Sprintf("Penerimaan DP Pesanan Penjualan %s", so.OrderNo),
			},
			{
				AccountCode: "2-1200", // Uang Muka Penjualan / DP Pelanggan
				Debit:       0,
				Credit:      req.PaidAmount,
				Description: fmt.Sprintf("Uang Muka Penjualan SO %s", so.OrderNo),
			},
		}

		_, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    branchID,
			Date:        orderDate,
			RefType:     "SALES_ORDER_DP",
			RefNo:       so.OrderNo,
			Description: fmt.Sprintf("DP Pesanan Penjualan %s", so.OrderNo),
			CreatedBy:   userID,
			Entries:     journalEntries,
		})
		if errJ != nil {
			log.Printf("[SalesOrder] Warning: Journal DP creation error: %v", errJ)
		}

		var cashAcc models.Account
		if errA := tx.Where("company_id = ? AND code = ?", companyID, cashAccountCode).First(&cashAcc).Error; errA == nil {
			custName := "Pelanggan"
			var c models.Customer
			if errC := tx.First(&c, soCustID).Error; errC == nil && c.Name != "" {
				custName = c.Name
			}
			trx := models.CashTransaction{
				CompanyID:   companyID,
				BranchID:    branchID,
				AccountID:   cashAcc.ID,
				Date:        orderDate,
				Type:        "IN",
				Amount:      req.PaidAmount,
				TrxNo:       so.OrderNo,
				Description: fmt.Sprintf("Penerimaan DP Pesanan Penjualan %s (%s)", so.OrderNo, custName),
				CreatedBy:   userID,
			}
			_ = tx.Create(&trx).Error
		}
	}

	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan SO", err.Error())
		return
	}
	if so.Source == "SALES_APP" {
		pushSalesOrderWeb(so.ID)
	}
	utils.SendCreated(c, "Pesanan Penjualan (SO) berhasil dibuat", so)
}

// salesOrderLockMsg: SO yang sudah diproses / punya faktur tidak boleh diubah & dihapus lagi; prosesnya pindah ke menu Penjualan.
// SO batal tidak terkunci: boleh diisi item baru lalu diproses lagi dari awal (faktur lamanya aktif kembali saat diproses).
// Kosong = masih boleh diubah.
func salesOrderLockMsg(db *gorm.DB, so *models.SalesOrder) string {
	var inv string
	db.Raw("SELECT invoice_no FROM sales WHERE sales_order_id = ? AND deleted_at IS NULL AND status NOT IN ('CANCELLED', 'BATAL') ORDER BY created_at LIMIT 1", so.ID).Scan(&inv)
	if inv != "" {
		return "Pesanan " + so.OrderNo + " sudah menjadi faktur " + inv + " dan terkunci. Lanjutkan di menu Penjualan."
	}
	switch strings.ToUpper(so.Status) {
	case "APPROVED", "DIKIRIM", "DITERIMA", "SELESAI", "COMPLETED":
		return "Pesanan " + so.OrderNo + " sudah diproses (" + so.Status + ") dan terkunci."
	}
	return ""
}

func (h *SalesHandler) UpdateSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak memiliki wewenang untuk mengubah data pesanan penjualan. Silakan hubungi Admin.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Scopes(salesOwnOrders(c)).Where("id = ? AND company_id = ?", id, companyID).First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if msg := salesOrderLockMsg(database.DB, &so); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	var req struct {
		WarehouseID         *uuid.UUID   `json:"warehouse_id"`
		CustomerID          uuid.UUID    `json:"customer_id"`
		SalesRepID          *uuid.UUID   `json:"sales_rep_id"`
		ExpectedDate        *time.Time   `json:"expected_date"`
		Notes               string       `json:"notes"`
		Status              string       `json:"status"`
		ProcessStatus       string       `json:"process_status"`
		TaxPercent          float64      `json:"tax_percent"`
		TaxInclude          bool         `json:"tax_include"`
		Discount            float64      `json:"discount"`
		DiscountPercent     float64      `json:"discount_percent"`
		NotaDiscountPercent float64      `json:"nota_discount_percent"`
		ShippingFee         float64      `json:"shipping_fee"`
		PaidAmount          float64      `json:"paid_amount"`
		CustomerSPNumber    string       `json:"customer_sp_number"`
		CustomerSPDate      *time.Time   `json:"customer_sp_date"`
		DeliveryDate        *time.Time   `json:"delivery_date"`
		DeliveryMethod      string       `json:"delivery_method"`
		CustomerSPType      string       `json:"customer_sp_type"`
		PBFOriginInvoiceNo  string       `json:"pbf_origin_invoice_no"`
		ComputerName        string       `json:"computer_name"`
		MergeOrderIDs       *[]uuid.UUID `json:"merge_order_ids"` // gabung pengiriman; kosong (tidak dikirim) = tidak diubah
		Items               []struct {
			ProductID   uuid.UUID  `json:"product_id" binding:"required"`
			UnitID      uuid.UUID  `json:"unit_id" binding:"required"`
			Qty         float64    `json:"qty" binding:"required"`
			UnitPrice   float64    `json:"unit_price" binding:"required"`
			Discount    float64    `json:"discount"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data update tidak valid", err.Error())
		return
	}

	if isUserSales(c) { // Sales tidak mengubah status, DP, dan nama sales
		req.Status, req.ProcessStatus = "", ""
		req.PaidAmount, req.SalesRepID = so.PaidAmount, so.SalesRepID
	}
	if req.CustomerID != so.CustomerID && denyCustomerScope(c, req.CustomerID) {
		return
	}

	reopen := isCancelledStatus(so.Status)
	oldCustomerID, oldRemaining := so.CustomerID, so.RemainingAmount
	if reopen {
		if len(req.Items) == 0 {
			utils.SendError(c, http.StatusBadRequest, "Pesanan "+so.OrderNo+" sudah dibatalkan. Isi item baru untuk mengaktifkannya kembali.", nil)
			return
		}
		if so.PaidAmount > 0 && req.CustomerID != uuid.Nil && req.CustomerID != so.CustomerID {
			utils.SendError(c, http.StatusBadRequest, "Pesanan ini sudah menerima DP, pelanggan tidak bisa diganti.", nil)
			return
		}
		req.Status, req.ProcessStatus, req.PaidAmount = "PENDING", "Belum Proses", so.PaidAmount
	}

	tx := database.DB.Begin()

	if req.WarehouseID != nil {
		so.WarehouseID = req.WarehouseID
	}
	custChanged := req.CustomerID != uuid.Nil && req.CustomerID != so.CustomerID
	if custChanged {
		so.CustomerID = req.CustomerID
	}
	if req.SalesRepID != nil {
		so.SalesRepID = req.SalesRepID
	}
	so.SalesRepID = models.SalesForDoc(database.DB, so.CustomerID, so.SalesRepID, custChanged)
	if req.ExpectedDate != nil {
		so.ExpectedDate = req.ExpectedDate
	}
	if req.DeliveryDate != nil {
		so.DeliveryDate = req.DeliveryDate
	} else if req.CustomerSPDate != nil {
		so.DeliveryDate = req.CustomerSPDate
	}
	so.Notes = req.Notes
	if req.Status != "" && req.Status != "Select..." {
		so.Status = req.Status
	}
	if req.ProcessStatus != "" {
		so.ProcessStatus = req.ProcessStatus
	}
	if req.CustomerSPType != "" {
		so.CustomerSPType = req.CustomerSPType
	}
	if strings.ToUpper(req.DeliveryMethod) == "DIAMBIL" || strings.ToUpper(req.DeliveryMethod) == "DIKIRIM" {
		so.DeliveryMethod = strings.ToUpper(req.DeliveryMethod)
	}
	so.CustomerSPNumber = req.CustomerSPNumber
	so.CustomerSPDate = req.CustomerSPDate
	so.PBFOriginInvoiceNo = req.PBFOriginInvoiceNo
	so.TaxPercent = req.TaxPercent
	so.TaxInclude = req.TaxInclude
	so.Discount = req.Discount
	so.DiscountPercent = req.DiscountPercent
	so.NotaDiscountPercent = req.NotaDiscountPercent
	so.ShippingFee = req.ShippingFee
	so.PaidAmount = req.PaidAmount
	userIDVal := c.MustGet("user_id").(uuid.UUID)
	so.UpdatedBy = &userIDVal
	so.ComputerName = getComputerName(c, req.ComputerName)

	if req.MergeOrderIDs != nil {
		merge, errMerge := mergeOrderIDsValue(tx, companyID, so.CustomerID, so.ID, *req.MergeOrderIDs)
		if errMerge != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, errMerge.Error(), nil)
			return
		}
		so.MergeOrderIDs = merge
	} else if so.CustomerID != oldCustomerID {
		so.MergeOrderIDs = ""
	}

	if len(req.Items) > 0 {
		tx.Where("sales_order_id = ?", so.ID).Delete(&models.SalesOrderItem{})
		var subtotal float64
		for _, it := range req.Items {
			lineTot := (it.Qty * it.UnitPrice) - it.Discount
			subtotal += lineTot
			item := models.SalesOrderItem{
				SalesOrderID: so.ID,
				ProductID:    it.ProductID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				DeliveredQty: 0,
				UnitPrice:    it.UnitPrice,
				Discount:     it.Discount,
				TotalAmount:  lineTot,
				BatchNumber:  it.BatchNumber,
				ExpiredDate:  it.ExpiredDate,
			}
			tx.Create(&item)
		}
		taxAmount, taxAddOn := salesTax(subtotal-req.Discount, req.TaxPercent, req.TaxInclude)
		totalAmount := subtotal - req.Discount + taxAddOn + req.ShippingFee
		so.Subtotal = subtotal
		so.TaxAmount = taxAmount
		so.TotalAmount = totalAmount
		so.RemainingAmount = math.Max(0, totalAmount-req.PaidAmount)
	}

	if reopen {
		// Sama seperti SO baru: diperiksa ulang, lalu diproses dari awal (faktur lama aktif lagi saat diproses)
		lines := make([]saleLine, 0, len(req.Items))
		for _, it := range req.Items {
			lines = append(lines, saleLine{ProductID: it.ProductID, Qty: it.Qty, UnitPrice: it.UnitPrice, Discount: it.Discount})
		}
		if msg := checkPBFSale(tx, companyID, so.CustomerID, lines, so.CustomerSPType, so.CustomerSPNumber, so.RemainingAmount, nil); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
		so.PaymentStatus = "TEMPO"
		if so.PaidAmount >= so.TotalAmount {
			so.PaymentStatus = "PAID"
		} else if so.PaidAmount > 0 {
			so.PaymentStatus = "PARTIAL"
		}
		so.SaleInvoiceID, so.AdminApprovedAt, so.AdminApprovedBy, so.RejectReason = nil, nil, nil, ""
		so.IsPrinted, so.PrintCount, so.PrintedAt, so.PrintedBy = false, 0, nil, nil
		so.DeliveryOrderNo, so.DeliveryTrackingNo, so.DeliveryCourier = "", "", ""
		so.WarehouseShippedAt, so.WarehouseShippedBy, so.ReceivedDate, so.ReceivedBy, so.ReceivedProofURL = nil, nil, nil, "", ""
	}

	if err := tx.Save(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui SO", err.Error())
		return
	}
	if !reopen { // SO yang diaktifkan lagi sudah diperiksa di atas
		if msg := checkSalesOrderRules(tx, &so, creditIncrease(custChanged, oldRemaining, so.RemainingAmount)); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
	}
	if msg, errStock := checkOrderStockTx(tx, &so); errStock != nil || msg != "" {
		tx.Rollback()
		if errStock != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errStock.Error())
		} else {
			utils.SendError(c, http.StatusBadRequest, msg, nil)
		}
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui SO", err.Error())
		return
	}
	if reopen {
		utils.SendSuccess(c, "Pesanan "+so.OrderNo+" aktif kembali dan siap diproses", so)
		return
	}
	utils.SendSuccess(c, "Pesanan penjualan berhasil diperbarui", so)
}

// 1.1 PROSES PESANAN (Status DIPROSES)
func (h *SalesHandler) ProcessSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Pemrosesan pesanan awal dilakukan oleh Admin.", nil)
		return
	}

	if isUserSales(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: pesanan dari Sales diproses oleh Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.Status == "SELESAI" || so.Status == "COMPLETED" || so.ProcessStatus == "Selesai" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan Penjualan sudah selesai. Transaksi yang sudah selesai tidak dapat diedit.", nil)
		return
	}

	if so.Status != "PENDING" && so.Status != "DRAFT" {
		utils.SendError(c, http.StatusBadRequest, "Hanya pesanan berstatus PENDING yang dapat diproses", nil)
		return
	}

	so.Status = "DIPROSES"
	so.ProcessStatus = "Diproses (Sedang Dikemas)"
	if err := database.DB.Save(&so).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses pesanan penjualan", err.Error())
		return
	}

	utils.SendSuccess(c, "Pesanan penjualan berhasil diproses (Sedang Dikemas)", so)
}

// 1.1b VERIFIKASI DAN PERSETUJUAN PESANAN (Admin Approve & Otomatis Masuk Menu Penjualan)
func (h *SalesHandler) ApproveSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Verifikasi dan persetujuan pesanan hanya dapat dilakukan oleh Admin / Apoteker, bukan Petugas Gudang.", nil)
		return
	}

	if isUserSales(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: pesanan dari Sales diproses oleh Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.Status != "PENDING" && so.Status != "DRAFT" {
		utils.SendError(c, http.StatusBadRequest, "Hanya pesanan berstatus PENDING atau DRAFT yang dapat disetujui", nil)
		return
	}
	if so.BranchID != uuid.Nil {
		branchID = so.BranchID // faktur ikut cabang pesanan, mis. cabang apotek pilihan pelanggan
	}
	isPublic := so.Type == "MARKETPLACE" && so.Customer != nil && !so.Customer.IsPharmacyFacility

	tx := database.DB.Begin()
	// Kunci baris pesanan: cegah persetujuan ganda (klik dobel) yang menggandakan faktur penjualan
	var lockedSO models.SalesOrder
	if err := tx.Raw("SELECT id, status FROM sales_orders WHERE id = ? FOR UPDATE", so.ID).Scan(&lockedSO).Error; err != nil || (lockedSO.Status != "PENDING" && lockedSO.Status != "DRAFT") {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Hanya pesanan berstatus PENDING atau DRAFT yang dapat disetujui", nil)
		return
	}
	// Izin bisa habis dan isi bisa berubah sejak pesanan dibuat
	if msg := checkSalesOrderRules(tx, &so, 0); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if !requireSPForSpecialDrugs(c, companyID, &so) {
		tx.Rollback()
		return
	}

	now := time.Now()
	so.Status = "APPROVED"
	so.ProcessStatus = "Disetujui Admin (Siap Disiapkan Gudang)"
	so.AdminApprovedAt = &now
	so.AdminApprovedBy = &userID

	// Step 3: Masuk Menu Penjualan (Konversi Otomatis ke Transaksi Penjualan, cegah duplikasi)
	var sale models.Sale
	isAlreadyConverted := false
	reactivated := false
	if so.SaleInvoiceID != nil && *so.SaleInvoiceID != uuid.Nil {
		if errSale := tx.Where("id = ? AND company_id = ?", *so.SaleInvoiceID, companyID).First(&sale).Error; errSale == nil {
			isAlreadyConverted = true
		}
	}

	if !isAlreadyConverted {
		// SO batal yang diaktifkan lagi: faktur lamanya dipakai kembali, tidak membuat nomor baru
		oldSale, errInv := cancelledSaleOfOrderTx(tx, &so)
		var invNo string
		if errInv == nil && oldSale != nil {
			invNo, reactivated = oldSale.InvoiceNo, true
		} else if errInv == nil {
			invNo, errInv = services.GenerateDocNumber(tx, companyID, "SI")
		}
		if errInv != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor faktur penjualan", errInv.Error())
			return
		}

		targetWhID := uuid.Nil
		if so.WarehouseID != nil && *so.WarehouseID != uuid.Nil {
			targetWhID = *so.WarehouseID
		} else {
			var defaultWh models.Warehouse
			if errWh := tx.Where("branch_id = ?", branchID).First(&defaultWh).Error; errWh == nil {
				targetWhID = defaultWh.ID
			} else if errWhAny := tx.First(&defaultWh).Error; errWhAny == nil {
				targetWhID = defaultWh.ID
			}
		}

		effectivePaid := so.PaidAmount
		remainingAmount := math.Max(0, so.TotalAmount-effectivePaid)
		paymentStatus := "UNPAID"
		if remainingAmount <= 0 {
			paymentStatus = "PAID"
		} else if effectivePaid > 0 {
			paymentStatus = "PARTIAL"
		}

		dueDate := now.AddDate(0, 0, 14) // Default tempo 14 hari
		if so.ExpectedDate != nil {
			dueDate = *so.ExpectedDate
		}

		sale = models.Sale{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  targetWhID,
			CustomerID:   so.CustomerID,
			SalesOrderID: &so.ID,
			SalesRepID:   so.SalesRepID,
			InvoiceNo:    invNo,
			Date:         now,
			DueDate:      dueDate,
			Type: func() string {
				if so.Type != "" {
					return so.Type
				}
				return "BACKOFFICE"
			}(),
			Status:              "MENUNGGU_PENGIRIMAN",
			PaymentStatus:       paymentStatus,
			Subtotal:            so.Subtotal,
			TaxPercent:          so.TaxPercent,
			TaxInclude:          so.TaxInclude,
			TaxAmount:           so.TaxAmount,
			Discount:            so.Discount,
			DiscountPercent:     so.DiscountPercent,
			NotaDiscountPercent: so.NotaDiscountPercent,
			ShippingFee:         so.ShippingFee,
			TotalAmount:         so.TotalAmount,
			PaidAmount:          effectivePaid,
			ChangeAmount:        0,
			RemainingAmount:     remainingAmount,
			Notes:               fmt.Sprintf("Faktur Penjualan dari Pesanan: %s. %s", so.OrderNo, so.Notes),
			CustomerSPNumber: func() string {
				if so.CustomerSPNumber != "" || isPublic { // pelanggan umum tidak memakai SP
					return so.CustomerSPNumber
				}
				cleanNo := strings.TrimPrefix(invNo, "INV/")
				cleanNo = strings.TrimPrefix(cleanNo, "POS/")
				cleanNo = strings.TrimPrefix(cleanNo, "SO/")
				return fmt.Sprintf("SP/%s", cleanNo)
			}(),
			CustomerSPDate: func() *time.Time {
				if so.CustomerSPDate != nil {
					return so.CustomerSPDate
				}
				return &now
			}(),
			CustomerSPType: func() string {
				if so.CustomerSPType != "" {
					return so.CustomerSPType
				}
				return "REGULER"
			}(),
			PBFOriginInvoiceNo: so.PBFOriginInvoiceNo,
			DeliveryMethod: func() string {
				if so.DeliveryMethod != "" {
					return so.DeliveryMethod
				}
				return "DIKIRIM"
			}(),
			AdminApprovedAt: &now,
			AdminApprovedBy: &userID,
			CreatedBy:       userID,
		}
		if fulfillmentEnabled(tx, companyID) {
			sale.FulfillmentStatus = ffWaitPick
		}

		if reactivated {
			if errRe := reactivateSaleTx(tx, oldSale, &sale, userID); errRe != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Gagal mengaktifkan faktur "+invNo+": "+errRe.Error(), nil)
				return
			}
		} else if errCreate := tx.Create(&sale).Error; errCreate != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal mengonversi pesanan ke penjualan", errCreate.Error())
			return
		}

		for _, it := range so.Items {
			saleItem := models.SaleItem{
				SaleID:      sale.ID,
				ProductID:   it.ProductID,
				UnitID:      it.UnitID,
				Qty:         it.Qty,
				UnitPrice:   it.UnitPrice,
				CostPrice:   0,
				Discount:    it.Discount,
				TotalAmount: it.TotalAmount,
				BatchNumber: it.BatchNumber,
				ExpiredDate: it.ExpiredDate,
			}
			if errItem := tx.Create(&saleItem).Error; errItem != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan item penjualan", errItem.Error())
				return
			}
		}
		// Mulai di sini stok ditahan untuk nota ini sampai lulus cek Checker
		if holdsStock(sale.FulfillmentStatus) {
			if msg, errHold := checkStockHoldTx(tx, &sale, nil); errHold != nil || msg != "" {
				tx.Rollback()
				if errHold != nil {
					utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errHold.Error())
				} else {
					utils.SendError(c, http.StatusBadRequest, msg, nil)
				}
				return
			}
		}

		var payCount int64 // faktur lama sudah punya catatan pembayarannya
		if reactivated {
			tx.Model(&models.SalePayment{}).Where("sale_id = ?", sale.ID).Count(&payCount)
		}
		if effectivePaid > 0 && payCount == 0 {
			sp := models.SalePayment{
				SaleID:      sale.ID,
				Method:      "DP_SO",
				Amount:      effectivePaid,
				ReferenceNo: so.OrderNo,
			}
			tx.Create(&sp)
		}

		so.SaleInvoiceID = &sale.ID
	}

	if errSave := tx.Save(&so).Error; errSave != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyetujui pesanan penjualan", errSave.Error())
		return
	}

	var mergeNote string
	var mergeAdded []uuid.UUID
	if !isAlreadyConverted && sale.FulfillmentStatus == ffWaitPick {
		var errMerge error
		if mergeNote, mergeAdded, errMerge = mergeProcessedOrderTx(tx, &so, &sale, userID); errMerge != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menggabung pengiriman: "+errMerge.Error(), nil)
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyetujui pesanan penjualan", err.Error())
		return
	}
	if !isAlreadyConverted && sale.FulfillmentStatus == ffWaitPick {
		queued := true
		for _, sid := range mergeAdded { // jadi tugas tambahan picker yang sedang bekerja
			pushFulfillment(sid, "group_added", userID, "")
			if sid == sale.ID {
				queued = false
			}
		}
		if queued {
			pushFulfillment(sale.ID, "new_pick", userID, "")
		}
		database.DB.First(&sale, "id = ?", sale.ID)
	}

	pushCustomerOrder(so.ID, "diproses", "Pesanan Anda sudah disetujui Admin dan sedang disiapkan.")

	utils.SendSuccess(c, "Pesanan penjualan disetujui Admin dan berhasil masuk ke Menu Penjualan (menunggu pengiriman Gudang)", gin.H{
		"sales_order": so,
		"sale":        sale,
		"merge_note":  mergeNote,
		"reactivated": reactivated,
	})
}

// 1.2 PENGIRIMAN PESANAN (Status DIKIRIM & Surat Jalan oleh Petugas GUDANG)
// Gudang menyiapkan obat, memeriksa batch dan expired date, lalu membuat surat jalan. Stok berkurang ketika barang benar-benar dikirim.
func (h *SalesHandler) ShipSalesOrder(c *gin.Context) {
	if !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Persiapan barang, pemeriksaan nomor batch/ED, dan pengiriman surat jalan HANYA DAPAT DILAKUKAN OLEH PETUGAS GUDANG.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.Status != "APPROVED" && so.Status != "DIPROSES" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan harus disetujui Admin (APPROVED) terlebih dahulu sebelum dapat disiapkan & dikirim oleh Gudang", nil)
		return
	}
	if so.SaleInvoiceID != nil {
		var ff string
		database.DB.Raw("SELECT COALESCE(fulfillment_status, '') FROM sales WHERE id = ?", *so.SaleInvoiceID).Scan(&ff)
		if ff != "" {
			utils.SendError(c, http.StatusBadRequest, "Pesanan ini melalui alur picking & pengecekan di HP. Setelah lulus cek, kirim dari menu Pengiriman.", nil)
			return
		}
	}

	var req struct {
		Courier      string     `json:"courier"`
		TrackingNo   string     `json:"tracking_no"`
		Sender       string     `json:"sender"`
		Recipient    string     `json:"recipient"`
		DeliveryDate *time.Time `json:"delivery_date"`
		Notes        string     `json:"notes"`
		Items        []struct {
			ProductID   uuid.UUID  `json:"product_id"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
			Qty         float64    `json:"qty"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pengiriman tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()

	delNo, err := services.GenerateDocNumber(tx, companyID, "SJ")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor surat jalan", err.Error())
		return
	}

	courier := "Kurir Internal Apotek"
	if req.Courier != "" {
		courier = req.Courier
	}
	sender := companyName(companyID)
	if req.Sender != "" {
		sender = req.Sender
	}
	recipient := req.Recipient
	if recipient == "" && so.Customer != nil {
		recipient = so.Customer.Name
	}
	delDate := time.Now()
	if req.DeliveryDate != nil {
		delDate = *req.DeliveryDate
	}

	delivery := models.SalesDelivery{
		CompanyID:    companyID,
		BranchID:     branchID,
		DeliveryNo:   delNo,
		TrackingNo:   req.TrackingNo,
		Courier:      courier,
		Sender:       sender,
		Recipient:    recipient,
		TotalOrder:   so.TotalAmount,
		Status:       "DIKIRIM",
		DeliveryDate: delDate,
		Notes:        fmt.Sprintf("Pengiriman SO: %s. %s", so.OrderNo, req.Notes),
		CreatedBy:    userID,
	}
	if err := tx.Create(&delivery).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat surat jalan pengiriman", err.Error())
		return
	}

	targetWhID := uuid.Nil
	if so.WarehouseID != nil && *so.WarehouseID != uuid.Nil {
		targetWhID = *so.WarehouseID
	} else {
		var defaultWh models.Warehouse
		if errWh := tx.Where("branch_id = ?", branchID).First(&defaultWh).Error; errWh == nil {
			targetWhID = defaultWh.ID
		} else if errWhAny := tx.First(&defaultWh).Error; errWhAny == nil {
			targetWhID = defaultWh.ID
		}
	}

	// Persiapan obat: Gudang memeriksa batch & expired date. STOK BERKURANG KETIKA BARANG BENAR-BENAR DIKIRIM!
	var totalCOGS float64
	for _, it := range so.Items {
		itemBatch := it.BatchNumber
		itemExp := it.ExpiredDate
		for _, reqIt := range req.Items {
			if reqIt.ProductID == it.ProductID {
				if reqIt.BatchNumber != "" {
					itemBatch = reqIt.BatchNumber
				}
				if reqIt.ExpiredDate != nil {
					itemExp = reqIt.ExpiredDate
				}
				break
			}
		}

		var balance models.StockBalance
		errBal := tx.Where("warehouse_id = ? AND product_id = ?", targetWhID, it.ProductID).First(&balance).Error

		costPrice := 0.0
		if errBal == nil && balance.AvgCost > 0 {
			costPrice = balance.AvgCost
		} else if it.Product != nil && it.Product.PurchasePrice > 0 {
			costPrice = it.Product.PurchasePrice
		}

		costPrice *= services.UnitMultiplier(tx, it.ProductID, it.UnitID) // stok & HPP rata-rata per satuan dasar
		totalCOGS += costPrice * it.Qty

		// Deduct stock (Barang fisik benar-benar keluar saat dikirim)
		mutBal, deductedBatches, errMut := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  targetWhID,
			ProductID:    it.ProductID,
			DocType:      "SALES_DELIVERY",
			UnitID:       &it.UnitID,
			DocNo:        delNo,
			MovementType: "OUT",
			Qty:          it.Qty,
			UnitCost:     costPrice,
			BatchNumber:  itemBatch,
			ExpiredDate:  itemExp,
			Notes:        fmt.Sprintf("Pengiriman Gudang Surat Jalan: %s (SO: %s)", delNo, so.OrderNo),
			CreatedBy:    userID,
			RespectHold:  true,
		})
		if errMut != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Gagal mutasi stok keluar obat: "+errMut.Error(), nil)
			return
		}

		if len(deductedBatches) > 1 {
			// Update original SO Item with first batch
			firstDb := deductedBatches[0]
			prop0 := 1.0
			if it.Qty > 0 {
				prop0 = firstDb.Qty / it.Qty
			}
			disc0 := it.Discount * prop0
			total0 := (firstDb.Qty * it.UnitPrice) - disc0

			tx.Model(&models.SalesOrderItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{
				"qty":           firstDb.Qty,
				"delivered_qty": firstDb.Qty,
				"discount":      disc0,
				"total_amount":  total0,
				"batch_number":  firstDb.BatchNumber,
				"expired_date":  firstDb.ExpiredDate,
			})

			// Insert extra SO items for subsequent batches
			for _, extraDb := range deductedBatches[1:] {
				propExtra := 1.0
				if it.Qty > 0 {
					propExtra = extraDb.Qty / it.Qty
				}
				discExtra := it.Discount * propExtra
				totalExtra := (extraDb.Qty * it.UnitPrice) - discExtra

				newSoItem := models.SalesOrderItem{
					SalesOrderID: it.SalesOrderID,
					ProductID:    it.ProductID,
					UnitID:       it.UnitID,
					UnitWeight:   it.UnitWeight,
					Qty:          extraDb.Qty,
					UnitPrice:    it.UnitPrice,
					Discount:     discExtra,
					TotalAmount:  totalExtra,
					DeliveredQty: extraDb.Qty,
					BatchNumber:  extraDb.BatchNumber,
					ExpiredDate:  extraDb.ExpiredDate,
				}
				tx.Create(&newSoItem)
			}

			// Update / split Sale Items if linked
			if so.SaleInvoiceID != nil {
				tx.Where("sale_id = ? AND product_id = ?", *so.SaleInvoiceID, it.ProductID).Delete(&models.SaleItem{})
				for _, db := range deductedBatches {
					prop := 1.0
					if it.Qty > 0 {
						prop = db.Qty / it.Qty
					}
					disc := it.Discount * prop
					tot := (db.Qty * it.UnitPrice) - disc
					cCost := costPrice
					if db.CostPrice > 0 {
						cCost = db.CostPrice
					}
					newSaleItem := models.SaleItem{
						SaleID:      *so.SaleInvoiceID,
						ProductID:   it.ProductID,
						UnitID:      it.UnitID,
						UnitWeight:  it.UnitWeight,
						Qty:         db.Qty,
						UnitPrice:   it.UnitPrice,
						CostPrice:   cCost,
						Discount:    disc,
						TotalAmount: tot,
						BatchNumber: db.BatchNumber,
						ExpiredDate: db.ExpiredDate,
					}
					tx.Create(&newSaleItem)
				}
			}
		} else {
			if len(deductedBatches) == 1 {
				itemBatch = deductedBatches[0].BatchNumber
				itemExp = deductedBatches[0].ExpiredDate
			} else if mutBal != nil {
				if itemBatch == "" {
					itemBatch = mutBal.BatchNumber
				}
				if itemExp == nil {
					itemExp = mutBal.ExpiredDate
				}
			}

			// Update SO Item
			tx.Model(&models.SalesOrderItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{
				"batch_number":  itemBatch,
				"expired_date":  itemExp,
				"delivered_qty": it.Qty,
			})

			// Update Sale Item if linked
			if so.SaleInvoiceID != nil {
				tx.Model(&models.SaleItem{}).Where("sale_id = ? AND product_id = ?", *so.SaleInvoiceID, it.ProductID).Updates(map[string]interface{}{
					"batch_number": itemBatch,
					"expired_date": itemExp,
					"cost_price":   costPrice,
				})
			}
		}
	}

	now := time.Now()
	// Update SO status
	so.Status = "DIKIRIM"
	so.ProcessStatus = "Dalam Pengiriman (Surat Jalan: " + delNo + ")"
	so.DeliveryOrderNo = delNo
	so.DeliveryTrackingNo = req.TrackingNo
	so.DeliveryCourier = courier
	so.DeliveryDate = &delDate
	so.WarehouseShippedAt = &now
	so.WarehouseShippedBy = &userID

	if err := tx.Save(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status pengiriman SO", err.Error())
		return
	}

	// Update Sale status
	if so.SaleInvoiceID != nil {
		tx.Model(&models.Sale{}).Where("id = ?", *so.SaleInvoiceID).Updates(map[string]interface{}{
			"status":               "DIKIRIM",
			"delivery_order_no":    delNo,
			"warehouse_shipped_at": &now,
			"warehouse_shipped_by": &userID,
		})
	}

	// Akuntansi: Transaksi Penjualan, HPP, Persediaan, Piutang, PPN Otomatis Terbit Saat Barang Dikirim
	effectivePaid := math.Round(math.Min(so.PaidAmount, so.TotalAmount)*100) / 100
	remainingAmount := math.Round(math.Max(0, so.TotalAmount-effectivePaid)*100) / 100
	_ = remainingAmount
	soTaxCredit := math.Round(math.Max(0, so.TaxAmount)*100) / 100

	var journalEntries []services.JournalEntryParam

	// 1. Debit HPP & Kredit Persediaan Obat
	if totalCOGS > 0 {
		journalEntries = append(journalEntries,
			services.JournalEntryParam{AccountCode: "5-1000", Debit: totalCOGS, Credit: 0, Description: fmt.Sprintf("HPP Pengiriman SO %s (SJ: %s)", so.OrderNo, delNo)},
			services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: 0, Credit: totalCOGS, Description: fmt.Sprintf("Pengurangan Persediaan Obat SO %s (SJ: %s)", so.OrderNo, delNo)},
		)
	}

	// 2. Debit Uang Muka Penjualan / DP jika ada
	if effectivePaid > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "2-1200", // Uang Muka Penjualan / DP
			Debit:       effectivePaid,
			Credit:      0,
			Description: fmt.Sprintf("Pemotongan DP SO %s (SJ: %s)", so.OrderNo, delNo),
		})
	}

	// Resolve accounts from setting
	soDiscAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
	soIncomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
	soReceivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	soTaxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")

	var itemDiscounts float64
	for _, it := range so.Items {
		itemDiscounts += it.Discount
	}
	totalDiscount := math.Round(math.Max(0, itemDiscounts+so.Discount)*100) / 100
	if soTaxCredit > effectivePaid+remainingAmount+totalDiscount {
		soTaxCredit = math.Round((effectivePaid+remainingAmount+totalDiscount)*100) / 100
	}

	// 3. Debit Piutang Usaha jika ada sisa tagihan
	if remainingAmount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: soReceivableAcc, // Piutang Usaha
			Debit:       remainingAmount,
			Credit:      0,
			Description: fmt.Sprintf("Piutang Pengiriman SO %s (SJ: %s)", so.OrderNo, delNo),
		})
	}

	// 3b. Debit Akun Penampung Potongan Penjualan (POTONGAN PENJUALAN) jika ada diskon
	if totalDiscount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: soDiscAcc,
			Debit:       totalDiscount,
			Credit:      0,
			Description: fmt.Sprintf("Potongan Penjualan SO %s (SJ: %s)", so.OrderNo, delNo),
		})
	}

	// 4. Kredit Pendapatan Penjualan (sebelum diskon)
	grossSalesAmount := math.Round(math.Max(0, effectivePaid+remainingAmount+totalDiscount-soTaxCredit)*100) / 100
	journalEntries = append(journalEntries, services.JournalEntryParam{
		AccountCode: soIncomeAcc, // Pendapatan Penjualan
		Debit:       0,
		Credit:      grossSalesAmount,
		Description: fmt.Sprintf("Pendapatan Penjualan SO %s (SJ: %s)", so.OrderNo, delNo),
	})

	// 5. Kredit PPN Keluaran jika ada pajak
	if soTaxCredit > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: soTaxAcc, // Utang PPN Keluaran
			Debit:       0,
			Credit:      soTaxCredit,
			Description: fmt.Sprintf("PPN Keluaran SO %s (SJ: %s)", so.OrderNo, delNo),
		})
	}

	_, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        delDate,
		RefType:     "SALES_DELIVERY",
		RefNo:       delNo,
		Description: fmt.Sprintf("Jurnal Pengiriman Gudang SO %s (Surat Jalan: %s)", so.OrderNo, delNo),
		CreatedBy:   userID,
		Entries:     journalEntries,
	})
	if errJ != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal pengiriman: "+errJ.Error(), nil)
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Pesanan penjualan berhasil dikirim oleh Gudang dengan Surat Jalan "+delNo+". Stok obat telah dikeluarkan dan jurnal akuntansi telah dibukukan.", gin.H{
		"sales_order": so,
		"delivery":    delivery,
	})
}

// 1.3 PENERIMAAN PESANAN OLEH PELANGGAN (Status SELESAI / DITERIMA oleh ADMIN)
func (h *SalesHandler) ReceiveSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Konfirmasi barang diterima pelanggan dilakukan oleh Admin / Layanan Pelanggan, bukan Petugas Gudang.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.SaleInvoiceID != nil && !isUserPelanggan(c) && saleNeedsProof(*so.SaleInvoiceID) {
		utils.SendError(c, http.StatusBadRequest, "Upload foto bukti di menu Pengiriman. Pesanan otomatis Selesai setelah foto diupload.", nil)
		return
	}
	if so.Status != "DIKIRIM" && so.Status != "SHIPPED" && so.Status != "DIPROSES" && so.Status != "APPROVED" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan harus berstatus DIKIRIM atau DIPROSES terlebih dahulu sebelum dapat dikonfirmasi penerimaan", nil)
		return
	}

	var req struct {
		ReceivedBy       string     `json:"received_by"`
		ReceivedDate     *time.Time `json:"received_date"`
		ReceivedProofURL string     `json:"received_proof_url"`
		Notes            string     `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data penerimaan tidak valid", err.Error())
		return
	}

	recDate := time.Now()
	if req.ReceivedDate != nil {
		recDate = receivedAt(*req.ReceivedDate, recDate)
	}
	recBy := req.ReceivedBy
	if recBy == "" {
		recBy = "Pelanggan"
	}

	tx := database.DB.Begin()

	so.Status = "SELESAI"
	so.ProcessStatus = "Selesai (Barang Diterima Pelanggan)"
	so.ReceivedDate = &recDate
	so.ReceivedBy = recBy
	if req.ReceivedProofURL != "" {
		so.ReceivedProofURL = req.ReceivedProofURL
	}
	if req.Notes != "" {
		so.Notes = fmt.Sprintf("%s | Konfirmasi Terima: %s", so.Notes, req.Notes)
	}

	if err := tx.Save(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengonfirmasi penerimaan SO", err.Error())
		return
	}

	if so.SaleInvoiceID != nil {
		tx.Model(&models.Sale{}).Where("id = ?", *so.SaleInvoiceID).Updates(map[string]interface{}{
			"status":             "SELESAI",
			"received_date":      &recDate,
			"received_by":        recBy,
			"received_proof_url": req.ReceivedProofURL,
		})
	}

	// Update delivery status if linked
	if so.DeliveryOrderNo != "" {
		tx.Model(&models.SalesDelivery{}).
			Where("delivery_no = ? AND company_id = ?", so.DeliveryOrderNo, companyID).
			Updates(map[string]interface{}{
				"status": "DITERIMA",
			})
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Barang pesanan berhasil dikonfirmasi diterima pelanggan! Seluruh alur pesanan penjualan selesai.", so)
}

// 1.3b PENERIMAAN FAKTUR PENJUALAN OLEH PELANGGAN (Menu Penjualan - Status SELESAI / DITERIMA oleh ADMIN)
func (h *SalesHandler) ReceiveSale(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Konfirmasi barang diterima pelanggan dilakukan oleh Admin / Layanan Pelanggan, bukan Petugas Gudang.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("SalesOrder").
		First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}
	if saleNeedsProof(sale.ID) {
		utils.SendError(c, http.StatusBadRequest, "Upload foto bukti di menu Pengiriman. Nota otomatis Selesai setelah foto diupload.", nil)
		return
	}
	// Nota alur picking: serah terima hanya setelah ditandai Dikirim (tahap Pengiriman)
	if sale.FulfillmentStatus != "" && sale.Status != "DIKIRIM" {
		utils.SendError(c, http.StatusBadRequest, "Nota belum ditandai Dikirim. Selesaikan picking, pengecekan, lalu tandai Dikirim terlebih dahulu.", nil)
		return
	}

	var req struct {
		Courier          string     `json:"courier"`
		TrackingNo       string     `json:"tracking_no"`
		DeliveryDate     *time.Time `json:"delivery_date"`
		ReceivedBy       string     `json:"received_by"`
		ReceivedDate     *time.Time `json:"received_date"`
		ReceivedProofURL string     `json:"received_proof_url"`
		Notes            string     `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data penerimaan tidak valid", err.Error())
		return
	}

	recDate := time.Now()
	if req.ReceivedDate != nil {
		recDate = receivedAt(*req.ReceivedDate, recDate)
	}
	recBy := req.ReceivedBy
	if recBy == "" {
		recBy = "Pelanggan"
	}

	tx := database.DB.Begin()

	sale.Status = "SELESAI"
	sale.ReceivedDate = &recDate
	sale.ReceivedBy = recBy
	if req.Courier != "" {
		sale.DeliveryCourier = req.Courier
	} else if sale.DeliveryMethod == "DIAMBIL" && sale.DeliveryCourier == "" {
		sale.DeliveryCourier = "Diambil Pelanggan Langsung"
	}
	if req.TrackingNo != "" {
		sale.DeliveryOrderNo = req.TrackingNo
	}
	if req.DeliveryDate != nil {
		sale.DeliveryDate = req.DeliveryDate
	}
	if req.ReceivedProofURL != "" {
		sale.ReceivedProofURL = req.ReceivedProofURL
	}
	if req.Notes != "" {
		sale.AdminNotes = req.Notes
		sale.Notes = fmt.Sprintf("%s | Konfirmasi Terima: %s", sale.Notes, req.Notes)
	}

	if err := tx.Save(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengonfirmasi penerimaan penjualan", err.Error())
		return
	}

	// Audit Log Konfirmasi Diterima Pelanggan
	tx.Create(&models.AuditLog{
		CompanyID:    companyID,
		UserID:       c.MustGet("user_id").(uuid.UUID),
		Category:     "TRANSAKSI",
		Action:       "KONFIRMASI TERIMA",
		Entity:       "PENJUALAN",
		EntityID:     sale.ID.String(),
		DocNo:        sale.InvoiceNo,
		Description:  fmt.Sprintf("Verifikasi Ekspedisi & Konfirmasi Terima Pelanggan %s", sale.InvoiceNo),
		Status:       "Sukses",
		IPAddress:    c.ClientIP(),
		ComputerName: "ISB-SEWA11-S-NB",
		NewValues:    fmt.Sprintf("Faktur %s dikonfirmasi diterima pelanggan (%s) via %s (Resi/SJ: %s).", sale.InvoiceNo, recBy, sale.DeliveryCourier, sale.DeliveryOrderNo),
		CreatedAt:    time.Now(),
	})

	// Update linked Sales Order if exists
	if sale.SalesOrderID != nil {
		tx.Model(&models.SalesOrder{}).Where("id = ?", *sale.SalesOrderID).Updates(map[string]interface{}{
			"status":             "SELESAI",
			"process_status":     "Selesai (Barang Diterima Pelanggan)",
			"received_date":      &recDate,
			"received_by":        recBy,
			"received_proof_url": req.ReceivedProofURL,
		})
	}

	// Update delivery status if linked
	if sale.DeliveryOrderNo != "" {
		tx.Model(&models.SalesDelivery{}).
			Where("delivery_no = ? AND company_id = ?", sale.DeliveryOrderNo, companyID).
			Updates(map[string]interface{}{
				"status": "DITERIMA",
			})
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Barang penjualan berhasil dikonfirmasi diterima pelanggan! Status penjualan telah SELESAI.", sale)
}

// 1.3c PENGIRIMAN FAKTUR PENJUALAN (Menu Penjualan - Persiapan & Pengiriman Barang HANYA OLEH PETUGAS GUDANG)
func (h *SalesHandler) ShipSale(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("SalesOrder").
		First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	// Nota alur picking hanya dikirim dari menu Pengiriman. Faktur lama tetap hanya oleh petugas Gudang.
	if sale.FulfillmentStatus != "" {
		utils.SendError(c, http.StatusBadRequest, "Nota ini dikirim dari menu Pengiriman.", nil)
		return
	}
	// Apotek tidak punya petugas gudang tersendiri: petugas apotek yang menyiapkan & mengirim
	if !isUserGudang(c) && !isApotekCompany(database.DB, companyID) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Persiapan barang, pemeriksaan nomor batch/ED, dan pengiriman surat jalan HANYA DAPAT DILAKUKAN OLEH PETUGAS GUDANG.", nil)
		return
	}
	if sale.BranchID != uuid.Nil {
		branchID = sale.BranchID
	}

	if sale.Status == "DIKIRIM" || sale.Status == "SELESAI" {
		utils.SendError(c, http.StatusBadRequest, "Faktur penjualan sudah dalam status dikirim atau selesai", nil)
		return
	}

	var req struct {
		Courier      string     `json:"courier"`
		TrackingNo   string     `json:"tracking_no"`
		Sender       string     `json:"sender"`
		Recipient    string     `json:"recipient"`
		DeliveryDate *time.Time `json:"delivery_date"`
		Notes        string     `json:"notes"`
		Items        []struct {
			ProductID   uuid.UUID  `json:"product_id"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
			Qty         float64    `json:"qty"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pengiriman tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()

	delNo, err := services.GenerateDocNumber(tx, companyID, "SJ")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor surat jalan", err.Error())
		return
	}

	courier := "Kurir Internal Apotek"
	if req.Courier != "" {
		courier = req.Courier
	}
	sender := companyName(companyID)
	if req.Sender != "" {
		sender = req.Sender
	}
	recipient := req.Recipient
	if recipient == "" && sale.Customer != nil {
		recipient = sale.Customer.Name
	}
	delDate := time.Now()
	if req.DeliveryDate != nil {
		delDate = *req.DeliveryDate
	}

	delivery := models.SalesDelivery{
		CompanyID:    companyID,
		BranchID:     branchID,
		DeliveryNo:   delNo,
		TrackingNo:   req.TrackingNo,
		Courier:      courier,
		Sender:       sender,
		Recipient:    recipient,
		TotalOrder:   sale.TotalAmount,
		Status:       "DIKIRIM",
		DeliveryDate: delDate,
		Notes:        fmt.Sprintf("Pengiriman Faktur: %s. %s", sale.InvoiceNo, req.Notes),
		CreatedBy:    userID,
	}
	if err := tx.Create(&delivery).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat surat jalan pengiriman", err.Error())
		return
	}

	targetWhID := uuid.Nil
	if sale.WarehouseID != uuid.Nil {
		targetWhID = sale.WarehouseID
	} else {
		var defaultWh models.Warehouse
		if errWh := tx.Where("branch_id = ?", branchID).First(&defaultWh).Error; errWh == nil {
			targetWhID = defaultWh.ID
		} else if errWhAny := tx.First(&defaultWh).Error; errWhAny == nil {
			targetWhID = defaultWh.ID
		}
	}

	// Faktur yang dibuat langsung (bukan dari SO) sudah mengeluarkan stok & membukukan jurnal
	// SALE saat disimpan. Pengiriman faktur seperti itu hanya membuat Surat Jalan; stok & jurnal
	// TIDAK boleh diproses lagi (kalau tidak, stok keluar dua kali dan pendapatan/HPP ganda).
	var postedMov, postedJrn int64
	tx.Model(&models.StockMovement{}).Where("company_id = ? AND doc_type = 'SALE_INVOICE' AND doc_no = ?", companyID, sale.InvoiceNo).Count(&postedMov)
	tx.Model(&models.Journal{}).Where("company_id = ? AND ref_type = 'SALE' AND ref_no = ?", companyID, sale.InvoiceNo).Count(&postedJrn)
	alreadyPosted := postedMov > 0 || postedJrn > 0
	shipItems := sale.Items
	if alreadyPosted {
		shipItems = nil
	}

	// Persiapan obat: memeriksa batch dan expired date. STOK BERKURANG KETIKA BARANG BENAR-BENAR DIKIRIM!
	var totalCOGS float64
	for _, it := range shipItems {
		itemBatch := it.BatchNumber
		itemExp := it.ExpiredDate
		for _, reqIt := range req.Items {
			if reqIt.ProductID == it.ProductID {
				if reqIt.BatchNumber != "" {
					itemBatch = reqIt.BatchNumber
				}
				if reqIt.ExpiredDate != nil {
					itemExp = reqIt.ExpiredDate
				}
				break
			}
		}

		var balance models.StockBalance
		errBal := tx.Where("warehouse_id = ? AND product_id = ?", targetWhID, it.ProductID).First(&balance).Error

		costPrice := 0.0
		if errBal == nil && balance.AvgCost > 0 {
			costPrice = balance.AvgCost
		} else if it.Product != nil && it.Product.PurchasePrice > 0 {
			costPrice = it.Product.PurchasePrice
		}

		costPrice *= services.UnitMultiplier(tx, it.ProductID, it.UnitID) // stok & HPP rata-rata per satuan dasar
		totalCOGS += costPrice * it.Qty

		// Deduct stock (Barang fisik benar-benar keluar saat dikirim)
		mutBal, deductedBatches, errMut := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  targetWhID,
			ProductID:    it.ProductID,
			DocType:      "SALES_DELIVERY",
			UnitID:       &it.UnitID,
			DocNo:        delNo,
			MovementType: "OUT",
			Qty:          it.Qty,
			UnitCost:     costPrice,
			BatchNumber:  itemBatch,
			ExpiredDate:  itemExp,
			Notes:        fmt.Sprintf("Pengiriman Surat Jalan: %s (Faktur: %s)", delNo, sale.InvoiceNo),
			CreatedBy:    userID,
			RespectHold:  true,
		})
		if errMut != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Gagal mutasi stok keluar obat: "+errMut.Error(), nil)
			return
		}

		if len(deductedBatches) > 1 {
			// Update original Sale Item with first batch
			firstDb := deductedBatches[0]
			prop0 := 1.0
			if it.Qty > 0 {
				prop0 = firstDb.Qty / it.Qty
			}
			disc0 := it.Discount * prop0
			total0 := (firstDb.Qty * it.UnitPrice) - disc0
			cost0 := costPrice
			if firstDb.CostPrice > 0 {
				cost0 = firstDb.CostPrice
			}

			tx.Model(&models.SaleItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{
				"qty":          firstDb.Qty,
				"discount":     disc0,
				"total_amount": total0,
				"cost_price":   cost0,
				"batch_number": firstDb.BatchNumber,
				"expired_date": firstDb.ExpiredDate,
			})

			// Create new Sale items for remaining batches
			for _, extraDb := range deductedBatches[1:] {
				propExtra := 1.0
				if it.Qty > 0 {
					propExtra = extraDb.Qty / it.Qty
				}
				discExtra := it.Discount * propExtra
				totalExtra := (extraDb.Qty * it.UnitPrice) - discExtra
				costExtra := costPrice
				if extraDb.CostPrice > 0 {
					costExtra = extraDb.CostPrice
				}

				newSaleItem := models.SaleItem{
					SaleID:      it.SaleID,
					ProductID:   it.ProductID,
					UnitID:      it.UnitID,
					UnitWeight:  it.UnitWeight,
					Qty:         extraDb.Qty,
					UnitPrice:   it.UnitPrice,
					CostPrice:   costExtra,
					Discount:    discExtra,
					TotalAmount: totalExtra,
					BatchNumber: extraDb.BatchNumber,
					ExpiredDate: extraDb.ExpiredDate,
				}
				tx.Create(&newSaleItem)
			}

			// Update / split SO Item if linked
			if sale.SalesOrderID != nil {
				tx.Where("sales_order_id = ? AND product_id = ?", *sale.SalesOrderID, it.ProductID).Delete(&models.SalesOrderItem{})
				for _, db := range deductedBatches {
					prop := 1.0
					if it.Qty > 0 {
						prop = db.Qty / it.Qty
					}
					disc := it.Discount * prop
					tot := (db.Qty * it.UnitPrice) - disc
					newSoItem := models.SalesOrderItem{
						SalesOrderID: *sale.SalesOrderID,
						ProductID:    it.ProductID,
						UnitID:       it.UnitID,
						UnitWeight:   it.UnitWeight,
						Qty:          db.Qty,
						UnitPrice:    it.UnitPrice,
						Discount:     disc,
						TotalAmount:  tot,
						DeliveredQty: db.Qty,
						BatchNumber:  db.BatchNumber,
						ExpiredDate:  db.ExpiredDate,
					}
					tx.Create(&newSoItem)
				}
			}
		} else {
			if len(deductedBatches) == 1 {
				itemBatch = deductedBatches[0].BatchNumber
				itemExp = deductedBatches[0].ExpiredDate
			} else if mutBal != nil {
				if itemBatch == "" {
					itemBatch = mutBal.BatchNumber
				}
				if itemExp == nil {
					itemExp = mutBal.ExpiredDate
				}
			}

			// Update Sale Item
			tx.Model(&models.SaleItem{}).Where("id = ?", it.ID).Updates(map[string]interface{}{
				"batch_number": itemBatch,
				"expired_date": itemExp,
				"cost_price":   costPrice,
			})

			// Update SO Item if linked
			if sale.SalesOrderID != nil {
				tx.Model(&models.SalesOrderItem{}).Where("sales_order_id = ? AND product_id = ?", *sale.SalesOrderID, it.ProductID).Updates(map[string]interface{}{
					"batch_number":  itemBatch,
					"expired_date":  itemExp,
					"delivered_qty": it.Qty,
				})
			}
		}
	}

	now := time.Now()
	// Update Sale status
	sale.Status = "DIKIRIM"
	sale.DeliveryOrderNo = delNo
	sale.WarehouseShippedAt = &now
	sale.WarehouseShippedBy = &userID
	if req.Notes != "" {
		sale.WarehouseNotes = req.Notes
	}

	// Audit Log Verifikasi Gudang
	tx.Create(&models.AuditLog{
		CompanyID:    companyID,
		UserID:       userID,
		Category:     "TRANSAKSI",
		Action:       "VERIFIKASI GUDANG",
		Entity:       "PENJUALAN",
		EntityID:     sale.ID.String(),
		DocNo:        sale.InvoiceNo,
		Description:  fmt.Sprintf("Pemeriksaan Fisik Obat & Penyiapan Barang Faktur %s oleh Gudang", sale.InvoiceNo),
		Status:       "Sukses",
		IPAddress:    c.ClientIP(),
		ComputerName: "ISB-SEWA11-S-NB",
		NewValues:    fmt.Sprintf("Gudang menyelesaikan penyiapan fisik obat Faktur %s dengan Surat Jalan %s.", sale.InvoiceNo, delNo),
		CreatedAt:    now,
	})

	if err := tx.Save(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status pengiriman penjualan", err.Error())
		return
	}

	// Update linked SO status
	if sale.SalesOrderID != nil {
		tx.Model(&models.SalesOrder{}).Where("id = ?", *sale.SalesOrderID).Updates(map[string]interface{}{
			"status":               "DIKIRIM",
			"process_status":       "Dalam Pengiriman (Surat Jalan: " + delNo + ")",
			"delivery_order_no":    delNo,
			"delivery_tracking_no": req.TrackingNo,
			"delivery_courier":     courier,
			"delivery_date":        &delDate,
			"warehouse_shipped_at": &now,
			"warehouse_shipped_by": &userID,
		})
	}

	// Akuntansi: Transaksi Penjualan, HPP, Persediaan, Piutang, PPN Otomatis Terbit Saat Barang Dikirim
	if alreadyPosted {
		if !commitTx(c, tx) {
			return
		}
		utils.SendSuccess(c, "Surat Jalan "+delNo+" berhasil dibuat. Stok & jurnal faktur ini sudah dibukukan sebelumnya (saat faktur disimpan / lulus pengecekan).", gin.H{
			"sale":     sale,
			"delivery": delivery,
		})
		return
	}
	effectivePaid := math.Round(math.Min(sale.PaidAmount, sale.TotalAmount)*100) / 100
	remainingAmount := math.Round(math.Max(0, sale.TotalAmount-effectivePaid)*100) / 100
	saleTaxCredit := math.Round(math.Max(0, sale.TaxAmount)*100) / 100

	var journalEntries []services.JournalEntryParam

	// 1. Debit HPP & Kredit Persediaan Obat
	if totalCOGS > 0 {
		journalEntries = append(journalEntries,
			services.JournalEntryParam{AccountCode: "5-1000", Debit: totalCOGS, Credit: 0, Description: fmt.Sprintf("HPP Pengiriman Faktur %s (SJ: %s)", sale.InvoiceNo, delNo)},
			services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: 0, Credit: totalCOGS, Description: fmt.Sprintf("Pengurangan Persediaan Obat Faktur %s (SJ: %s)", sale.InvoiceNo, delNo)},
		)
	}

	// 2. Debit Uang Muka Penjualan / DP jika ada
	if effectivePaid > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "2-1200", // Uang Muka Penjualan / DP
			Debit:       effectivePaid,
			Credit:      0,
			Description: fmt.Sprintf("Pemotongan DP Faktur %s (SJ: %s)", sale.InvoiceNo, delNo),
		})
	}

	// Resolve accounts from setting
	saleDiscAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
	saleIncomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
	saleReceivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	saleTaxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")

	var itemDiscounts float64
	for _, it := range sale.Items {
		itemDiscounts += it.Discount
	}
	totalDiscount := math.Round(math.Max(0, itemDiscounts+sale.Discount)*100) / 100
	if saleTaxCredit > effectivePaid+remainingAmount+totalDiscount {
		saleTaxCredit = math.Round((effectivePaid+remainingAmount+totalDiscount)*100) / 100
	}

	// 3. Debit Piutang Usaha jika ada sisa tagihan
	if remainingAmount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: saleReceivableAcc, // Piutang Usaha
			Debit:       remainingAmount,
			Credit:      0,
			Description: fmt.Sprintf("Piutang Pengiriman Faktur %s (SJ: %s)", sale.InvoiceNo, delNo),
		})
	}

	// 3b. Debit Akun Penampung Potongan Penjualan (POTONGAN PENJUALAN) jika ada diskon
	if totalDiscount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: saleDiscAcc,
			Debit:       totalDiscount,
			Credit:      0,
			Description: fmt.Sprintf("Potongan Penjualan Faktur %s (SJ: %s)", sale.InvoiceNo, delNo),
		})
	}

	// 4. Kredit Pendapatan Penjualan (sebelum diskon)
	grossSalesAmount := math.Round(math.Max(0, effectivePaid+remainingAmount+totalDiscount-saleTaxCredit)*100) / 100
	journalEntries = append(journalEntries, services.JournalEntryParam{
		AccountCode: saleIncomeAcc, // Pendapatan Penjualan
		Debit:       0,
		Credit:      grossSalesAmount,
		Description: fmt.Sprintf("Pendapatan Penjualan Faktur %s (SJ: %s)", sale.InvoiceNo, delNo),
	})

	// 5. Kredit PPN Keluaran jika ada pajak
	if saleTaxCredit > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: saleTaxAcc, // Utang PPN Keluaran
			Debit:       0,
			Credit:      saleTaxCredit,
			Description: fmt.Sprintf("PPN Keluaran Faktur %s (SJ: %s)", sale.InvoiceNo, delNo),
		})
	}

	_, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        delDate,
		RefType:     "SALES_DELIVERY",
		RefNo:       delNo,
		Description: fmt.Sprintf("Jurnal Pengiriman Faktur %s (Surat Jalan: %s)", sale.InvoiceNo, delNo),
		CreatedBy:   userID,
		Entries:     journalEntries,
	})
	if errJ != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal pengiriman: "+errJ.Error(), nil)
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Barang penjualan berhasil dikirim dengan Surat Jalan "+delNo+". Stok obat telah dikeluarkan dan jurnal akuntansi telah dibukukan.", gin.H{
		"sale":     sale,
		"delivery": delivery,
	})
}

// 1.4 KONVERSI PESANAN PENJUALAN KE FAKTUR PENJUALAN (Generate Sales Invoice + FEFO + Sinkron Akuntansi)
func (h *SalesHandler) ConvertSalesOrderToInvoice(c *gin.Context) {
	if isUserSales(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: pesanan dari Sales diproses oleh Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	// If already invoiced, return existing invoice
	if so.SaleInvoiceID != nil && *so.SaleInvoiceID != uuid.Nil {
		var existingSale models.Sale
		if errSale := database.DB.Where("id = ?", *so.SaleInvoiceID).First(&existingSale).Error; errSale == nil {
			utils.SendSuccess(c, "Pesanan Penjualan ini sudah memiliki Faktur Penjualan", existingSale)
			return
		}
	}
	if isCancelledStatus(so.Status) {
		utils.SendError(c, http.StatusBadRequest, "Pesanan sudah dibatalkan. Ubah dan simpan pesanan dulu untuk mengaktifkannya kembali.", nil)
		return
	}
	if old, errOld := cancelledSaleOfOrderTx(database.DB, &so); errOld == nil && old != nil {
		utils.SendError(c, http.StatusBadRequest, "Pesanan ini memakai lagi faktur "+old.InvoiceNo+". Proses lewat tombol Proses → Kirim ke Picker.", nil)
		return
	}
	// SO yang sudah dikirim gudang sudah mengeluarkan stok & membukukan jurnal (SALES_DELIVERY);
	// konversi ulang akan menggandakan stok keluar, pendapatan dan HPP.
	if so.Status == "DIKIRIM" || so.Status == "SELESAI" || so.Status == "DITERIMA" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan ini sudah dikirim dari gudang (stok & jurnal sudah dibukukan lewat Surat Jalan), tidak bisa dikonversi menjadi faktur lagi", nil)
		return
	}

	tx := database.DB.Begin()
	// Kunci baris SO: cegah konversi ganda (klik dobel) yang menggandakan faktur, stok keluar & jurnal
	var lockedSO models.SalesOrder
	if err := tx.Raw("SELECT id, status, sale_invoice_id FROM sales_orders WHERE id = ? AND company_id = ? FOR UPDATE", so.ID, companyID).Scan(&lockedSO).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengunci pesanan penjualan", err.Error())
		return
	}
	if lockedSO.SaleInvoiceID != nil && *lockedSO.SaleInvoiceID != uuid.Nil {
		var existingSale models.Sale
		if errSale := tx.Where("id = ?", *lockedSO.SaleInvoiceID).First(&existingSale).Error; errSale == nil {
			tx.Rollback()
			utils.SendSuccess(c, "Pesanan Penjualan ini sudah memiliki Faktur Penjualan", existingSale)
			return
		}
	}
	if isCancelledStatus(lockedSO.Status) || lockedSO.Status == "DIKIRIM" || lockedSO.Status == "SELESAI" || lockedSO.Status == "DITERIMA" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Pesanan penjualan sudah diproses atau dibatalkan, tidak dapat dikonversi ulang", nil)
		return
	}

	if msg := checkSalesOrderRules(tx, &so, 0); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	// Generate Sales Invoice Number
	invNo, err := services.GenerateDocNumber(tx, companyID, "SI")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor faktur penjualan", err.Error())
		return
	}

	targetWhID := uuid.Nil
	if so.WarehouseID != nil && *so.WarehouseID != uuid.Nil {
		targetWhID = *so.WarehouseID
	} else {
		var defaultWh models.Warehouse
		if errWh := tx.Where("branch_id = ?", branchID).First(&defaultWh).Error; errWh == nil {
			targetWhID = defaultWh.ID
		} else if errWhAny := tx.First(&defaultWh).Error; errWhAny == nil {
			targetWhID = defaultWh.ID
		}
	}

	// Payment calculation (Applying DP from SO)
	effectivePaid := math.Round(math.Min(so.PaidAmount, so.TotalAmount)*100) / 100
	remainingAmount := math.Round(math.Max(0, so.TotalAmount-effectivePaid)*100) / 100
	paymentStatus := "UNPAID"
	if remainingAmount <= 0 {
		paymentStatus = "PAID"
	} else if effectivePaid > 0 {
		paymentStatus = "PARTIAL"
	}

	sale := models.Sale{
		CompanyID:    companyID,
		BranchID:     branchID,
		WarehouseID:  targetWhID,
		CustomerID:   so.CustomerID,
		SalesOrderID: &so.ID,
		SalesRepID:   so.SalesRepID,
		InvoiceNo:    invNo,
		Date:         time.Now(),
		DueDate:      time.Now().AddDate(0, 0, 14),
		DeliveryMethod: func() string {
			if so.DeliveryMethod != "" {
				return so.DeliveryMethod
			}
			return "DIKIRIM"
		}(),
		DeliveryDate:        so.DeliveryDate,
		Type:                "BACKOFFICE",
		Status:              "POSTED",
		PaymentStatus:       paymentStatus,
		Subtotal:            so.Subtotal,
		TaxPercent:          so.TaxPercent,
		TaxInclude:          so.TaxInclude,
		TaxAmount:           so.TaxAmount,
		Discount:            so.Discount,
		DiscountPercent:     so.DiscountPercent,
		NotaDiscountPercent: so.NotaDiscountPercent,
		ShippingFee:         so.ShippingFee,
		TotalAmount:         so.TotalAmount,
		PaidAmount:          effectivePaid,
		ChangeAmount:        0,
		RemainingAmount:     remainingAmount,
		Notes:               fmt.Sprintf("Faktur Penjualan dari Pesanan: %s. %s", so.OrderNo, so.Notes),
		CustomerSPNumber: func() string {
			if so.CustomerSPNumber != "" {
				return so.CustomerSPNumber
			}
			cleanNo := strings.TrimPrefix(invNo, "INV/")
			cleanNo = strings.TrimPrefix(cleanNo, "POS/")
			cleanNo = strings.TrimPrefix(cleanNo, "SO/")
			return fmt.Sprintf("SP/%s", cleanNo)
		}(),
		CustomerSPDate: func() *time.Time {
			if so.CustomerSPDate != nil {
				return so.CustomerSPDate
			}
			nowDate := time.Now()
			return &nowDate
		}(),
		CustomerSPType: func() string {
			if so.CustomerSPType != "" {
				return so.CustomerSPType
			}
			return "REGULER"
		}(),
		PBFOriginInvoiceNo: so.PBFOriginInvoiceNo,
		DeliveryOrderNo:    so.DeliveryOrderNo,
		CreatedBy:          userID,
	}

	if err := tx.Create(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat faktur penjualan", err.Error())
		return
	}

	// Process Items, stock deduction with FEFO, and COGS
	var totalCOGS float64
	for _, it := range so.Items {
		var balance models.StockBalance
		errBal := tx.Where("warehouse_id = ? AND product_id = ?", targetWhID, it.ProductID).First(&balance).Error

		costPrice := 0.0
		if errBal == nil && balance.AvgCost > 0 {
			costPrice = balance.AvgCost
		} else if it.Product != nil && it.Product.PurchasePrice > 0 {
			costPrice = it.Product.PurchasePrice
		}

		costPrice *= services.UnitMultiplier(tx, it.ProductID, it.UnitID) // stok & HPP rata-rata per satuan dasar
		totalCOGS += costPrice * it.Qty

		// Deduct stock using chosen Batch/ED (if specified) or FEFO (First Expired, First Out)
		mutBal, deductedBatches, errMut := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  targetWhID,
			ProductID:    it.ProductID,
			DocType:      "SALE_INVOICE",
			UnitID:       &it.UnitID,
			DocNo:        sale.InvoiceNo,
			MovementType: "OUT",
			Qty:          it.Qty,
			UnitCost:     costPrice,
			BatchNumber:  it.BatchNumber,
			ExpiredDate:  it.ExpiredDate,
			Notes:        fmt.Sprintf("Penjualan Faktur: %s (dari SO: %s)", sale.InvoiceNo, so.OrderNo),
			CreatedBy:    userID,
			RespectHold:  true,
		})
		if errMut != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Gagal mutasi stok FEFO: "+errMut.Error(), nil)
			return
		}

		if len(deductedBatches) > 0 {
			for _, db := range deductedBatches {
				proportion := 1.0
				if it.Qty > 0 {
					proportion = db.Qty / it.Qty
				}
				itemDisc := it.Discount * proportion
				itemTotal := (db.Qty * it.UnitPrice) - itemDisc
				itemCost := costPrice
				if db.CostPrice > 0 {
					itemCost = db.CostPrice
				}
				saleItem := models.SaleItem{
					SaleID:      sale.ID,
					ProductID:   it.ProductID,
					UnitID:      it.UnitID,
					UnitWeight:  it.UnitWeight,
					Qty:         db.Qty,
					UnitPrice:   it.UnitPrice,
					CostPrice:   itemCost,
					Discount:    itemDisc,
					TotalAmount: itemTotal,
					BatchNumber: db.BatchNumber,
					ExpiredDate: db.ExpiredDate,
				}
				tx.Create(&saleItem)
			}
		} else {
			batchNo := ""
			var expDate *time.Time
			if mutBal != nil {
				batchNo = mutBal.BatchNumber
				expDate = mutBal.ExpiredDate
			}

			saleItem := models.SaleItem{
				SaleID:      sale.ID,
				ProductID:   it.ProductID,
				UnitID:      it.UnitID,
				Qty:         it.Qty,
				UnitPrice:   it.UnitPrice,
				CostPrice:   costPrice,
				Discount:    it.Discount,
				TotalAmount: it.TotalAmount,
				BatchNumber: batchNo,
				ExpiredDate: expDate,
			}
			tx.Create(&saleItem)
		}
	}

	// If DP was paid on Sales Order, create a SalePayment record
	if effectivePaid > 0 {
		sp := models.SalePayment{
			SaleID:      sale.ID,
			Method:      "DP_SO",
			Amount:      effectivePaid,
			ReferenceNo: so.OrderNo,
		}
		tx.Create(&sp)
	}

	// Automated Double-entry Accounting Journal
	var journalEntries []services.JournalEntryParam

	// 1. Debit: If DP was used, clear Uang Muka Penjualan / DP (2-1200)
	if effectivePaid > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "2-1200", // Uang Muka Penjualan / DP
			Debit:       effectivePaid,
			Credit:      0,
			Description: fmt.Sprintf("Pemotongan DP SO %s untuk Faktur %s", so.OrderNo, sale.InvoiceNo),
		})
	}

	// Resolve accounts from setting
	salesDiscAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
	salesIncomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
	receivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	taxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")

	var itemDiscounts float64
	for _, it := range so.Items {
		itemDiscounts += it.Discount
	}
	totalDiscount := math.Round(math.Max(0, itemDiscounts+sale.Discount)*100) / 100
	taxCredit := math.Round(math.Max(0, sale.TaxAmount)*100) / 100
	if taxCredit > effectivePaid+remainingAmount+totalDiscount {
		taxCredit = math.Round((effectivePaid+remainingAmount+totalDiscount)*100) / 100
	}

	// 2. Debit: Remaining Piutang Usaha
	if remainingAmount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: receivableAcc, // Piutang Usaha
			Debit:       remainingAmount,
			Credit:      0,
			Description: fmt.Sprintf("Piutang Penjualan Faktur %s (SO: %s)", sale.InvoiceNo, so.OrderNo),
		})
	}

	// 2b. Debit: Akun Penampung Potongan Penjualan (POTONGAN PENJUALAN) jika ada diskon
	if totalDiscount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: salesDiscAcc,
			Debit:       totalDiscount,
			Credit:      0,
			Description: fmt.Sprintf("Potongan Penjualan Faktur %s", sale.InvoiceNo),
		})
	}

	// 3. Kredit: Pendapatan Penjualan (sebelum diskon)
	grossSales := math.Round(math.Max(0, effectivePaid+remainingAmount+totalDiscount-taxCredit)*100) / 100
	journalEntries = append(journalEntries, services.JournalEntryParam{
		AccountCode: salesIncomeAcc, // Pendapatan Penjualan
		Debit:       0,
		Credit:      grossSales,
		Description: fmt.Sprintf("Pendapatan Penjualan Faktur %s", sale.InvoiceNo),
	})

	// 4. Kredit: PPN Keluaran
	if taxCredit > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: taxAcc, // Utang PPN Keluaran
			Debit:       0,
			Credit:      taxCredit,
			Description: fmt.Sprintf("PPN Keluaran Faktur %s", sale.InvoiceNo),
		})
	}

	// 5. Debit HPP & Kredit Persediaan (FEFO)
	if totalCOGS > 0 {
		journalEntries = append(journalEntries,
			services.JournalEntryParam{
				AccountCode: "5-1000", // Beban Pokok Penjualan
				Debit:       totalCOGS,
				Credit:      0,
				Description: fmt.Sprintf("HPP Penjualan Faktur %s", sale.InvoiceNo),
			},
			services.JournalEntryParam{
				AccountCode: services.InventoryAccountCode(tx, companyID), // Persediaan Obat
				Debit:       0,
				Credit:      totalCOGS,
				Description: fmt.Sprintf("Pengurangan Persediaan Obat Faktur %s", sale.InvoiceNo),
			},
		)
	}

	_, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        time.Now(),
		RefType:     "SALE",
		RefNo:       sale.InvoiceNo,
		Description: fmt.Sprintf("Jurnal Faktur Penjualan %s (dari SO %s)", sale.InvoiceNo, so.OrderNo),
		CreatedBy:   userID,
		Entries:     journalEntries,
	})
	if errJ != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal transaksi penjualan: "+errJ.Error(), nil)
		return
	}

	// Update SO status to SELESAI and link Invoice ID
	so.Status = "SELESAI"
	so.ProcessStatus = "Selesai (Faktur Diterbitkan)"
	so.SaleInvoiceID = &sale.ID
	if err := tx.Save(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status SO ke SELESAI", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Faktur Penjualan berhasil dibuat dan stok dikeluarkan sesuai aturan FEFO", sale)
}

func (h *SalesHandler) DeleteSalesOrder(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak memiliki wewenang untuk menghapus pesanan penjualan.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	tx := database.DB.Begin()
	var so models.SalesOrder
	if err := tx.Scopes(salesOwnOrders(c)).Where("id = ? AND company_id = ?", id, companyID).First(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.Status == "SELESAI" || so.Status == "COMPLETED" || so.ProcessStatus == "Selesai" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Pesanan Penjualan sudah selesai. Transaksi yang sudah selesai tidak dapat dihapus.", nil)
		return
	}
	if so.Status == "CANCELLED" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Pesanan "+so.OrderNo+" yang dibatalkan disimpan sebagai riwayat dan tidak dapat dihapus. Pesanan ini bisa diubah dan diisi item baru.", nil)
		return
	}
	if msg := salesOrderLockMsg(tx, &so); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if so.Status == "DIKIRIM" || so.Status == "DITERIMA" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Barang pesanan ini sudah dikirim ke pelanggan (stok & jurnal sudah tercatat), sehingga tidak dapat dihapus.", nil)
		return
	}
	var dpCount int64
	tx.Model(&models.CustomerPaymentDetail{}).Where("sales_order_id = ?", so.ID).Count(&dpCount)
	if so.PaidAmount > 0 || dpCount > 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Pesanan Penjualan sudah menerima DP / pembayaran. Hapus pembayarannya di menu Bayar Piutang terlebih dahulu.", nil)
		return
	}
	var linkedSales []models.Sale
	tx.Where("company_id = ? AND sales_order_id = ?", companyID, so.ID).Find(&linkedSales)
	for _, sl := range linkedSales {
		if sl.Status != "MENUNGGU_PENGIRIMAN" || sl.PaidAmount > 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest,
				fmt.Sprintf("Pesanan Penjualan sudah dibuatkan faktur %s (status %s), sehingga tidak dapat dihapus.", sl.InvoiceNo, sl.Status), nil)
			return
		}
		var payCount int64
		tx.Model(&models.CustomerPaymentDetail{}).Where("sale_id = ?", sl.ID).Count(&payCount)
		if payCount > 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Faktur %s dari pesanan ini sudah memiliki pembayaran. Hapus pembayarannya terlebih dahulu.", sl.InvoiceNo), nil)
			return
		}
	}
	// Faktur yang masih menunggu pengiriman (stok belum keluar) ikut dihapus agar tidak tertinggal tanpa SO
	for _, sl := range linkedSales {
		tx.Where("sale_id = ?", sl.ID).Delete(&models.SaleItem{})
		tx.Where("sale_id = ?", sl.ID).Delete(&models.SalePayment{})
		if err := tx.Delete(&sl).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus faktur dari pesanan", err.Error())
			return
		}
	}

	tx.Where("sales_order_id = ?", so.ID).Delete(&models.SalesOrderItem{})
	if err := tx.Delete(&so).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus SO", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Pesanan penjualan berhasil dihapus", nil)
}

// ==========================================
// 2. SALES INVOICES & POS CASHIER
// ==========================================

func (h *SalesHandler) GetSales(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	saleType := c.Query("type")

	query := database.DB.Scopes(branchScope(c, "sales.branch_id")).Where("sales.company_id = ?", companyID)
	if s := queryScope(c); s != nil {
		query = query.Where(s.sale("sales"))
	}

	// Filter sumber jika diminta (semua, direct, so)
	// SO otomatis (sumber FAKTUR) tetap dihitung faktur langsung
	if source := c.Query("source"); source == "direct" {
		query = query.Where("(sales.sales_order_id IS NULL OR EXISTS (SELECT 1 FROM sales_orders so WHERE so.id = sales.sales_order_id AND so.source = 'FAKTUR'))")
	} else if source == "so" {
		query = query.Where("sales.sales_order_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM sales_orders so WHERE so.id = sales.sales_order_id AND so.source = 'FAKTUR')")
	}

	if search := c.Query("search"); search != "" {
		query = query.Joins("LEFT JOIN customers ON customers.id = sales.customer_id").
			Where("sales.invoice_no ILIKE ? OR customers.name ILIKE ? OR customers.code ILIKE ? OR sales.notes ILIKE ? OR sales.tax_invoice_no ILIKE ? OR sales.customer_sp_number ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		query = query.Where("sales.warehouse_id = ?", warehouseID)
	}

	if customerID := c.Query("customer_id"); customerID != "" && customerID != "all" {
		query = query.Where("sales.customer_id = ?", customerID)
	}

	switch c.Query("has_tax_invoice") {
	case "true":
		query = query.Where("COALESCE(TRIM(sales.tax_invoice_no), '') <> ''")
	case "false":
		query = query.Where("COALESCE(TRIM(sales.tax_invoice_no), '') = ''")
	}
	if c.Query("exclude_cancelled") == "true" {
		query = query.Where("sales.status <> 'CANCELLED'")
	}

	if hasDebt := c.Query("has_debt"); hasDebt == "true" {
		query = query.Where("sales.remaining_amount > 0")
	} else { // saldo awal piutang hanya tampil di daftar tagihan, bukan daftar penjualan
		query = query.Where("NOT sales.is_opening")
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("sales.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("sales.date <= ?", inclusiveEndDate(endDate))
	}

	if saleType != "" && saleType != "Semua" {
		query = query.Where("sales.type = ?", saleType)
	}
	// channel=KASIR: hanya transaksi menu Kasir; channel=non_kasir: daftar Penjualan tanpa transaksi kasir
	switch c.Query("channel") {
	case "KASIR", "kasir":
		query = query.Where("sales.channel = ?", "KASIR")
	case "non_kasir":
		query = query.Where("COALESCE(sales.channel, '') <> ?", "KASIR")
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	switch strings.ToLower(sortBy) {
	case "no_transaksi", "invoice_no", "code", "kode":
		query = query.Order("sales.invoice_no " + sortDir)
	case "pelanggan", "customer", "name", "nama":
		query = query.Joins("LEFT JOIN customers ON customers.id = sales.customer_id").Order("customers.name " + sortDir)
	case "total":
		query = query.Order("sales.total_amount " + sortDir)
	case "created_at", "waktu_input", "terbaru":
		query = query.Order("sales.created_at " + sortDir)
	default:
		query = query.Order("sales.created_at " + sortDir + ", sales.date " + sortDir)
	}

	var sales []models.Sale
	if err := query.Preload("Customer").
		Preload("Warehouse").
		Preload("OriginPurchase.Supplier").
		Preload("SalesRep").
		Preload("SalesOrder").Preload("SalesOrder.User").
		Preload("AdminApprover").
		Preload("WarehouseShipper").
		Preload("User").
		Preload("User.Roles").
		Preload("Modifier").
		Preload("Modifier.Roles").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("Payments.EMoney").
		Find(&sales).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar faktur penjualan", err.Error())
		return
	}

	revised := ffRevisedSales(companyID)
	for i := range sales {
		sales[i].IsRevised = sales[i].FulfillmentStatus != "" && revised[sales[i].ID]
	}
	fillSaleTimes(sales)

	utils.SendSuccess(c, "Daftar faktur penjualan & transaksi kasir", sales)
}

func (h *SalesHandler) GetSale(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("OriginPurchase.Supplier").
		Preload("SalesRep").
		Preload("SalesOrder").
		Preload("AdminApprover").
		Preload("WarehouseShipper").
		Preload("User").
		Preload("User.Roles").
		Preload("Modifier").
		Preload("Modifier.Roles").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("Payments.EMoney").
		First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	for i := range sale.Items {
		attachStock(sale.Items[i].Product, sale.WarehouseID, sale.ID)
	}
	utils.SendSuccess(c, "Detail faktur penjualan", sale)
}

// PrintSaleInvoice marks the invoice as printed (ONLY ALLOWED ONCE per regulation)
func (h *SalesHandler) PrintSaleInvoice(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("SalesRep").
		Preload("User").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("Payments.EMoney").
		First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	// Alur picking: faktur ASLI dicetak Checker setelah lulus cek (lewat Stasiun Cetak).
	// Admin hanya boleh cetak ulang bertanda SALINAN dengan alasan.
	// Pengecualian: nota lama yang sudah SIAP_KIRIM sebelum aturan ini & belum pernah dicetak → cetak asli biasa.
	if sale.FulfillmentStatus != "" && !(sale.FulfillmentStatus == ffReady && !sale.IsPrinted) {
		var req struct {
			Copy   bool   `json:"copy"`
			Reason string `json:"reason"`
		}
		_ = c.ShouldBindJSON(&req)
		if !sale.IsPrinted {
			utils.SendError(c, http.StatusForbidden, "Faktur asli dicetak oleh Checker setelah lulus cek (HP Checker → Cetak Faktur). Admin hanya dapat mencetak SALINAN setelah faktur asli dicetak.", nil)
			return
		}
		if !isFulfillmentAdmin(c) {
			utils.SendError(c, http.StatusForbidden, "Cetak ulang (SALINAN) hanya oleh Admin", nil)
			return
		}
		if !req.Copy || strings.TrimSpace(req.Reason) == "" {
			utils.SendError(c, http.StatusBadRequest, "Faktur asli sudah dicetak. Cetak ulang sebagai SALINAN wajib diisi alasannya.", nil)
			return
		}
		now := time.Now()
		database.DB.Exec("UPDATE sales SET print_count = COALESCE(print_count, 0) + 1, updated_at = ? WHERE id = ?", now, sale.ID)
		reason := strings.TrimSpace(req.Reason)
		who := ffUserName(userID)
		ffLog(database.DB, companyID, sale.ID, nil, "ADMIN", "REPRINT", "", "", 0, "Cetak SALINAN oleh "+who+": "+reason, userID)
		database.DB.Create(&models.AuditLog{
			CompanyID: companyID, UserID: userID, Category: "TRANSAKSI", Action: "CETAK SALINAN", Entity: "PENJUALAN",
			EntityID: sale.ID.String(), DocNo: sale.InvoiceNo, Status: "Sukses", IPAddress: c.ClientIP(), CreatedAt: now,
			Description: fmt.Sprintf("Cetak SALINAN faktur %s ke-%d oleh %s. Alasan: %s", sale.InvoiceNo, sale.PrintCount+1, who, reason),
		})
		utils.SendSuccess(c, "SALINAN dicatat", gin.H{"copy_no": sale.PrintCount + 1, "printed_by": who, "printed_at": now, "reason": reason})
		return
	}

	// Cek apakah sudah pernah dicetak sebelumnya (hanya boleh 1 kali)
	if sale.IsPrinted || sale.PrintCount > 0 {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"message": "Faktur penjualan ini sudah pernah dicetak sebelumnya! Berdasarkan regulasi CDOB / Farmasi, cetak faktur asli hanya diperbolehkan 1 kali.",
			"data": gin.H{
				"is_printed":  sale.IsPrinted,
				"print_count": sale.PrintCount,
				"printed_at":  sale.PrintedAt,
				"invoice_no":  sale.InvoiceNo,
			},
		})
		return
	}

	// Update status cetak
	now := time.Now()
	sale.IsPrinted = true
	sale.PrintCount = 1
	sale.PrintedAt = &now
	sale.PrintedBy = &userID

	if err := database.DB.Model(&models.Sale{}).Where("id = ?", sale.ID).Updates(map[string]interface{}{
		"is_printed":  true,
		"print_count": 1,
		"printed_at":  &now,
		"printed_by":  userID,
	}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status cetak faktur", err.Error())
		return
	}

	utils.SendSuccess(c, "Faktur berhasil ditandai telah dicetak", sale)
}

// GetSalePrintData returns formatted printable dot-matrix data matching PBF standard
func (h *SalesHandler) GetSalePrintData(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("SalesRep").
		Preload("User").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("Payments.EMoney").
		First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	// Company info matching reference dot-matrix photo
	var company models.Company
	database.DB.First(&company, companyID)
	companyInfo := unitPrintInfo(database.DB, &company, sale.BranchID)

	// Alur picking: keterangan revisi otomatis + siapa yang mencetak faktur asli
	var revisionNotes []string
	printedByName := ""
	if sale.FulfillmentStatus != "" {
		revisionNotes = ffRevisionNotes(sale.ID)
		if sale.PrintedBy != nil {
			printedByName = ffUserName(*sale.PrintedBy)
		}
	}
	if revisionNotes == nil {
		revisionNotes = []string{}
	}
	utils.SendSuccess(c, "Data cetak faktur", gin.H{
		"sale":            sale,
		"company":         companyInfo,
		"revision_notes":  revisionNotes,
		"printed_by_name": printedByName,
		"via_checker":     sale.FulfillmentStatus != "",
	})
}

type CheckoutPayment struct {
	Method      string     `json:"method" binding:"required"`
	BankID      *uuid.UUID `json:"bank_id"`
	EMoneyID    *uuid.UUID `json:"e_money_id"`
	AccountID   *uuid.UUID `json:"account_id"` // akun kas/bank khusus pembayaran ini
	Amount      float64    `json:"amount" binding:"required"`
	ReferenceNo string     `json:"reference_no"`
}

type CheckoutItem struct {
	ProductID   uuid.UUID  `json:"product_id" binding:"required"`
	UnitID      uuid.UUID  `json:"unit_id" binding:"required"`
	Qty         float64    `json:"qty" binding:"required"`
	UnitPrice   float64    `json:"unit_price" binding:"required"`
	Discount    float64    `json:"discount"`
	BatchNumber string     `json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date"`
	// Diisi bila item ini ditebus lewat promo Tebus Murah (harga diambil dari promo)
	TebusMurahID *uuid.UUID `json:"tebus_murah_id"`
}

type CheckoutRequest struct {
	ID                  *uuid.UUID `json:"id"`
	WarehouseID         uuid.UUID  `json:"warehouse_id" binding:"required"`
	CustomerID          *uuid.UUID `json:"customer_id"`
	SalesOrderID        *uuid.UUID `json:"sales_order_id"`
	SalesRepID          *uuid.UUID `json:"sales_rep_id"`
	Type                string     `json:"type"`    // POS, BACKOFFICE, MARKETPLACE
	Channel             string     `json:"channel"` // KASIR bila dari menu Kasir
	TaxPercent          float64    `json:"tax_percent"`
	TaxInclude          bool       `json:"tax_include"`
	Discount            float64    `json:"discount"`
	DiscountPercent     float64    `json:"discount_percent"`
	NotaDiscountPercent float64    `json:"nota_discount_percent"`
	ShippingFee         float64    `json:"shipping_fee"`
	Notes               string     `json:"notes"`
	CustomerSPNumber    string     `json:"customer_sp_number"`
	CustomerSPDate      *time.Time `json:"customer_sp_date"`
	DeliveryDate        *time.Time `json:"delivery_date"`
	CustomerSPType      string     `json:"customer_sp_type"`
	PBFOriginInvoiceNo  string     `json:"pbf_origin_invoice_no"`
	OriginPurchaseID    *uuid.UUID `json:"origin_purchase_id"`
	TaxInvoiceNo        string     `json:"tax_invoice_no"`
	DeliveryMethod      string     `json:"delivery_method"`
	DeliveryOrderNo     string     `json:"delivery_order_no"`
	DueDate             *time.Time `json:"due_date"`
	InvoiceDate         *time.Time `json:"invoice_date"`
	CashAccountID       *uuid.UUID `json:"cash_account_id"`
	PaidAmount          float64    `json:"paid_amount"`
	TenderMethod        string     `json:"tender_method"`
	ComputerName        string     `json:"computer_name"`
	// Promosi: nil = default (Kasir/POS otomatis pakai Diskon Periode, Faktur tidak)
	ApplyPeriodicDiscount *bool             `json:"apply_periodic_discount"`
	RedeemPoints          float64           `json:"redeem_points"` // point pelanggan yang ditukar jadi potongan
	Items                 []CheckoutItem    `json:"items" binding:"required"`
	Payments              []CheckoutPayment `json:"payments"`
}

func (h *SalesHandler) CreateSale(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak dapat membuat transaksi penjualan langsung. Proses ini dilakukan oleh Admin / Kasir.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data transaksi penjualan / kasir tidak valid", err.Error())
		return
	}

	if len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Barang penjualan tidak boleh kosong", nil)
		return
	}

	if st, msg := kasirRetailOnly(req.Channel, req.Items); st != 0 {
		utils.SendError(c, st, msg, nil)
		return
	}

	tx := database.DB.Begin()

	invNo, err := services.GenerateDocNumber(tx, companyID, "SI")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor faktur penjualan", err.Error())
		return
	}

	saleType := "POS"
	if req.Type != "" {
		saleType = req.Type
	}

	var custID uuid.UUID
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		custID = *req.CustomerID
	} else {
		// Kasir retail / POS: jika pelanggan dikosongi, otomatis gunakan pelanggan default "KASIR"
		custID = resolveKasirCustomer(tx, companyID)
	}

	// Promosi (Tebus Murah, Diskon Periode) & tukar point — potongan masuk ke req.Discount
	promo, promoStatus, promoMsg := applySalePromotions(tx, companyID, &req, saleType, custID, uuid.Nil, time.Now())
	if promoStatus != 0 {
		tx.Rollback()
		utils.SendError(c, promoStatus, promoMsg, nil)
		return
	}

	if req.Discount < 0 || req.ShippingFee < 0 || req.TaxPercent < 0 || req.PaidAmount < 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Diskon, ongkir, pajak, dan jumlah bayar tidak boleh negatif", nil)
		return
	}
	var subtotal float64
	for _, it := range req.Items {
		if it.Qty <= 0 || it.UnitPrice < 0 || it.Discount < 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Qty harus lebih dari 0, serta harga jual dan diskon item tidak boleh negatif", nil)
			return
		}
		subtotal += (it.Qty * it.UnitPrice) - it.Discount
	}

	// Kasir dan POS hanya menjual satuan terkecil (eceran). Dus / box hanya lewat Faktur Penjualan.
	if retailSale := strings.EqualFold(strings.TrimSpace(req.Channel), "KASIR") || (saleType == "POS" && !strings.EqualFold(strings.TrimSpace(req.Channel), "FAKTUR")); retailSale {
		ids := make([]uuid.UUID, 0, len(req.Items))
		for _, it := range req.Items {
			ids = append(ids, it.ProductID)
		}
		var prods []struct {
			ID         uuid.UUID
			Name       string
			BaseUnitID *uuid.UUID
		}
		if err := tx.Table("products").Select("id, name, base_unit_id").Where("id IN ? AND company_id = ?", ids, companyID).Scan(&prods).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa satuan item", err.Error())
			return
		}
		base := make(map[uuid.UUID]*uuid.UUID, len(prods))
		name := make(map[uuid.UUID]string, len(prods))
		for _, p := range prods {
			base[p.ID], name[p.ID] = p.BaseUnitID, p.Name
		}
		for _, it := range req.Items {
			if b := base[it.ProductID]; b != nil && *b != it.UnitID {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("%s dijual di kasir hanya dalam satuan eceran (satuan terkecil). Satuan box/dus dijual lewat Faktur Penjualan", name[it.ProductID]), nil)
				return
			}
		}
	}

	taxAmount, taxAddOn := salesTax(subtotal-req.Discount, req.TaxPercent, req.TaxInclude)
	totalAmount := subtotal - req.Discount + taxAddOn + req.ShippingFee
	if totalAmount < 0 {
		totalAmount = 0
	}

	var totalPaid float64
	for _, p := range req.Payments {
		if p.Amount < 0 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Nominal pembayaran tidak boleh negatif", nil)
			return
		}
		totalPaid += p.Amount
	}
	if totalPaid == 0 && req.PaidAmount > 0 {
		totalPaid = req.PaidAmount
		method := "CASH"
		if req.TenderMethod != "" {
			method = req.TenderMethod
		}
		req.Payments = append(req.Payments, CheckoutPayment{
			Method:      method,
			Amount:      req.PaidAmount,
			ReferenceNo: "TUNAI",
		})
	}
	isKasir := strings.EqualFold(strings.TrimSpace(req.Channel), "KASIR")
	if isKasir {
		if msg := validateKasirPayment(req.Payments, totalPaid, totalAmount); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
		totalPaid = settleKasirPayment(req.Payments, totalPaid, totalAmount)
	}

	// Kontrol CDOB PBF (faktur penjualan non-kasir)
	if !isKasir && saleType != "POS" {
		newCredit := math.Max(0, totalAmount-totalPaid)
		if req.SalesOrderID != nil {
			newCredit = 0 // plafon sudah diperiksa saat pesanan dibuat
		}
		lines := make([]saleLine, 0, len(req.Items))
		for _, it := range req.Items {
			lines = append(lines, saleLine{ProductID: it.ProductID, Qty: it.Qty, UnitPrice: it.UnitPrice, Discount: it.Discount})
		}
		if msg := checkPBFSale(tx, companyID, custID, lines, req.CustomerSPType, req.CustomerSPNumber, newCredit, nil); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
	}

	// Regulasi eceran: obat keras wajib resep (unit Apotek), golongan lebih ketat hanya lewat Resep Dokter
	var rxDocs []uuid.UUID
	if req.ID != nil {
		rxDocs = append(rxDocs, *req.ID)
	}
	if req.SalesOrderID != nil {
		rxDocs = append(rxDocs, *req.SalesOrderID)
	}
	if msg := checkRetailRx(tx, companyID, custID, saleType == "POS", req.Items, rxDocs...); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	var changeAmount, remainingAmount float64
	paymentStatus := "UNPAID"

	if totalPaid >= totalAmount {
		paymentStatus = "PAID"
		changeAmount = totalPaid - totalAmount
		remainingAmount = 0
	} else if totalPaid > 0 {
		paymentStatus = "PARTIAL"
		changeAmount = 0
		remainingAmount = totalAmount - totalPaid
	} else {
		paymentStatus = "UNPAID"
		changeAmount = 0
		remainingAmount = totalAmount
	}

	saleDate := time.Now()
	if req.InvoiceDate != nil {
		saleDate = *req.InvoiceDate
	}
	saleDueDate := time.Now().AddDate(0, 0, 14)
	if req.DueDate != nil {
		saleDueDate = *req.DueDate
	}

	spNumber := req.CustomerSPNumber
	if spNumber == "" {
		if spNo, err := services.GenerateDocNumber(tx, companyID, "SP"); err == nil && spNo != "" {
			spNumber = spNo
		} else {
			cleanNo := strings.TrimPrefix(invNo, "INV/")
			cleanNo = strings.TrimPrefix(cleanNo, "POS/")
			cleanNo = strings.TrimPrefix(cleanNo, "SO/")
			spNumber = fmt.Sprintf("SP/%s", cleanNo)
		}
	}
	spDate := req.CustomerSPDate
	if spDate == nil {
		nowSpDate := time.Now()
		spDate = &nowSpDate
	}
	spType := req.CustomerSPType
	if spType == "" {
		spType = "REGULER"
	}

	saleDeliveryMethod := "DIKIRIM"
	if strings.ToUpper(req.DeliveryMethod) == "DIAMBIL" {
		saleDeliveryMethod = "DIAMBIL"
	} else if req.DeliveryMethod == "" && saleType == "POS" {
		saleDeliveryMethod = "DIAMBIL"
	}

	sale := models.Sale{
		CompanyID:      companyID,
		BranchID:       branchID,
		WarehouseID:    req.WarehouseID,
		CustomerID:     custID,
		SalesOrderID:   req.SalesOrderID,
		SalesRepID:     req.SalesRepID,
		InvoiceNo:      invNo,
		Date:           saleDate,
		DueDate:        saleDueDate,
		DeliveryMethod: saleDeliveryMethod,
		DeliveryDate: func() *time.Time {
			if req.DeliveryDate != nil {
				return req.DeliveryDate
			}
			return req.CustomerSPDate
		}(),
		Type:                saleType,
		Channel:             kasirChannel(isKasir),
		Status:              "POSTED",
		PaymentStatus:       paymentStatus,
		Subtotal:            subtotal,
		TaxPercent:          req.TaxPercent,
		TaxInclude:          req.TaxInclude,
		TaxAmount:           taxAmount,
		Discount:            req.Discount,
		DiscountPercent:     req.DiscountPercent,
		NotaDiscountPercent: req.NotaDiscountPercent,
		ShippingFee:         req.ShippingFee,
		TotalAmount:         totalAmount,
		PaidAmount:          totalPaid - changeAmount,
		ChangeAmount:        changeAmount,
		RemainingAmount:     remainingAmount,
		Notes:               req.Notes,
		PromoCode:           promo.PromoCode,
		PromoPercent:        promo.PromoPercent,
		PromoDiscount:       promo.PromoDiscount,
		PointsRedeemed:      promo.PointsRedeemed,
		PointDiscount:       promo.PointDiscount,
		CustomerSPNumber:    spNumber,
		CustomerSPDate:      spDate,
		CustomerSPType:      spType,
		PBFOriginInvoiceNo:  req.PBFOriginInvoiceNo,
		OriginPurchaseID:    req.OriginPurchaseID,
		TaxInvoiceNo:        req.TaxInvoiceNo,
		DeliveryOrderNo:     req.DeliveryOrderNo,
		ComputerName:        getComputerName(c, req.ComputerName),
		CreatedBy:           userID,
	}

	if req.ID != nil && *req.ID != uuid.Nil {
		sale.ID = *req.ID
	}

	// Point yang didapat dari nilai belanja (tanpa ongkir)
	pointSetting, pointEnabled := loadPointSetting(tx, companyID)
	sale.PointsEarned = pointsEarnedFor(tx, companyID, custID, pointSetting, pointEnabled, totalAmount-req.ShippingFee, saleDate)

	// PBF: nota non-kasir masuk alur picking & pengecekan HP; stok & jurnal dibukukan saat checker lulus
	// Faktur dari menu Faktur Penjualan (channel FAKTUR) tetap lewat picking walau type-nya POS (no. SP kosong)
	isFaktur := strings.EqualFold(strings.TrimSpace(req.Channel), "FAKTUR")
	useFulfillment := !isKasir && (saleType != "POS" || isFaktur) && fulfillmentEnabled(tx, companyID)
	if useFulfillment {
		sale.Status = "MENUNGGU_PENGIRIMAN"
		sale.FulfillmentStatus = ffWaitPick
		sale.FulfillmentCashAccount = resolveSaleCashAccountCode(tx, req, saleType)
	}

	if err := tx.Create(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan penjualan", err.Error())
		return
	}

	if useFulfillment {
		if status, msg := saveUnpostedSaleLinesTx(tx, &sale, req); status != 0 {
			tx.Rollback()
			utils.SendError(c, status, msg, nil)
			return
		}
		// Semua order lewat SO: faktur langsung dibuatkan SO di belakangnya
		if err := ffSyncBackingSOTx(tx, &sale, userID); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat SO otomatis", err.Error())
			return
		}
		if !commitTx(c, tx) {
			return
		}
		pushFulfillment(sale.ID, "new_pick", userID, "")
		utils.SendCreated(c, "Nota tersimpan dan masuk antrian picking Gudang. Stok & jurnal dibukukan setelah lulus pengecekan Checker.", sale)
		return
	}

	if status, msg := postSaleLinesTx(tx, &sale, req, saleType, totalPaid, changeAmount, remainingAmount, taxAmount, companyID, branchID, userID); status != 0 {
		tx.Rollback()
		utils.SendError(c, status, msg, nil)
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Transaksi kasir / penjualan berhasil disimpan dan diposting", sale)
}

func (h *SalesHandler) UpdateSale(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak dapat mengubah faktur penjualan. Proses ini dilakukan oleh Admin.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	if isCancelledStatus(sale.Status) {
		utils.SendError(c, http.StatusBadRequest, "Faktur "+sale.InvoiceNo+" sudah dibatalkan dan terkunci. Ubah pesanannya di menu Pesanan Penjualan.", nil)
		return
	}

	// Transaksi kasir (POS) yang sudah diposting boleh diubah: posting lama dibatalkan lalu diposting ulang
	if sale.Status == "POSTED" && sale.Type == "POS" {
		updatePostedCashierSale(c, &sale)
		return
	}

	if sale.Status == "POSTED" || sale.Status == "SELESAI" || sale.Status == "DIKIRIM" {
		utils.SendError(c, http.StatusBadRequest, "Faktur Penjualan sudah selesai/diposting. Transaksi yang sudah selesai tidak dapat diedit.", nil)
		return
	}
	switch sale.FulfillmentStatus {
	case ffPicking, ffWaitChk, ffChecking:
		utils.SendError(c, http.StatusBadRequest, "Nota sedang diproses Gudang/Checker ("+sale.FulfillmentStatus+"). Edit setelah dikembalikan, atau minta picker Lapor Stok Kurang.", nil)
		return
	}

	var req struct {
		WarehouseID         *uuid.UUID `json:"warehouse_id"`
		CustomerID          *uuid.UUID `json:"customer_id"`
		SalesRepID          *uuid.UUID `json:"sales_rep_id"`
		Notes               string     `json:"notes"`
		TaxPercent          float64    `json:"tax_percent"`
		TaxInclude          bool       `json:"tax_include"`
		Discount            float64    `json:"discount"`
		DiscountPercent     float64    `json:"discount_percent"`
		NotaDiscountPercent float64    `json:"nota_discount_percent"`
		ShippingFee         float64    `json:"shipping_fee"`
		PaidAmount          float64    `json:"paid_amount"`
		DeliveryDate        *time.Time `json:"delivery_date"`
		DeliveryMethod      string     `json:"delivery_method"`
		DueDate             *time.Time `json:"due_date"`
		CustomerSPNumber    string     `json:"customer_sp_number"`
		CustomerSPDate      *time.Time `json:"customer_sp_date"`
		CustomerSPType      string     `json:"customer_sp_type"`
		PBFOriginInvoiceNo  string     `json:"pbf_origin_invoice_no"`
		OriginPurchaseID    *uuid.UUID `json:"origin_purchase_id"`
		TaxInvoiceNo        string     `json:"tax_invoice_no"`
		DeliveryOrderNo     string     `json:"delivery_order_no"`
		ComputerName        string     `json:"computer_name"`
		Items               []struct {
			ProductID   uuid.UUID  `json:"product_id"`
			UnitID      uuid.UUID  `json:"unit_id"`
			Qty         float64    `json:"qty"`
			UnitPrice   float64    `json:"unit_price"`
			Discount    float64    `json:"discount"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data update tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()

	heldBefore, errHeld := services.SaleBaseQty(tx, sale.ID)
	if errHeld != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errHeld.Error())
		return
	}
	if req.WarehouseID != nil && *req.WarehouseID != uuid.Nil {
		if *req.WarehouseID != sale.WarehouseID {
			heldBefore = nil // pindah gudang: semua obat diperiksa di gudang baru
		}
		sale.WarehouseID = *req.WarehouseID
	}
	custChanged := req.CustomerID != nil && *req.CustomerID != uuid.Nil && *req.CustomerID != sale.CustomerID
	oldRemaining := sale.RemainingAmount
	if custChanged {
		sale.CustomerID = *req.CustomerID
	}
	if req.SalesRepID != nil {
		sale.SalesRepID = req.SalesRepID
	}
	sale.SalesRepID = models.SalesForDoc(database.DB, sale.CustomerID, sale.SalesRepID, custChanged)
	sale.Notes = req.Notes
	sale.TaxPercent = req.TaxPercent
	sale.TaxInclude = req.TaxInclude
	sale.Discount = req.Discount
	sale.DiscountPercent = req.DiscountPercent
	sale.NotaDiscountPercent = req.NotaDiscountPercent
	sale.ShippingFee = req.ShippingFee
	if req.DeliveryDate != nil {
		sale.DeliveryDate = req.DeliveryDate
	} else if req.CustomerSPDate != nil {
		sale.DeliveryDate = req.CustomerSPDate
	}
	if req.DueDate != nil {
		sale.DueDate = *req.DueDate
	}
	if req.CustomerSPNumber != "" {
		sale.CustomerSPNumber = req.CustomerSPNumber
	}
	if req.CustomerSPDate != nil {
		sale.CustomerSPDate = req.CustomerSPDate
	}
	if req.CustomerSPType != "" {
		sale.CustomerSPType = req.CustomerSPType
	}
	if req.PBFOriginInvoiceNo != "" {
		sale.PBFOriginInvoiceNo = req.PBFOriginInvoiceNo
	}
	if req.OriginPurchaseID != nil {
		sale.OriginPurchaseID = req.OriginPurchaseID
	}
	if req.TaxInvoiceNo != "" {
		sale.TaxInvoiceNo = req.TaxInvoiceNo
	}
	if strings.ToUpper(req.DeliveryMethod) == "DIAMBIL" || strings.ToUpper(req.DeliveryMethod) == "DIKIRIM" {
		sale.DeliveryMethod = strings.ToUpper(req.DeliveryMethod)
	}
	if req.DeliveryOrderNo != "" {
		sale.DeliveryOrderNo = req.DeliveryOrderNo
	}

	userID := c.MustGet("user_id").(uuid.UUID)
	sale.UpdatedBy = &userID
	sale.ComputerName = getComputerName(c, req.ComputerName)

	if len(req.Items) > 0 {
		var oldItems, newItems []models.SaleItem
		tx.Where("sale_id = ?", sale.ID).Order("created_at").Find(&oldItems)
		tx.Where("sale_id = ?", sale.ID).Delete(&models.SaleItem{})
		var subtotal float64
		for _, it := range req.Items {
			lineTot := (it.Qty * it.UnitPrice) - it.Discount
			subtotal += lineTot
			item := models.SaleItem{
				SaleID:      sale.ID,
				ProductID:   it.ProductID,
				UnitID:      it.UnitID,
				Qty:         it.Qty,
				UnitPrice:   it.UnitPrice,
				Discount:    it.Discount,
				TotalAmount: lineTot,
				BatchNumber: it.BatchNumber,
				ExpiredDate: it.ExpiredDate,
			}
			tx.Create(&item)
			newItems = append(newItems, item)
		}
		if sale.FulfillmentStatus != "" {
			ffLogItemEdits(tx, companyID, sale.ID, oldItems, newItems, userID)
		}
		taxAmount, taxAddOn := salesTax(subtotal-req.Discount, req.TaxPercent, req.TaxInclude)
		totalAmount := subtotal - req.Discount + taxAddOn + req.ShippingFee
		sale.Subtotal = subtotal
		sale.TaxAmount = taxAmount
		sale.TotalAmount = totalAmount
		sale.RemainingAmount = math.Max(0, totalAmount-sale.PaidAmount)
	}

	// Nota alur picking yang diedit Admin kembali ke antrian picking dari awal
	requeued := sale.FulfillmentStatus == ffRevise
	if sale.FulfillmentStatus == ffRevise || sale.FulfillmentStatus == ffWaitPick {
		tx.Where("sale_id = ?", sale.ID).Delete(&models.SalePick{})
		sale.FulfillmentStatus = ffWaitPick
		sale.PickerID, sale.PickerName, sale.PickStartedAt = nil, "", nil
	}

	if err := tx.Save(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui faktur penjualan", err.Error())
		return
	}
	if msg := checkSaleRules(tx, &sale, creditIncrease(custChanged, oldRemaining, sale.RemainingAmount)); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if holdsStock(sale.FulfillmentStatus) {
		if msg, errHold := checkStockHoldTx(tx, &sale, heldBefore); errHold != nil || msg != "" {
			tx.Rollback()
			if errHold != nil {
				utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa stok", errHold.Error())
			} else {
				utils.SendError(c, http.StatusBadRequest, msg, nil)
			}
			return
		}
	}
	if sale.FulfillmentStatus != "" {
		_ = ffSyncBackingSOTx(tx, &sale, c.MustGet("user_id").(uuid.UUID))
	}
	if !commitTx(c, tx) {
		return
	}
	if requeued {
		pushFulfillment(sale.ID, "new_pick", uuid.Nil, "")
	}

	utils.SendSuccess(c, "Faktur penjualan berhasil diperbarui", sale)
}

func (h *SalesHandler) DeleteSale(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak dapat menghapus faktur penjualan.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	tx := database.DB.Begin()
	var sale models.Sale
	if err := tx.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Items").First(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Faktur penjualan tidak ditemukan", nil)
		return
	}

	if isCancelledStatus(sale.Status) {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Faktur "+sale.InvoiceNo+" sudah dibatalkan, terkunci sebagai riwayat dan tidak dapat dihapus.", nil)
		return
	}
	if sale.Status == "POSTED" || sale.Status == "SELESAI" || sale.Status == "DIKIRIM" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Faktur Penjualan sudah selesai/diposting. Transaksi yang sudah selesai tidak dapat dihapus.", nil)
		return
	}
	switch sale.FulfillmentStatus {
	case ffPicking, ffWaitChk, ffChecking:
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Nota sedang diproses Gudang/Checker ("+sale.FulfillmentStatus+"). Lepas dulu dari menu Picking & Cek Nota sebelum dihapus.", nil)
		return
	}

	var payCount int64
	tx.Model(&models.CustomerPaymentDetail{}).Where("sale_id = ?", sale.ID).Count(&payCount)
	if payCount > 0 {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Faktur ini sudah memiliki pembayaran piutang. Hapus pembayarannya di menu Bayar Piutang terlebih dahulu.", nil)
		return
	}

	// Kembalikan stok hanya sebesar yang benar-benar sudah keluar dengan nomor faktur ini.
	// (Faktur yang masih menunggu pengiriman belum mengurangi stok sama sekali.)
	type netOut struct {
		ProductID uuid.UUID
		Qty       float64
	}
	var outs []netOut
	tx.Table("stock_movements").
		Select("product_id, SUM(CASE WHEN movement_type = 'OUT' THEN qty ELSE -qty END) AS qty").
		Where("company_id = ? AND doc_no = ? AND warehouse_id = ? AND deleted_at IS NULL", companyID, sale.InvoiceNo, sale.WarehouseID).
		Group("product_id").Scan(&outs)
	costOf := map[uuid.UUID]float64{}
	moved, errMoved := services.MovedByDoc(tx, companyID, sale.WarehouseID, sale.InvoiceNo, "OUT")
	if errMoved != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca pergerakan stok", errMoved.Error())
		return
	}
	for _, m := range moved {
		costOf[m.ProductID] = m.Cost
	}
	stockBranch := sale.BranchID
	if stockBranch == uuid.Nil {
		stockBranch = branchID
	}
	for _, o := range outs {
		if o.Qty <= 0.00001 {
			continue
		}
		_, _ = services.MutateStock(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     stockBranch,
			WarehouseID:  sale.WarehouseID,
			ProductID:    o.ProductID,
			DocType:      "SALE_VOID",
			DocNo:        sale.InvoiceNo,
			MovementType: "IN",
			Qty:          o.Qty,
			UnitCost:     costOf[o.ProductID],
			Notes:        fmt.Sprintf("Pembatalan Penjualan: %s", sale.InvoiceNo),
			CreatedBy:    userID,
		})
	}
	deleteExistingJournal(tx, companyID, "SALE", sale.InvoiceNo)
	// Faktur dari SO yang dihapus sebelum dikirim: SO kembali bisa disetujui ulang.
	// SO otomatis (dibuat dari faktur langsung) ikut dihapus.
	if ffIsBackingSO(tx, sale.SalesOrderID) {
		tx.Where("sales_order_id = ?", *sale.SalesOrderID).Delete(&models.SalesOrderItem{})
		tx.Delete(&models.SalesOrder{}, "id = ?", *sale.SalesOrderID)
	} else if sale.SalesOrderID != nil && *sale.SalesOrderID != uuid.Nil {
		tx.Model(&models.SalesOrder{}).
			Where("id = ? AND status = 'APPROVED'", *sale.SalesOrderID).
			Updates(map[string]interface{}{"status": "PENDING", "process_status": "Belum Proses"})
	}
	tx.Where("sale_id = ?", sale.ID).Delete(&models.SaleItem{})
	tx.Where("sale_id = ?", sale.ID).Delete(&models.SalePayment{})
	if err := tx.Delete(&sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus faktur penjualan", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Faktur penjualan berhasil dibatalkan dan dihapus", nil)
}

// ==========================================
// 3. SALES RETURNS (MODE 1 & MODE 2)
// ==========================================

func (h *SalesHandler) GetSalesReturns(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Scopes(branchScope(c, "sales_returns.branch_id")).Where("sales_returns.company_id = ?", companyID)
	if s := queryScope(c); s != nil {
		query = query.Where(s.ret("sales_returns"))
	}

	if search := c.Query("search"); search != "" {
		query = query.Joins("LEFT JOIN customers ON customers.id = sales_returns.customer_id").
			Where("sales_returns.return_no ILIKE ? OR customers.name ILIKE ? OR customers.code ILIKE ? OR sales_returns.reason ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		query = query.Where("sales_returns.warehouse_id = ?", warehouseID)
	}

	if customerID := c.Query("customer_id"); customerID != "" {
		query = query.Where("sales_returns.customer_id = ?", customerID)
	}

	if status := c.Query("status"); status != "" && status != "all" {
		query = query.Where("sales_returns.status = ?", status)
	}

	if settlementStatus := c.Query("settlement_status"); settlementStatus != "" {
		if settlementStatus == "PENDING" {
			query = query.Where("(sales_returns.settlement_status IN ('PENDING', 'PARTIAL') OR sales_returns.settlement_status = '' OR sales_returns.settlement_status IS NULL)")
		} else {
			query = query.Where("sales_returns.settlement_status = ?", settlementStatus)
		}
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("sales_returns.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("sales_returns.date <= ?", inclusiveEndDate(endDate))
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	switch strings.ToLower(sortBy) {
	case "no_transaksi", "return_no":
		query = query.Order("sales_returns.return_no " + sortDir)
	case "pelanggan", "customer":
		query = query.Joins("LEFT JOIN customers ON customers.id = sales_returns.customer_id").Order("customers.name " + sortDir)
	case "total":
		query = query.Order("sales_returns.total_amount " + sortDir)
	default:
		query = query.Order("sales_returns.date " + sortDir)
	}

	var returns []models.SalesReturn
	if err := query.Preload("Customer").
		Preload("Warehouse").
		Preload("Sale").
		Preload("SalesRep").
		Preload("User").
		Preload("WarehouseVerifier").
		Preload("AdminApprover").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("StatusLogs.User").
		Find(&returns).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data retur penjualan", err.Error())
		return
	}
	for i := range returns {
		returns[i].SettleRemaining = salesReturnRemaining(&returns[i])
	}

	utils.SendSuccess(c, "Daftar retur penjualan", returns)
}

func (h *SalesHandler) GetSalesReturn(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("SalesRep").
		Preload("Sale").
		Preload("User").
		Preload("WarehouseVerifier").
		Preload("AdminApprover").
		Preload("Finalizer").
		Preload("Items.Product").
		Preload("Items.Unit").
		Preload("StatusLogs.User").
		Preload("DebtCuts.Sale").
		Preload("CustomerPayment").
		Preload("CashAccount").
		First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}

	attachSalesReturnSourceInvoices(companyID, &ret)
	ret.SettleRemaining = salesReturnRemaining(&ret)
	for i := range ret.DebtCuts {
		if pid := ret.DebtCuts[i].CustomerPaymentID; pid != nil {
			var cp models.CustomerPayment
			if database.DB.Select("payment_no").First(&cp, *pid).Error == nil {
				ret.DebtCuts[i].PaymentNo = cp.PaymentNo
			}
		}
	}
	if ret.SettledSaleID != nil {
		var ss models.Sale
		if database.DB.Select("id", "invoice_no", "date").Where("id = ? AND company_id = ?", *ret.SettledSaleID, companyID).First(&ss).Error == nil {
			ret.SettledSale = &ss
		}
	}
	utils.SendSuccess(c, "Detail retur penjualan", ret)
}

// attachSalesReturnSourceInvoices mengisi faktur penjualan asal tiap item retur
// (dari original_invoice_no, atau faktur asal retur bila kosong).
func attachSalesReturnSourceInvoices(companyID uuid.UUID, ret *models.SalesReturn) {
	nos := map[string]bool{}
	for _, it := range ret.Items {
		if it.OriginalInvoiceNo != "" {
			nos[it.OriginalInvoiceNo] = true
		}
	}
	byNo := map[string]*models.ReturnSourceInvoice{}
	if len(nos) > 0 {
		list := make([]string, 0, len(nos))
		for n := range nos {
			list = append(list, n)
		}
		var rows []models.Sale
		database.DB.Select("id, invoice_no, customer_sp_number, date").
			Where("company_id = ? AND invoice_no IN ?", companyID, list).Find(&rows)
		for _, s := range rows {
			byNo[s.InvoiceNo] = &models.ReturnSourceInvoice{ID: s.ID, InvoiceNo: s.InvoiceNo, RefNo: s.CustomerSPNumber, Date: s.Date}
		}
	}
	var fallback *models.ReturnSourceInvoice
	if ret.Sale != nil {
		fallback = &models.ReturnSourceInvoice{ID: ret.Sale.ID, InvoiceNo: ret.Sale.InvoiceNo, RefNo: ret.Sale.CustomerSPNumber, Date: ret.Sale.Date}
	}
	for i := range ret.Items {
		if src, ok := byNo[ret.Items[i].OriginalInvoiceNo]; ok {
			ret.Items[i].SourceInvoice = src
		} else if ret.Items[i].OriginalInvoiceNo == "" {
			ret.Items[i].SourceInvoice = fallback
		}
		if ret.Items[i].SourceInvoice == nil {
			if src := inferReturnSourceInvoice("sales", "sale_items", "sale_id", "customer_sp_number", "customer_id", companyID, ret.CustomerID, ret.Items[i].ProductID, ret.Items[i].BatchNumber, ret.CreatedAt); src != nil {
				ret.Items[i].SourceInvoice = src
			}
		}
	}
}

func (h *SalesHandler) CreateSalesReturn(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		ReturnMode     string     `json:"return_mode"`     // MODE_1 or MODE_2
		DeliveryMethod string     `json:"delivery_method"` // DIAMBIL or DIKIRIM
		SaleID         *uuid.UUID `json:"sale_id"`
		WarehouseID    uuid.UUID  `json:"warehouse_id" binding:"required"`
		CustomerID     uuid.UUID  `json:"customer_id" binding:"required"`
		SalesRepID     *uuid.UUID `json:"sales_rep_id"`
		TaxType        string     `json:"tax_type"` // NON, INCLUDE, EXCLUDE
		TaxPercent     float64    `json:"tax_percent"`
		OtherCost      float64    `json:"other_cost"`
		Discount       float64    `json:"discount"`
		Reason         string     `json:"reason"`
		ComputerName   string     `json:"computer_name"`
		Status         string     `json:"status"` // DRAFT or POSTED
		Items          []struct {
			ProductID         uuid.UUID  `json:"product_id" binding:"required"`
			UnitID            uuid.UUID  `json:"unit_id" binding:"required"`
			OriginalInvoiceNo string     `json:"original_invoice_no"`
			Brand             string     `json:"brand"`
			SoldQty           float64    `json:"sold_qty"`
			SoldUnit          string     `json:"sold_unit"`
			Qty               float64    `json:"qty" binding:"required"`
			UnitPrice         float64    `json:"unit_price" binding:"required"`
			DiscountPercent   float64    `json:"discount_percent"`
			BatchNumber       string     `json:"batch_number"`
			ExpiredDate       *time.Time `json:"expired_date"`
			ItemCondition     string     `json:"item_condition"`
			Reason            string     `json:"reason"`
		} `json:"items" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data retur penjualan tidak lengkap", err.Error())
		return
	}
	retLines := make([]salesReturnLine, 0, len(req.Items))
	for _, it := range req.Items {
		retLines = append(retLines, salesReturnLine{it.ProductID, it.UnitID, it.Qty, it.UnitPrice, it.DiscountPercent})
	}
	if msg := validateSalesReturnItems(companyID, req.SaleID, req.CustomerID, retLines); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	tx := database.DB.Begin()

	retNo, err := services.GenerateDocNumber(tx, companyID, "RJ")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor retur penjualan", err.Error())
		return
	}

	var subtotal float64
	for _, it := range req.Items {
		itemSub := (it.Qty * it.UnitPrice)
		disc := itemSub * (it.DiscountPercent / 100)
		subtotal += (itemSub - disc)
	}

	taxAmount := 0.0
	if req.TaxPercent > 0 {
		if strings.ToUpper(req.TaxType) == "INCLUDE" {
			taxAmount = ((subtotal - req.Discount) * req.TaxPercent) / (100 + req.TaxPercent)
		} else {
			taxAmount = (subtotal - req.Discount) * (req.TaxPercent / 100)
		}
	}
	totalAmount := subtotal - req.Discount + req.OtherCost
	if strings.ToUpper(req.TaxType) != "INCLUDE" {
		totalAmount += taxAmount
	}

	mode := "MODE_1"
	if req.ReturnMode == "MODE_2" {
		mode = "MODE_2"
	}

	computer := req.ComputerName
	if computer == "" {
		computer = "KOMPUTER-01"
	}

	// Retur selalu berawal DRAFT: restock, jurnal, dan refund hanya lewat verifikasi gudang &
	// persetujuan admin. Status kiriman klien diabaikan agar alur kontrol tidak bisa dilewati.
	initialStatus := "DRAFT"

	retDeliveryMethod := "DIAMBIL"
	if strings.ToUpper(req.DeliveryMethod) == "DIKIRIM" {
		retDeliveryMethod = "DIKIRIM"
	}

	salesReturn := models.SalesReturn{
		CompanyID:      companyID,
		BranchID:       branchID,
		WarehouseID:    req.WarehouseID,
		CustomerID:     req.CustomerID,
		SalesRepID:     req.SalesRepID,
		SaleID:         req.SaleID,
		ReturnNo:       retNo,
		Date:           time.Now(),
		ReturnMode:     mode,
		DeliveryMethod: retDeliveryMethod,
		TaxType:        req.TaxType,
		TaxPercent:     req.TaxPercent,
		OtherCost:      req.OtherCost,
		Discount:       req.Discount,
		ComputerName:   computer,
		Status:         initialStatus,
		TotalAmount:    totalAmount,
		Reason:         req.Reason,
		CreatedBy:      userID,
	}

	if err := tx.Create(&salesReturn).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat dokumen retur penjualan", err.Error())
		return
	}

	var totalRestockCost float64
	for _, it := range req.Items {
		itemSub := (it.Qty * it.UnitPrice)
		disc := itemSub * (it.DiscountPercent / 100)
		lineTotal := itemSub - disc

		cond := "BAIK"
		if it.ItemCondition != "" {
			cond = it.ItemCondition
		}
		retItem := models.SalesReturnItem{
			SalesReturnID:     salesReturn.ID,
			ProductID:         it.ProductID,
			UnitID:            it.UnitID,
			OriginalInvoiceNo: it.OriginalInvoiceNo,
			Brand:             it.Brand,
			SoldQty:           it.SoldQty,
			SoldUnit:          it.SoldUnit,
			Qty:               it.Qty,
			UnitPrice:         it.UnitPrice,
			DiscountPercent:   it.DiscountPercent,
			TotalAmount:       lineTotal,
			BatchNumber:       it.BatchNumber,
			ExpiredDate:       it.ExpiredDate,
			Condition:         cond,
			Reason:            it.Reason,
			AcceptedQty:       it.Qty,
			RejectedQty:       0,
		}
		if err := tx.Create(&retItem).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan item retur penjualan", err.Error())
			return
		}

		if initialStatus == "POSTED" {
			// Restock to warehouse immediately for backward-compatibility POSTED
			var prod models.Product
			costPrice := it.UnitPrice
			if errProd := tx.First(&prod, it.ProductID).Error; errProd == nil {
				costPrice = prod.PurchasePrice * services.UnitMultiplier(tx, it.ProductID, it.UnitID)
			}
			totalRestockCost += costPrice * it.Qty

			_, _ = services.MutateStock(tx, services.StockMutationParams{
				CompanyID:    companyID,
				BranchID:     branchID,
				WarehouseID:  req.WarehouseID,
				ProductID:    it.ProductID,
				DocType:      "SALES_RETURN",
				DocNo:        salesReturn.ReturnNo,
				MovementType: "IN",
				UnitID:       &it.UnitID,
				Qty:          it.Qty, // Restock
				UnitCost:     costPrice,
				BatchNumber:  it.BatchNumber,
				ExpiredDate:  it.ExpiredDate,
				Notes:        fmt.Sprintf("Retur Penjualan (%s) - %s", salesReturn.ReturnNo, req.Reason),
				CreatedBy:    userID,
			})
		}
	}

	if err := tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: salesReturn.ID,
		Status:        initialStatus,
		Action:        "PENGAJUAN_RETUR",
		Notes:         fmt.Sprintf("Pengajuan retur penjualan %s berhasil dibuat (%s)", salesReturn.ReturnNo, mode),
		UserID:        userID,
	}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat riwayat alur retur", err.Error())
		return
	}

	if initialStatus == "POSTED" {
		salesReturn.IsStockRestocked = true
		now := time.Now()
		salesReturn.RestockedAt = &now
		salesReturn.RestockedBy = &userID
		salesReturn.SettlementType = "KAS_PENGEMBALIAN"
		salesReturn.RefundAmount = totalAmount
		salesReturn.FinalizedAt = &now
		salesReturn.FinalizedBy = &userID
		tx.Save(&salesReturn)

		// Double-entry journal for sales return
		var journalEntries []services.JournalEntryParam
		// Debit: Retur & Pengurangan Penjualan (4-1000)
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "4-1000",
			Debit:       totalAmount,
			Credit:      0,
			Description: fmt.Sprintf("Retur Penjualan %s", salesReturn.ReturnNo),
		})
		// Credit: Kas Kasir (1-1110)
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "1-1110",
			Debit:       0,
			Credit:      totalAmount,
			Description: fmt.Sprintf("Pengembalian Dana Retur %s", salesReturn.ReturnNo),
		})

		if totalRestockCost > 0 {
			journalEntries = append(journalEntries,
				services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: totalRestockCost, Credit: 0, Description: fmt.Sprintf("Pengembalian Persediaan Retur %s", salesReturn.ReturnNo)},
				services.JournalEntryParam{AccountCode: "5-1000", Debit: 0, Credit: totalRestockCost, Description: fmt.Sprintf("Pengurangan HPP Retur %s", salesReturn.ReturnNo)},
			)
		}

		if _, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    branchID,
			Date:        time.Now(),
			RefType:     "SALES_RETURN",
			RefNo:       salesReturn.ReturnNo,
			Description: fmt.Sprintf("Jurnal Retur Penjualan %s", salesReturn.ReturnNo),
			CreatedBy:   userID,
			Entries:     journalEntries,
		}); errJ != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal: "+errJ.Error(), nil)
			return
		}
	}

	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("Items.Product").Preload("Items.Unit").Preload("StatusLogs.User").First(&salesReturn, salesReturn.ID)
	pushReturnToGudang("SALES", salesReturn.ID)
	utils.SendCreated(c, "Retur penjualan berhasil disimpan", salesReturn)
}

// 1. Konfirmasi Pemeriksaan Fisik oleh Petugas Gudang (Gudang hanya mengecek & memberi komentar)
func (h *SalesHandler) VerifyWarehouseSalesReturn(c *gin.Context) {
	if !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Konfirmasi pemeriksaan fisik gudang HANYA DAPAT DILAKUKAN OLEH PETUGAS GUDANG.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		Notes string `json:"notes"` // Field komentar dari Petugas Gudang
	}
	_ = c.ShouldBindJSON(&req)

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}

	if ret.Status != "DRAFT" && ret.Status != "VERIFIKASI_GUDANG" {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Status retur (%s) tidak dapat diverifikasi gudang.", ret.Status), nil)
		return
	}

	tx := database.DB.Begin()
	now := time.Now()
	ret.Status = "VERIFIKASI_GUDANG"
	ret.WarehouseVerifiedAt = &now
	ret.WarehouseVerifiedBy = &userID
	ret.WarehouseNotes = req.Notes

	if err := tx.Save(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengonfirmasi pemeriksaan gudang", err.Error())
		return
	}

	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "VERIFIKASI_GUDANG",
		Action:        "KONFIRMASI_GUDANG",
		Notes:         fmt.Sprintf("Pemeriksaan fisik telah dikonfirmasi oleh Petugas Gudang. Komentar: %s", req.Notes),
		UserID:        userID,
	})

	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("WarehouseVerifier").Preload("Items.Product").Preload("Items.Unit").Preload("StatusLogs.User").First(&ret, ret.ID)
	pushReturnWeb("SALES", ret.ID)
	utils.SendSuccess(c, "Pemeriksaan fisik berhasil dikonfirmasi oleh Petugas Gudang", ret)
}

// 2. Persetujuan & Verifikasi Input Item oleh Admin / Apoteker
func (h *SalesHandler) AdminApproveSalesReturn(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Persetujuan retur penjualan HANYA DAPAT DILAKUKAN OLEH ADMIN / APOTEKER.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		Notes              string `json:"notes"`
		ShippingCourier    string `json:"shipping_courier"`
		ShippingTrackingNo string `json:"shipping_tracking_no"`
		ShippingNotes      string `json:"shipping_notes"`
		Items              []adminApproveItem `json:"items"`
	}
	_ = c.ShouldBindJSON(&req)

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Items").First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}
	req.Items = fillApproveItems(ret.Items, req.Items)

	if ret.Status == "SELESAI" || ret.Status == "POSTED" {
		utils.SendError(c, http.StatusBadRequest, "Retur penjualan ini sudah selesai diproses.", nil)
		return
	}

	// CDOB: Nota Permohonan Retur dan Surat Jalan wajib sudah diunggah sebelum Admin menyetujui
	if !requireCDOBDocuments(c, companyID, "sales_return", ret.ID, "retur penjualan") {
		return
	}

	if ret.DeliveryMethod == "DIKIRIM" && strings.TrimSpace(req.ShippingTrackingNo) == "" {
		utils.SendError(c, http.StatusBadRequest, "Untuk retur melalui pengiriman, No. Resi / Surat Jalan Pengiriman wajib diisi.", nil)
		return
	}

	tx := database.DB.Begin()
	now := time.Now()
	ret.Status = "SELESAI"
	if ret.SettlementStatus == "" {
		ret.SettlementStatus = "PENDING"
	}
	ret.AdminApprovedAt = &now
	ret.AdminApprovedBy = &userID
	ret.AdminNotes = req.Notes
	if ret.DeliveryMethod == "DIKIRIM" {
		ret.ShippingCourier = req.ShippingCourier
		ret.ShippingTrackingNo = req.ShippingTrackingNo
		ret.ShippingNotes = req.ShippingNotes
	}

	var acceptedSub float64
	var fullSub float64
	var totalCost float64
	for _, it := range ret.Items {
		fullSub += it.TotalAmount
	}

	for _, reqIt := range req.Items {
		cond := "BAIK"
		if reqIt.Condition == "RUSAK" || reqIt.Condition == "EXPIRED" {
			cond = reqIt.Condition
		}
		tx.Model(&models.SalesReturnItem{}).
			Where("id = ? AND sales_return_id = ?", reqIt.ID, ret.ID).
			Updates(map[string]interface{}{
				"condition":    cond,
				"batch_number": reqIt.BatchNumber,
				"expired_date": reqIt.ExpiredDate,
				"accepted_qty": reqIt.AcceptedQty,
				"rejected_qty": reqIt.RejectedQty,
			})

		var it models.SalesReturnItem
		if errIt := tx.First(&it, reqIt.ID).Error; errIt == nil {
			itemNetPrice := it.UnitPrice * (1 - it.DiscountPercent/100)
			acceptedSub += reqIt.AcceptedQty * itemNetPrice

			// Restock fisik obat layak jual (Kondisi BAIK) langsung ke gudang saat disetujui Admin
			qtyToRestock := reqIt.AcceptedQty
			if cond == "RUSAK" || cond == "EXPIRED" {
				qtyToRestock = 0 // Obat rusak atau expired tidak direstock ke penjualan aktif
			}
			if qtyToRestock > 0 && !ret.IsStockRestocked {
				costPrice := salesReturnUnitCost(tx, companyID, &ret, &it)
				totalCost += costPrice * qtyToRestock
				_, _ = services.MutateStock(tx, services.StockMutationParams{
					CompanyID:    companyID,
					BranchID:     branchID,
					WarehouseID:  ret.WarehouseID,
					ProductID:    it.ProductID,
					DocType:      "SALES_RETURN",
					DocNo:        ret.ReturnNo,
					MovementType: "IN",
					UnitID:       &it.UnitID,
					Qty:          qtyToRestock,
					UnitCost:     costPrice,
					BatchNumber:  reqIt.BatchNumber,
					ExpiredDate:  reqIt.ExpiredDate,
					Notes:        fmt.Sprintf("Penerimaan Fisik & Restock Retur Penjualan (%s) yang Disetujui Admin", ret.ReturnNo),
					CreatedBy:    userID,
				})
			}
		}
	}

	ret.IsStockRestocked = true
	ret.RestockedAt = &now
	ret.RestockedBy = &userID

	acceptedTotal := ret.TotalAmount
	if len(req.Items) > 0 && fullSub > 0 && acceptedSub+0.01 < fullSub {
		acceptedTotal = math.Round(acceptedSub*100) / 100
	}

	// Buat jurnal awal retur penjualan: Debit Retur Penjualan (4-1300) vs Kredit Kewajiban/Kredit Retur Pelanggan (2-1200)
	if acceptedTotal > 0 && !ret.IsJournalCreated {
		returAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_return", "sales_income", "4-1300", "RETUR PENJUALAN", "REVENUE", "SALES", "DEBIT")
		creditCustAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_customer", "2-1200", "Kewajiban / Kredit Retur Pelanggan", "LIABILITY", "PAYABLE", "CREDIT")

		journalEntries := []services.JournalEntryParam{
			{
				AccountCode: returAcc,
				Debit:       acceptedTotal,
				Credit:      0,
				Description: fmt.Sprintf("Retur Penjualan %s", ret.ReturnNo),
			},
			{
				AccountCode: creditCustAcc,
				Debit:       0,
				Credit:      acceptedTotal,
				Description: fmt.Sprintf("Kewajiban Penyelesaian Retur Pelanggan %s", ret.ReturnNo),
			},
		}

		if totalCost > 0 {
			inventoryAcc := services.ResolveSettingAccountCode(tx, companyID, "item_inventory", "1-1300", "Persediaan Obat & Barang Dagang", "ASSET", "INVENTORY", "DEBIT")
			cogsAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_cogs", "5-1000", "HARGA POKOK PENJUALAN", "EXPENSE", "COGS", "DEBIT")
			journalEntries = append(journalEntries,
				services.JournalEntryParam{
					AccountCode: inventoryAcc,
					Debit:       math.Round(totalCost*100) / 100,
					Credit:      0,
					Description: fmt.Sprintf("Nilai Persediaan Restock Retur Penjualan %s", ret.ReturnNo),
				},
				services.JournalEntryParam{
					AccountCode: cogsAcc,
					Debit:       0,
					Credit:      math.Round(totalCost*100) / 100,
					Description: fmt.Sprintf("Koreksi HPP Retur Penjualan %s", ret.ReturnNo),
				},
			)
		}

		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    branchID,
			Date:        now,
			RefType:     "SALES_RETURN",
			RefNo:       ret.ReturnNo,
			Description: fmt.Sprintf("Jurnal Persetujuan Retur Penjualan %s", ret.ReturnNo),
			CreatedBy:   userID,
			Entries:     journalEntries,
		}); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal retur penjualan: "+err.Error(), nil)
			return
		}
		ret.IsJournalCreated = true
	}

	// Point pelanggan: point yang didapat dari belanja yang diretur dibalik, point yang ditukar dikembalikan (sebanding nilai retur)
	if err := reverseSalesReturnPoints(tx, companyID, &ret, acceptedTotal, now, userID); err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membalik point pelanggan", err.Error())
		return
	}

	if err := tx.Save(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyetujui retur penjualan", err.Error())
		return
	}

	logNote := "Retur penjualan disetujui Admin (Diambil Pelanggan Langsung) & status langsung SELESAI."
	if ret.DeliveryMethod == "DIKIRIM" {
		logNote = fmt.Sprintf("Retur penjualan disetujui Admin & dokumen pengiriman dicatat (Kurir: %s, No. Resi/SJ: %s). Status SELESAI.", req.ShippingCourier, req.ShippingTrackingNo)
	}
	if strings.TrimSpace(req.Notes) != "" {
		logNote += " " + strings.TrimSpace(req.Notes)
	}
	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "SELESAI",
		Action:        "PERSETUJUAN_ADMIN",
		Notes:         logNote,
		UserID:        userID,
	})

	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("AdminApprover").Preload("Items.Product").Preload("Items.Unit").Preload("StatusLogs.User").First(&ret, ret.ID)
	utils.SendSuccess(c, "Retur penjualan berhasil disetujui Admin dan selesai", ret)
}

// 3. Penolakan Retur oleh Admin
func (h *SalesHandler) AdminRejectSalesReturn(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
		return
	}

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}

	tx := database.DB.Begin()
	ret.Status = "DITOLAK"
	ret.RejectReason = req.Reason

	if err := tx.Save(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menolak retur penjualan", err.Error())
		return
	}

	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "DITOLAK",
		Action:        "PENOLAKAN_RETUR",
		Notes:         fmt.Sprintf("Penolakan retur penjualan: %s", req.Reason),
		UserID:        userID,
	})

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Retur penjualan berhasil ditolak", ret)
}

// 4. Penerimaan Fisik Barang & Restock Gudang (HANYA Petugas Gudang)
func (h *SalesHandler) RestockSalesReturn(c *gin.Context) {
	if !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Penerimaan barang fisik dan restock gudang HANYA DAPAT DILAKUKAN OLEH PETUGAS GUDANG.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Items").First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}

	if ret.Status != "DISETUJUI_ADMIN" {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Barang hanya dapat direstock jika status sudah DISETUJUI_ADMIN (Status saat ini: %s)", ret.Status), nil)
		return
	}

	if ret.IsStockRestocked {
		utils.SendError(c, http.StatusBadRequest, "Stok retur ini sudah pernah dimasukkan ke gudang sebelumnya", nil)
		return
	}

	tx := database.DB.Begin()
	now := time.Now()

	for _, it := range ret.Items {
		qtyToRestock := it.Qty
		if it.AcceptedQty > 0 {
			qtyToRestock = it.AcceptedQty
		}
		if it.Condition == "RUSAK" {
			qtyToRestock = 0 // Barang rusak masuk karantina
		}

		if qtyToRestock > 0 {
			var prod models.Product
			costPrice := it.UnitPrice
			if errProd := tx.First(&prod, it.ProductID).Error; errProd == nil {
				costPrice = prod.PurchasePrice * services.UnitMultiplier(tx, it.ProductID, it.UnitID)
			}

			_, _ = services.MutateStock(tx, services.StockMutationParams{
				UnitID:       &it.UnitID,
				CompanyID:    companyID,
				BranchID:     branchID,
				WarehouseID:  ret.WarehouseID,
				ProductID:    it.ProductID,
				DocType:      "SALES_RETURN",
				DocNo:        ret.ReturnNo,
				MovementType: "IN",
				Qty:          qtyToRestock,
				UnitCost:     costPrice,
				BatchNumber:  it.BatchNumber,
				ExpiredDate:  it.ExpiredDate,
				Notes:        fmt.Sprintf("Restock Retur Penjualan (%s) - Kondisi: %s", ret.ReturnNo, it.Condition),
				CreatedBy:    userID,
			})
		}
	}

	ret.IsStockRestocked = true
	ret.RestockedAt = &now
	ret.RestockedBy = &userID
	ret.Status = "BARANG_DITERIMA"

	if err := tx.Save(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses restock retur", err.Error())
		return
	}

	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "BARANG_DITERIMA",
		Action:        "RESTOCK_GUDANG",
		Notes:         "Barang retur fisik diterima di gudang & stok obat layak jual telah ditambahkan kembali.",
		UserID:        userID,
	})

	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("Items.Product").Preload("Items.Unit").Preload("StatusLogs.User").First(&ret, ret.ID)
	utils.SendSuccess(c, "Barang retur berhasil diterima dan stok obat telah diperbarui", ret)
}

// 5. Finalisasi Retur Penjualan & Penyelesaian Keuangan (Akuntansi)
func (h *SalesHandler) FinalizeSalesReturn(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		SettlementType string     `json:"settlement_type" binding:"required"` // POTONG_PIUTANG, KREDIT_PELANGGAN, KAS_PENGEMBALIAN
		CashAccountID  *uuid.UUID `json:"cash_account_id"`
		Notes          string     `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih metode penyelesaian keuangan (Potong Piutang, Deposit Kredit Pelanggan, atau Kas Refund)", err.Error())
		return
	}

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Items").Preload("Customer").Preload("Sale").First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", err.Error())
		return
	}

	if ret.Status == "SELESAI" {
		utils.SendError(c, http.StatusBadRequest, "Retur penjualan ini sudah difinalisasi sebelumnya", nil)
		return
	}

	tx := database.DB.Begin()
	// Kunci baris retur penjualan: cegah finalisasi ganda (potong piutang / refund kas dobel)
	var lockedRet models.SalesReturn
	if err := tx.Raw("SELECT id, status FROM sales_returns WHERE id = ? AND company_id = ? FOR UPDATE", ret.ID, companyID).Scan(&lockedRet).Error; err != nil || lockedRet.Status == "SELESAI" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Retur penjualan ini sudah difinalisasi sebelumnya", nil)
		return
	}
	now := time.Now()

	var debtDeduction float64
	var creditCustomer float64
	var cashRefund float64
	totalVal := ret.TotalAmount

	if req.SettlementType == "POTONG_PIUTANG" {
		if ret.SaleID != nil && *ret.SaleID != uuid.Nil {
			var sale models.Sale
			if err := tx.Raw("SELECT * FROM sales WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", *ret.SaleID, companyID).Scan(&sale).Error; err == nil && sale.ID != uuid.Nil {
				if sale.RemainingAmount > 0 {
					ded := math.Min(sale.RemainingAmount, totalVal)
					debtDeduction = ded
					sale.RemainingAmount -= ded
					if sale.RemainingAmount <= 0 {
						sale.PaymentStatus = "PAID"
					}
					tx.Save(&sale)
					if totalVal > ded {
						creditCustomer = totalVal - ded
					}
				} else {
					creditCustomer = totalVal
				}
			} else {
				creditCustomer = totalVal
			}
		} else {
			creditCustomer = totalVal
		}
	} else if req.SettlementType == "KREDIT_PELANGGAN" {
		creditCustomer = totalVal
	} else if req.SettlementType == "KAS_PENGEMBALIAN" {
		cashRefund = totalVal
	}

	// Update customer deposit if any
	if creditCustomer > 0 && ret.CustomerID != uuid.Nil {
		var cust models.Customer
		if err := tx.Where("id = ?", ret.CustomerID).First(&cust).Error; err == nil {
			cust.CreditBalance += creditCustomer
			tx.Save(&cust)
		}
	}

	// JURNAL AKUNTANSI OTOMATIS
	var journalEntries []services.JournalEntryParam
	// Debit: Retur Penjualan (Contra Revenue: 4-1300)
	returAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_return", "sales_income", "4-1300", "RETUR PENJUALAN", "REVENUE", "SALES", "DEBIT")
	journalEntries = append(journalEntries, services.JournalEntryParam{
		AccountCode: returAcc,
		Debit:       totalVal,
		Credit:      0,
		Description: fmt.Sprintf("Retur Penjualan %s (%s)", ret.ReturnNo, req.SettlementType),
	})

	if debtDeduction > 0 {
		// Kredit: Piutang Usaha Pelanggan (setting sales_credit_receivable, default 1-1201)
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT"),
			Debit:       0,
			Credit:      debtDeduction,
			Description: fmt.Sprintf("Potong Piutang Penjualan %s", ret.ReturnNo),
		})
	}

	if creditCustomer > 0 {
		// Kredit: Saldo Deposit / Kredit Pelanggan (2-1200)
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: "2-1200",
			Debit:       0,
			Credit:      creditCustomer,
			Description: fmt.Sprintf("Kredit Deposit Pelanggan %s", ret.ReturnNo),
		})
	}

	if cashRefund > 0 {
		cashCode := "1-1110"
		var acc models.Account
		if req.CashAccountID != nil && *req.CashAccountID != uuid.Nil {
			if err := tx.Where("id = ?", *req.CashAccountID).First(&acc).Error; err == nil && acc.Code != "" {
				cashCode = acc.Code
			}
		}
		if acc.ID == uuid.Nil {
			tx.Where("company_id = ? AND code = ?", companyID, cashCode).First(&acc)
		}
		if acc.ID != uuid.Nil {
			realBal := services.GetAccountRealBalance(tx, acc.ID)
			if realBal < cashRefund {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Pengembalian dana retur ditolak: Saldo kas/bank %s (%s) tidak mencukupi untuk refund sebesar Rp %.2f. Saldo saat ini hanya Rp %.2f. Sesuai standar akuntansi, saldo kas tidak boleh negatif/minus.", acc.Name, acc.Code, cashRefund, realBal), nil)
				return
			}
		}
		// Kredit: Kas / Bank
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: cashCode,
			Debit:       0,
			Credit:      cashRefund,
			Description: fmt.Sprintf("Pengembalian Kas Refund Retur %s", ret.ReturnNo),
		})
	}

	// Restock Cost Journal: Debit Persediaan (1-1300), Kredit HPP (5-1000)
	var totalCost float64
	for _, it := range ret.Items {
		if it.Condition == "BAIK" {
			cost := salesReturnUnitCost(tx, companyID, &ret, &it)
			qty := it.Qty
			if it.AcceptedQty > 0 {
				qty = it.AcceptedQty
			}
			totalCost += cost * qty
		}
	}

	if totalCost > 0 {
		journalEntries = append(journalEntries,
			services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: totalCost, Credit: 0, Description: fmt.Sprintf("Nilai Persediaan Retur Penjualan %s", ret.ReturnNo)},
			services.JournalEntryParam{AccountCode: "5-1000", Debit: 0, Credit: totalCost, Description: fmt.Sprintf("Koreksi HPP Retur Penjualan %s", ret.ReturnNo)},
		)
	}

	if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        time.Now(),
		RefType:     "SALES_RETURN",
		RefNo:       ret.ReturnNo,
		Description: fmt.Sprintf("Jurnal Finalisasi Retur Penjualan %s", ret.ReturnNo),
		CreatedBy:   userID,
		Entries:     journalEntries,
	}); err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal finalisasi retur penjualan: "+err.Error(), nil)
		return
	}

	ret.Status = "SELESAI"
	ret.SettlementType = req.SettlementType
	ret.CashAccountID = req.CashAccountID
	ret.DebtDeductionAmount = debtDeduction
	ret.CreditBalanceAmount = creditCustomer
	ret.RefundAmount = cashRefund
	ret.FinalizedAt = &now
	ret.FinalizedBy = &userID

	if err := reverseSalesReturnPoints(tx, companyID, &ret, totalVal, now, userID); err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membalik point pelanggan", err.Error())
		return
	}

	if err := tx.Save(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memfinalisasi retur penjualan", err.Error())
		return
	}

	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "SELESAI",
		Action:        "FINALISASI_RETUR",
		Notes:         fmt.Sprintf("Finalisasi retur penjualan selesai. Metode: %s. Jurnal akuntansi telah dibukukan.", req.SettlementType),
		UserID:        userID,
	})

	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("Finalizer").Preload("Items.Product").Preload("Items.Unit").Preload("StatusLogs.User").First(&ret, ret.ID)
	utils.SendSuccess(c, "Retur penjualan berhasil difinalisasi. Jurnal akuntansi dan penyesuaian keuangan telah dicatat.", ret)
}

// SettleSalesReturn menyelesaikan keuangan retur penjualan dari menu Bayar Piutang (Potong Piutang Usaha atau Pengembalian Dana Kas/Bank)
func (h *SalesHandler) SettleSalesReturn(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		SettlementType string     `json:"settlement_type" binding:"required"` // POTONG_PIUTANG | KEMBALI_DANA_KAS
		SaleID         *uuid.UUID `json:"sale_id"`
		CashAccountID  *uuid.UUID `json:"cash_account_id"`
		Notes          string     `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data penyelesaian retur penjualan tidak lengkap", err.Error())
		return
	}

	var ret models.SalesReturn
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").First(&ret).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", nil)
		return
	}

	tx := database.DB.Begin()
	if sErr := settleSalesReturnTx(tx, &ret, req.SettlementType, req.SaleID, req.CashAccountID, req.Notes, companyID, branchID, userID, nil); sErr != nil {
		tx.Rollback()
		utils.SendError(c, sErr.Status, sErr.Message, sErr.Detail)
		return
	}
	if !commitTx(c, tx) {
		return
	}
	database.DB.Preload("Customer").Preload("Warehouse").Preload("Sale").First(&ret, ret.ID)
	utils.SendSuccess(c, "Penyelesaian keuangan retur penjualan berhasil diproses", ret)
}

// settleSalesReturnTx menyelesaikan keuangan satu retur penjualan di dalam transaksi tx
// (POTONG_PIUTANG → memotong sisa piutang faktur, KEMBALI_DANA_KAS → kas keluar).
// paymentID (opsional) menautkan retur ke transaksi Bayar Piutang agar tampil di daftar pembayaran.
// salesReturnCutReq adalah bagian nilai retur penjualan yang memotong satu faktur piutang.
type salesReturnCutReq struct {
	SaleID uuid.UUID `json:"sale_id"`
	Amount float64   `json:"amount"`
}

// salesReturnDebtCuts mengembalikan rincian potong piutang sebuah retur: dari tabel
// sales_return_debt_cuts, atau (data lama) satu faktur SettledSaleID sebesar DebtDeductionAmount.
func salesReturnDebtCuts(tx *gorm.DB, ret *models.SalesReturn) []salesReturnCutReq {
	var rows []models.SalesReturnDebtCut
	tx.Where("sales_return_id = ?", ret.ID).Order("created_at asc").Find(&rows)
	if len(rows) > 0 {
		out := make([]salesReturnCutReq, 0, len(rows))
		for _, r := range rows {
			out = append(out, salesReturnCutReq{SaleID: r.SaleID, Amount: r.Amount})
		}
		return out
	}
	if ret.SettlementType == "POTONG_PIUTANG" && ret.SettledSaleID != nil && ret.DebtDeductionAmount > 0 {
		return []salesReturnCutReq{{SaleID: *ret.SettledSaleID, Amount: ret.DebtDeductionAmount}}
	}
	return nil
}

// settleSalesReturnTx: cuts (opsional) membagi nilai retur ke beberapa faktur piutang; bila kosong,
// seluruh nilai retur memotong faktur saleID.
func settleSalesReturnTx(tx *gorm.DB, ret *models.SalesReturn, settlementType string, saleID, cashAccountID *uuid.UUID, notes string, companyID, branchID, userID uuid.UUID, paymentID *uuid.UUID, cuts ...salesReturnCutReq) *settleError {
	if ret.Status != "SELESAI" {
		return newSettleError(http.StatusBadRequest, fmt.Sprintf("Retur %s belum berstatus SELESAI sehingga keuangannya belum dapat diselesaikan.", ret.ReturnNo), nil)
	}
	if ret.SettlementStatus == "SETTLED" {
		return newSettleError(http.StatusBadRequest, fmt.Sprintf("Keuangan retur penjualan %s sudah diselesaikan sebelumnya.", ret.ReturnNo), nil)
	}

	now := time.Now()
	// Sisa nilai retur yang belum dipakai (retur boleh dipakai bertahap di beberapa Bayar Piutang)
	amount := salesReturnRemaining(ret)
	if amount <= 0.01 {
		return newSettleError(http.StatusBadRequest, fmt.Sprintf("Nilai retur %s sudah habis dipakai.", ret.ReturnNo), nil)
	}
	if ret.SettlementStatus != "PARTIAL" {
		// Pemakaian pertama: abaikan nilai rencana dari finalisasi retur
		ret.DebtDeductionAmount = 0
		ret.RefundAmount = 0
	}
	payTag := ""
	if paymentID != nil {
		var cp models.CustomerPayment
		if tx.Select("payment_no").First(&cp, *paymentID).Error == nil && cp.PaymentNo != "" {
			payTag = " [" + cp.PaymentNo + "]"
		}
	}
	creditCustAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_customer", "2-1200", "Kewajiban / Kredit Retur Pelanggan", "LIABILITY", "PAYABLE", "CREDIT")

	var journalEntries []services.JournalEntryParam
	var logNote string

	switch settlementType {
	case "POTONG_PIUTANG":
		// Rincian potongan: satu retur boleh dibagi ke beberapa faktur piutang
		var parts []salesReturnCutReq
		for _, ct := range cuts {
			if ct.SaleID != uuid.Nil && ct.Amount > 0.001 {
				parts = append(parts, salesReturnCutReq{SaleID: ct.SaleID, Amount: math.Round(ct.Amount*100) / 100})
			}
		}
		if len(parts) == 0 {
			if saleID == nil || *saleID == uuid.Nil {
				return newSettleError(http.StatusBadRequest, "Pilih faktur piutang yang akan dipotong.", nil)
			}
			parts = []salesReturnCutReq{{SaleID: *saleID, Amount: amount}}
		}
		var partSum float64
		for _, pt := range parts {
			partSum += pt.Amount
		}
		partSum = math.Round(partSum*100) / 100
		if partSum > amount+0.01 {
			return newSettleError(http.StatusBadRequest, fmt.Sprintf("Total potongan piutang untuk retur %s (Rp %.0f) melebihi sisa nilai retur (Rp %.0f).", ret.ReturnNo, partSum, amount), nil)
		}
		if partSum > amount {
			partSum = amount
		}

		receivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
		var invoiceNos, noteParts []string
		var firstID *uuid.UUID
		var creditEntries []services.JournalEntryParam
		for _, pt := range parts {
			var sale models.Sale
			if err := tx.Where("id = ? AND company_id = ? AND customer_id = ?", pt.SaleID, companyID, ret.CustomerID).First(&sale).Error; err != nil {
				return newSettleError(http.StatusNotFound, "Faktur piutang tidak ditemukan untuk pelanggan ini.", nil)
			}
			if sale.RemainingAmount+0.001 < pt.Amount {
				return newSettleError(http.StatusBadRequest, fmt.Sprintf("Sisa piutang faktur %s (Rp %.0f) lebih kecil dari potongan retur %s (Rp %.0f).", sale.InvoiceNo, sale.RemainingAmount, ret.ReturnNo, pt.Amount), nil)
			}
			sale.RemainingAmount = math.Round((sale.RemainingAmount-pt.Amount)*100) / 100
			if sale.RemainingAmount <= 0.01 {
				sale.RemainingAmount = 0
				sale.PaymentStatus = "PAID"
			} else {
				sale.PaymentStatus = "PARTIAL"
			}
			if err := tx.Save(&sale).Error; err != nil {
				return newSettleError(http.StatusInternalServerError, "Gagal memperbarui sisa piutang faktur", err.Error())
			}
			if err := tx.Create(&models.SalesReturnDebtCut{
				CompanyID:         companyID,
				SalesReturnID:     ret.ID,
				SaleID:            sale.ID,
				Amount:            pt.Amount,
				CustomerPaymentID: paymentID,
			}).Error; err != nil {
				return newSettleError(http.StatusInternalServerError, "Gagal mencatat rincian potong piutang retur", err.Error())
			}
			if firstID == nil {
				id := sale.ID
				firstID = &id
			}
			invoiceNos = append(invoiceNos, sale.InvoiceNo)
			noteParts = append(noteParts, fmt.Sprintf("%s Rp %.0f (sisa Rp %.0f, %s)", sale.InvoiceNo, pt.Amount, sale.RemainingAmount, sale.PaymentStatus))
			creditEntries = append(creditEntries, services.JournalEntryParam{
				AccountCode: receivableAcc,
				Debit:       0,
				Credit:      pt.Amount,
				Description: fmt.Sprintf("Potong Piutang %s dari Retur %s", sale.InvoiceNo, ret.ReturnNo),
			})
		}
		journalEntries = append([]services.JournalEntryParam{{
			AccountCode: creditCustAcc,
			Debit:       partSum,
			Credit:      0,
			Description: fmt.Sprintf("Penyelesaian Klaim Retur %s ke Piutang %s", ret.ReturnNo, strings.Join(invoiceNos, ", ")),
		}}, creditEntries...)

		ret.SettlementType = "POTONG_PIUTANG"
		if ret.SettledSaleID == nil {
			ret.SettledSaleID = firstID
		}
		ret.DebtDeductionAmount = math.Round((ret.DebtDeductionAmount+partSum)*100) / 100
		ret.SettledNow = partSum
		sisa := math.Round((amount-partSum)*100) / 100
		logNote = fmt.Sprintf("Retur %s sebesar Rp %.0f memotong piutang faktur: %s.", ret.ReturnNo, partSum, strings.Join(noteParts, "; "))
		if sisa > 0.01 {
			logNote += fmt.Sprintf(" Sisa nilai retur Rp %.0f masih dapat dipakai pada pembayaran berikutnya.", sisa)
		}

	case "KEMBALI_DANA_KAS":
		if cashAccountID == nil || *cashAccountID == uuid.Nil {
			return newSettleError(http.StatusBadRequest, "Pilih akun Kas/Bank sumber dana pengembalian.", nil)
		}
		var cashAcc models.Account
		if err := tx.Where("id = ? AND company_id = ?", cashAccountID, companyID).First(&cashAcc).Error; err != nil {
			return newSettleError(http.StatusNotFound, "Akun Kas/Bank tidak ditemukan.", nil)
		}

		realBal := services.GetAccountRealBalance(tx, cashAcc.ID)
		if realBal < amount {
			return newSettleError(http.StatusBadRequest, fmt.Sprintf("Pengembalian dana retur %s ditolak: Saldo kas/bank %s (%s) tidak mencukupi untuk pengembalian sebesar Rp %.0f (Saldo: Rp %.0f).", ret.ReturnNo, cashAcc.Name, cashAcc.Code, amount, realBal), nil)
		}

		journalEntries = []services.JournalEntryParam{
			{
				AccountCode: creditCustAcc,
				Debit:       amount,
				Credit:      0,
				Description: fmt.Sprintf("Penyelesaian Klaim Retur %s via Pengembalian Dana", ret.ReturnNo),
			},
			{
				AccountCode: cashAcc.Code,
				Debit:       0,
				Credit:      amount,
				Description: fmt.Sprintf("Pengembalian Dana Kas/Bank Retur Penjualan %s", ret.ReturnNo),
			},
		}

		custName := "Pelanggan"
		if ret.Customer != nil && ret.Customer.Name != "" {
			custName = ret.Customer.Name
		}
		var oppositeAcc models.Account
		_ = tx.Where("company_id = ? AND code = ?", companyID, creditCustAcc).First(&oppositeAcc).Error
		docNo := services.GenerateCashTransactionNumber(tx, companyID, "KASO", now)
		cashTrx := models.CashTransaction{
			CompanyID:      companyID,
			BranchID:       branchID,
			TrxNo:          docNo,
			Date:           now,
			Type:           "OUT",
			AccountID:      cashAcc.ID,
			Amount:         amount,
			PayeeRecipient: custName,
			Description:    fmt.Sprintf("Pengembalian Dana Retur Penjualan %s (%s)", ret.ReturnNo, custName),
			CreatedBy:      userID,
		}
		if oppositeAcc.ID != uuid.Nil {
			cashTrx.OppositeAccID = &oppositeAcc.ID
		}
		if err := tx.Create(&cashTrx).Error; err != nil {
			return newSettleError(http.StatusInternalServerError, "Gagal mencatat kas keluar pengembalian retur", err.Error())
		}

		// Retur yang sebelumnya sudah memotong piutang sebagian tetap bertipe POTONG_PIUTANG (sisanya ke kas)
		if ret.DebtDeductionAmount <= 0.01 {
			ret.SettlementType = "KEMBALI_DANA_KAS"
		}
		ret.CashAccountID = &cashAcc.ID
		ret.RefundAmount = math.Round((ret.RefundAmount+amount)*100) / 100
		ret.SettledNow = amount
		logNote = fmt.Sprintf("Pengembalian dana retur %s sebesar Rp %.0f keluar dari akun %s (%s).", ret.ReturnNo, amount, cashAcc.Code, cashAcc.Name)

	default:
		return newSettleError(http.StatusBadRequest, "Metode penyelesaian tidak valid (gunakan POTONG_PIUTANG atau KEMBALI_DANA_KAS).", nil)
	}

	if ret.SettledNow > 0 {
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    branchID,
			Date:        now,
			RefType:     "SALES_RETURN_SETTLEMENT",
			RefNo:       ret.ReturnNo,
			Description: fmt.Sprintf("Penyelesaian Keuangan Retur Penjualan %s (%s)%s", ret.ReturnNo, settlementType, payTag),
			CreatedBy:   userID,
			Entries:     journalEntries,
		}); err != nil {
			return newSettleError(http.StatusInternalServerError, "Gagal membuat jurnal penyelesaian retur penjualan: "+err.Error(), nil)
		}
	}

	// Sisa dihitung setelah penyelesaian ini diterapkan (salesReturnRemaining memakai
	// nilai penuh untuk retur yang masih PENDING, sehingga pelunasan sekali jalan
	// salah tercatat PARTIAL).
	if math.Round((ret.TotalAmount-ret.DebtDeductionAmount-ret.RefundAmount)*100)/100 <= 0.01 {
		ret.SettlementStatus = "SETTLED"
	} else {
		ret.SettlementStatus = "PARTIAL"
	}
	ret.SettledAt = &now
	ret.SettledBy = &userID
	ret.CustomerPaymentID = paymentID
	if err := tx.Omit(clause.Associations).Save(ret).Error; err != nil {
		return newSettleError(http.StatusInternalServerError, "Gagal menyimpan status penyelesaian retur penjualan", err.Error())
	}

	if strings.TrimSpace(notes) != "" {
		logNote += " Catatan: " + strings.TrimSpace(notes)
	}
	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "SELESAI",
		Action:        "PENYELESAIAN_KEUANGAN",
		Notes:         logNote,
		UserID:        userID,
	})
	return nil
}

// unsettleSalesReturnTx membatalkan bagian penyelesaian retur penjualan yang dilakukan oleh satu
// transaksi Bayar Piutang (dipakai saat transaksi itu dihapus). Bila retur masih punya potongan dari
// pembayaran lain, statusnya menjadi PARTIAL; bila tidak, kembali PENDING.
func unsettleSalesReturnTx(tx *gorm.DB, ret *models.SalesReturn, companyID, userID, paymentID uuid.UUID, paymentNo string) {
	var allCuts []models.SalesReturnDebtCut
	tx.Where("sales_return_id = ?", ret.ID).Order("created_at asc").Find(&allCuts)

	var revertCuts, keepCuts []models.SalesReturnDebtCut
	for _, ct := range allCuts {
		if (ct.CustomerPaymentID != nil && *ct.CustomerPaymentID == paymentID) ||
			(ct.CustomerPaymentID == nil && ret.CustomerPaymentID != nil && *ret.CustomerPaymentID == paymentID) {
			revertCuts = append(revertCuts, ct)
		} else {
			keepCuts = append(keepCuts, ct)
		}
	}

	var revertedCut float64
	if len(allCuts) == 0 {
		for _, ct := range salesReturnDebtCuts(tx, ret) {
			var s models.Sale
			if err := tx.First(&s, ct.SaleID).Error; err == nil {
				s.RemainingAmount, s.PaymentStatus = recomputeDebtStatus(s.TotalAmount, s.PaidAmount, s.RemainingAmount+ct.Amount, "UNPAID")
				tx.Save(&s)
			}
			revertedCut += ct.Amount
		}
	} else {
		for _, ct := range revertCuts {
			var s models.Sale
			if err := tx.First(&s, ct.SaleID).Error; err == nil {
				s.RemainingAmount, s.PaymentStatus = recomputeDebtStatus(s.TotalAmount, s.PaidAmount, s.RemainingAmount+ct.Amount, "UNPAID")
				tx.Save(&s)
			}
			revertedCut += ct.Amount
			tx.Unscoped().Delete(&models.SalesReturnDebtCut{}, "id = ?", ct.ID)
		}
	}

	var revertedRefund float64
	if ret.RefundAmount > 0 && ret.CustomerPaymentID != nil && *ret.CustomerPaymentID == paymentID {
		var trxs []models.CashTransaction
		tx.Unscoped().Where("company_id = ? AND type = 'OUT' AND description LIKE ?", companyID, "%Retur Penjualan "+ret.ReturnNo+" %").Find(&trxs)
		for _, t := range trxs {
			tx.Unscoped().Where("transaction_id = ?", t.ID).Delete(&models.CashTransactionItem{})
			tx.Unscoped().Delete(&t)
		}
		revertedRefund = ret.RefundAmount
	}

	debt := math.Round((ret.DebtDeductionAmount-revertedCut)*100) / 100
	if len(allCuts) == 0 || len(keepCuts) == 0 {
		debt = 0
	}
	refund := math.Round((ret.RefundAmount-revertedRefund)*100) / 100

	if debt <= 0.01 && refund <= 0.01 {
		services.DeleteJournalByRef(tx, companyID, "SALES_RETURN_SETTLEMENT", ret.ReturnNo)
		tx.Model(&models.SalesReturn{}).Where("id = ?", ret.ID).Updates(map[string]interface{}{
			"settlement_status":     "PENDING",
			"settlement_type":       "",
			"settled_sale_id":       nil,
			"settled_at":            nil,
			"settled_by":            nil,
			"cash_account_id":       nil,
			"debt_deduction_amount": 0,
			"refund_amount":         0,
			"customer_payment_id":   nil,
		})
	} else {
		var journals []models.Journal
		tx.Where("company_id = ? AND ref_type = ? AND ref_no = ? AND description LIKE ?", companyID, "SALES_RETURN_SETTLEMENT", ret.ReturnNo, "%["+paymentNo+"]%").Find(&journals)
		for _, j := range journals {
			tx.Unscoped().Where("journal_id = ?", j.ID).Delete(&models.JournalEntry{})
			tx.Unscoped().Delete(&j)
		}
		upd := map[string]interface{}{
			"settlement_status":     "PARTIAL",
			"settlement_type":       "POTONG_PIUTANG",
			"debt_deduction_amount": debt,
			"refund_amount":         refund,
		}
		if refund <= 0.01 {
			upd["cash_account_id"] = nil
		}
		if len(keepCuts) > 0 {
			upd["settled_sale_id"] = keepCuts[0].SaleID
			upd["customer_payment_id"] = keepCuts[len(keepCuts)-1].CustomerPaymentID
		}
		tx.Model(&models.SalesReturn{}).Where("id = ?", ret.ID).Updates(upd)
	}

	note := fmt.Sprintf("Penyelesaian keuangan retur %s dari pembayaran piutang %s dibatalkan karena pembayaran tersebut dihapus.", ret.ReturnNo, paymentNo)
	if debt > 0.01 || refund > 0.01 {
		note += fmt.Sprintf(" Retur masih terpakai Rp %.0f dari pembayaran lain; sisanya kembali dapat dipakai.", debt+refund)
	} else {
		note += " Retur kembali menunggu penyelesaian."
	}
	tx.Create(&models.SalesReturnStatusLog{
		SalesReturnID: ret.ID,
		Status:        "SELESAI",
		Action:        "BATAL_PENYELESAIAN_KEUANGAN",
		Notes:         note,
		UserID:        userID,
	})
}

// salesReturnRemaining: sisa nilai retur penjualan yang belum dipakai memotong piutang / dikembalikan ke kas.
func salesReturnRemaining(r *models.SalesReturn) float64 {
	if r.SettlementStatus == "SETTLED" {
		return 0
	}
	// Belum pernah dipakai: nilai rencana dari finalisasi retur bukan pemakaian → sisa = seluruh nilai retur
	if r.SettlementStatus != "PARTIAL" {
		return math.Round(r.TotalAmount*100) / 100
	}
	rem := math.Round((r.TotalAmount-r.DebtDeductionAmount-r.RefundAmount)*100) / 100
	if rem < 0 {
		return 0
	}
	return rem
}

// GetReturnableSalesItems mengembalikan daftar item faktur penjualan asal beserta sisa qty yang masih dapat diretur (Mode 1)
func (h *SalesHandler) GetReturnableSalesItems(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	saleID := c.Query("sale_id")
	invoiceNo := c.Query("invoice_no")
	customerID := c.Query("customer_id")
	warehouseID := c.Query("warehouse_id")
	search := strings.TrimSpace(c.Query("search"))

	query := database.DB.Scopes(branchScope(c, "sales.branch_id")).Where("sales.company_id = ? AND sales.status != 'CANCELLED'", companyID)
	if s := salesScopeOf(c); s != nil {
		query = query.Where(s.sale("sales"))
	}
	if saleID != "" {
		query = query.Where("sales.id = ?", saleID)
	}
	if invoiceNo != "" {
		query = query.Where("sales.invoice_no ILIKE ?", "%"+invoiceNo+"%")
	}
	if customerID != "" && customerID != "all" {
		query = query.Where("sales.customer_id = ?", customerID)
	}
	if warehouseID != "" && warehouseID != "all" {
		query = query.Where("sales.warehouse_id = ?", warehouseID)
	}

	var sales []models.Sale
	if err := query.Order("sales.date DESC").
		Preload("Items.Product.Brand").
		Preload("Items.Unit").
		Preload("Customer").
		Preload("Warehouse").
		Find(&sales).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data faktur penjualan", err.Error())
		return
	}

	type ReturnableSaleItemDTO struct {
		SaleID           uuid.UUID  `json:"sale_id"`
		InvoiceNo        string     `json:"invoice_no"`
		CustomerID       uuid.UUID  `json:"customer_id"`
		CustomerName     string     `json:"customer_name"`
		WarehouseID      uuid.UUID  `json:"warehouse_id"`
		SaleItemID       uuid.UUID  `json:"sale_item_id"`
		ProductID        uuid.UUID  `json:"product_id"`
		ProductCode      string     `json:"product_code"`
		ProductName      string     `json:"product_name"`
		Brand            string     `json:"brand"`
		UnitID           uuid.UUID  `json:"unit_id"`
		UnitName         string     `json:"unit_name"`
		SoldQty          float64    `json:"sold_qty"`
		AlreadyReturnQty float64    `json:"already_returned_qty"`
		RemainingQty     float64    `json:"remaining_qty"`
		CurrentStock     float64    `json:"current_stock"`
		UnitPrice        float64    `json:"unit_price"`
		Discount         float64    `json:"discount"`
		DiscountPercent  float64    `json:"discount_percent"`
		BatchNumber      string     `json:"batch_number"`
		ExpiredDate      *time.Time `json:"expired_date"`
	}

	results := make([]ReturnableSaleItemDTO, 0)
	searchLower := strings.ToLower(search)

	for _, s := range sales {
		custName := "-"
		if s.Customer != nil && s.Customer.Name != "" {
			custName = s.Customer.Name
		}

		for _, it := range s.Items {
			prodCode := "-"
			prodName := "-"
			brandName := "-"
			if it.Product != nil {
				prodCode = it.Product.Code
				prodName = it.Product.Name
				if it.Product.Brand != nil && it.Product.Brand.Name != "" {
					brandName = it.Product.Brand.Name
				} else if it.Product.Rack != "" {
					brandName = it.Product.Rack
				}
			}

			if searchLower != "" {
				matched := strings.Contains(strings.ToLower(s.InvoiceNo), searchLower) ||
					strings.Contains(strings.ToLower(prodCode), searchLower) ||
					strings.Contains(strings.ToLower(prodName), searchLower) ||
					strings.Contains(strings.ToLower(it.BatchNumber), searchLower) ||
					strings.Contains(strings.ToLower(custName), searchLower)
				if !matched {
					continue
				}
			}

			var priorRet float64
			database.DB.Model(&models.SalesReturnItem{}).
				Joins("JOIN sales_returns ON sales_returns.id = sales_return_items.sales_return_id").
				Where("sales_returns.company_id = ? AND sales_returns.sale_id = ? AND sales_return_items.product_id = ? AND sales_returns.status NOT IN ('CANCELLED', 'DITOLAK')",
					companyID, s.ID, it.ProductID).
				Select("COALESCE(SUM(sales_return_items.qty), 0)").
				Scan(&priorRet)

			remaining := it.Qty - priorRet
			if remaining <= 0 {
				continue
			}

			var stockBal models.StockBalance
			database.DB.Where("warehouse_id = ? AND product_id = ?", s.WarehouseID, it.ProductID).First(&stockBal)

			discPct := 0.0
			if it.Qty*it.UnitPrice > 0 {
				discPct = (it.Discount / (it.Qty * it.UnitPrice)) * 100
			}

			unitName := "PCS"
			if it.Unit != nil && it.Unit.Name != "" {
				unitName = it.Unit.Name
			}

			results = append(results, ReturnableSaleItemDTO{
				SaleID:           s.ID,
				InvoiceNo:        s.InvoiceNo,
				CustomerID:       s.CustomerID,
				CustomerName:     custName,
				WarehouseID:      s.WarehouseID,
				SaleItemID:       it.ID,
				ProductID:        it.ProductID,
				ProductCode:      prodCode,
				ProductName:      prodName,
				Brand:            brandName,
				UnitID:           it.UnitID,
				UnitName:         unitName,
				SoldQty:          it.Qty,
				AlreadyReturnQty: priorRet,
				RemainingQty:     remaining,
				CurrentStock:     stockBal.Qty,
				UnitPrice:        it.UnitPrice,
				Discount:         it.Discount,
				DiscountPercent:  discPct,
				BatchNumber:      it.BatchNumber,
				ExpiredDate:      it.ExpiredDate,
			})
		}
	}

	utils.SendSuccess(c, "Daftar item faktur penjualan yang dapat diretur", results)
}

func (h *SalesHandler) DeleteSalesReturn(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	tx := database.DB.Begin()
	var ret models.SalesReturn
	if err := tx.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Items").First(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", nil)
		return
	}

	if ret.Status == "SELESAI" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Retur penjualan yang sudah selesai tidak dapat dihapus demi integritas stok dan akuntansi.", nil)
		return
	}

	// Yang ditarik kembali persis yang pernah masuk stok lewat retur ini (kartu stok)
	restocked, errMoved := services.MovedByDoc(tx, companyID, ret.WarehouseID, ret.ReturnNo, "IN")
	if errMoved != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca stok retur", errMoved.Error())
		return
	}
	for _, m := range restocked {
		_, _ = services.MutateStock(tx, services.StockMutationParams{
			CompanyID:     companyID,
			BranchID:      branchID,
			WarehouseID:   ret.WarehouseID,
			ProductID:     m.ProductID,
			DocType:       "SALES_RETURN_VOID",
			DocNo:         ret.ReturnNo,
			MovementType:  "OUT",
			Qty:           m.Qty,
			UnitCost:      m.Cost,
			BatchNumber:   m.BatchNumber,
			ExpiredDate:   m.ExpiredDate,
			ReverseAtCost: true,
			Notes:         fmt.Sprintf("Pembatalan Retur Penjualan: %s", ret.ReturnNo),
			CreatedBy:     userID,
		})
	}

	// Jurnal retur (pendapatan & HPP restock) ikut dibatalkan
	services.DeleteJournalByRef(tx, companyID, "SALES_RETURN", ret.ReturnNo)
	tx.Where("sales_return_id = ?", ret.ID).Delete(&models.SalesReturnItem{})
	if err := tx.Delete(&ret).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus retur penjualan", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Retur penjualan berhasil dihapus", nil)
}

// ==========================================
// 4. SALES PRICE HISTORY
// ==========================================

func (h *SalesHandler) GetSalesPriceHistory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Table("sale_items").
		Select(`
			sales.invoice_no, 
			sales.date,
			sales.date as transaction_date, 
			customers.id as customer_id,
			customers.code as customer_code,
			customers.name as customer_name, 
			products.id as product_id,
			products.sku as product_code, 
			products.name as product_name, 
			sale_items.qty, 
			units.name as unit_name, 
			sale_items.unit_price, 
			sale_items.discount,
			CASE WHEN (sale_items.qty * sale_items.unit_price) > 0 
				THEN ROUND(((sale_items.discount / (sale_items.qty * sale_items.unit_price)) * 100)::numeric, 2) 
				ELSE 0 END as discount_percent,
			sale_items.total_amount,
			sales.tax_percent
		`).
		Joins("JOIN sales ON sales.id = sale_items.sale_id").
		Joins("JOIN products ON products.id = sale_items.product_id").
		Joins("LEFT JOIN customers ON customers.id = sales.customer_id").
		Joins("LEFT JOIN units ON units.id = sale_items.unit_id").
		Where("sales.company_id = ?", companyID).
		Where("sales.deleted_at IS NULL AND sale_items.deleted_at IS NULL AND sales.status <> 'CANCELLED'")
	if s := queryScope(c); s != nil {
		query = query.Where(s.sale("sales"))
	}

	if search := c.Query("search"); search != "" {
		query = query.Where("products.name ILIKE ? OR products.sku ILIKE ? OR customers.name ILIKE ? OR sales.invoice_no ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if customerID := c.Query("customer_id"); customerID != "" && customerID != "all" {
		query = query.Where("sales.customer_id = ?", customerID)
	}
	if productID := c.Query("product_id"); productID != "" {
		query = query.Where("sale_items.product_id = ?", productID)
	}
	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("sales.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("sales.date <= ?", inclusiveEndDate(endDate))
	}

	var results []struct {
		InvoiceNo       string     `json:"invoice_no"`
		TransactionDate time.Time  `json:"transaction_date"`
		Date            time.Time  `json:"date"`
		CustomerID      *uuid.UUID `json:"customer_id"`
		CustomerCode    string     `json:"customer_code"`
		CustomerName    string     `json:"customer_name"`
		ProductID       uuid.UUID  `json:"product_id"`
		ProductCode     string     `json:"product_code"`
		ProductName     string     `json:"product_name"`
		Qty             float64    `json:"qty"`
		UnitName        string     `json:"unit_name"`
		UnitPrice       float64    `json:"unit_price"`
		Discount        float64    `json:"discount"`
		DiscountPercent float64    `json:"discount_percent"`
		TotalAmount     float64    `json:"total_amount"`
		TaxPercent      float64    `json:"tax_percent"`
	}

	if err := query.Order("sales.date DESC").Limit(200).Scan(&results).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil histori harga jual", err.Error())
		return
	}

	utils.SendSuccess(c, "Histori harga jual", results)
}

// ==========================================
// 5. CUSTOMER PAYMENTS & BG / CEK STATUS
// ==========================================

func (h *SalesHandler) GetCustomerPayments(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Scopes(branchScope(c, "customer_payments.branch_id")).Where("customer_payments.company_id = ?", companyID)
	if s := queryScope(c); s != nil {
		query = query.Where(s.payment("customer_payments")).Preload("Details", s.payDetail("customer_payment_details"))
	}

	if search := c.Query("search"); search != "" {
		query = query.Joins("LEFT JOIN customers ON customers.id = customer_payments.customer_id").
			Where("customer_payments.payment_no ILIKE ? OR customers.name ILIKE ? OR customers.code ILIKE ? OR customer_payments.notes ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("customer_payments.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("customer_payments.date <= ?", inclusiveEndDate(endDate))
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	switch strings.ToLower(sortBy) {
	case "no_transaksi", "payment_no":
		query = query.Order("customer_payments.payment_no " + sortDir)
	case "pelanggan", "customer":
		query = query.Joins("LEFT JOIN customers ON customers.id = customer_payments.customer_id").Order("customers.name " + sortDir)
	case "total":
		query = query.Order("customer_payments.total_amount " + sortDir)
	default:
		query = query.Order("customer_payments.date " + sortDir)
	}

	var payments []models.CustomerPayment
	if err := query.Preload("Customer").
		Preload("Bank").
		Preload("User").
		Preload("Details.Sale").
		Preload("Details.SalesOrder").
		Preload("Returns").
		Find(&payments).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar pembayaran piutang", err.Error())
		return
	}

	utils.SendSuccess(c, "Daftar pembayaran piutang", payments)
}

// GetCustomerPaymentByID mengembalikan detail satu transaksi Bayar Piutang (faktur, potongan, retur).
func (h *SalesHandler) GetCustomerPaymentByID(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)

	var payment models.CustomerPayment
	payQ := database.DB.Where("id = ? AND company_id = ?", id, companyID)
	if s := salesScopeOf(c); s != nil {
		payQ = payQ.Preload("Details", s.payDetail("customer_payment_details"))
	}
	if err := payQ.
		Preload("Customer").
		Preload("Bank").
		Preload("User").
		Preload("Modifier").
		Preload("Details.Sale").
		Preload("Details.SalesOrder").
		Preload("Returns.Sale").
		First(&payment).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pembayaran piutang tidak ditemukan", err.Error())
		return
	}

	var account *models.Account
	accID := payment.AccountID
	if accID == nil && payment.Bank != nil {
		accID = payment.Bank.AccountID
	}
	if accID != nil {
		var acc models.Account
		if err := database.DB.First(&acc, *accID).Error; err == nil {
			account = &acc
		}
	}

	attachCustomerPaymentReturns(&payment)

	// Akun kas untuk retur yang dananya dikembalikan
	retAccounts := map[string]models.Account{}
	for _, r := range payment.Returns {
		if r.CashAccountID != nil {
			var acc models.Account
			if err := database.DB.First(&acc, *r.CashAccountID).Error; err == nil {
				retAccounts[r.ID.String()] = acc
			}
		}
	}

	utils.SendSuccess(c, "Detail Pembayaran Piutang", gin.H{
		"payment":         payment,
		"account":         account,
		"return_accounts": retAccounts,
	})
}

// attachCustomerPaymentReturns melengkapi daftar retur sebuah pembayaran piutang: retur yang dipakai
// sebagian di pembayaran ini ikut tampil, dan tiap retur diberi AmountInPayment.
func attachCustomerPaymentReturns(payment *models.CustomerPayment) {
	var cuts []models.SalesReturnDebtCut
	database.DB.Where("customer_payment_id = ?", payment.ID).Find(&cuts)
	cutByReturn := map[uuid.UUID]float64{}
	for _, ct := range cuts {
		cutByReturn[ct.SalesReturnID] += ct.Amount
	}
	have := map[uuid.UUID]bool{}
	for _, r := range payment.Returns {
		have[r.ID] = true
	}
	var missing []uuid.UUID
	for rid := range cutByReturn {
		if !have[rid] {
			missing = append(missing, rid)
		}
	}
	if len(missing) > 0 {
		var extra []models.SalesReturn
		database.DB.Where("id IN ?", missing).Preload("Sale").Find(&extra)
		payment.Returns = append(payment.Returns, extra...)
	}
	for i := range payment.Returns {
		r := &payment.Returns[i]
		amt := cutByReturn[r.ID]
		if r.RefundAmount > 0 && r.CustomerPaymentID != nil && *r.CustomerPaymentID == payment.ID {
			amt += r.RefundAmount
		}
		if amt <= 0 {
			amt = r.TotalAmount
		}
		r.AmountInPayment = math.Round(amt*100) / 100
		r.SettleRemaining = salesReturnRemaining(r)
	}
}

func (h *SalesHandler) CreateCustomerPayment(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: Petugas gudang tidak memiliki wewenang untuk mencatat pembayaran piutang pelanggan. Proses ini dilakukan oleh Admin / Keuangan.", nil)
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		CustomerID    uuid.UUID  `json:"customer_id" binding:"required"`
		AccountID     *uuid.UUID `json:"account_id"`
		BankID        *uuid.UUID `json:"bank_id"`
		PaymentMethod string     `json:"payment_method" binding:"required"`
		BGCheckNo     string     `json:"bg_check_no"`
		Notes         string     `json:"notes"`
		Date          string     `json:"date"` // tanggal terima (YYYY-MM-DD), kosong = hari ini
		Allocations   []struct {
			SourceType   string     `json:"source_type"` // "SALE" or "SALES_ORDER"
			SaleID       *uuid.UUID `json:"sale_id"`
			SalesOrderID *uuid.UUID `json:"sales_order_id"`
			AmountPaid   float64    `json:"amount_paid"`
			Discount     float64    `json:"discount"`
		} `json:"allocations"`
		// Retur yang ikut diselesaikan dalam transaksi ini (dicentang di form Bayar Piutang)
		Returns []struct {
			ReturnID       uuid.UUID  `json:"return_id"`
			SettlementType string     `json:"settlement_type"` // POTONG_PIUTANG | KEMBALI_DANA_KAS
			SaleID         *uuid.UUID `json:"sale_id"`
			// Rincian potong piutang bila nilai retur dibagi ke beberapa faktur
			Cuts []salesReturnCutReq `json:"cuts"`
		} `json:"returns"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pembayaran piutang tidak valid", err.Error())
		return
	}

	hasAllocation := false
	for _, a := range req.Allocations {
		if a.AmountPaid > 0 || a.Discount > 0 {
			hasAllocation = true
			break
		}
	}
	if !hasAllocation && len(req.Returns) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Pilih setidaknya satu faktur piutang atau retur yang akan diproses", nil)
		return
	}

	// Tanggal terima: boleh mundur, tidak boleh ke depan, tidak boleh sebelum tanggal faktur
	payDate := time.Now()
	if strings.TrimSpace(req.Date) != "" {
		d, errD := time.ParseInLocation("2006-01-02", strings.TrimSpace(req.Date), time.Local)
		if errD != nil {
			utils.SendError(c, http.StatusBadRequest, "Tanggal terima pembayaran tidak valid", nil)
			return
		}
		if d.After(payDate) {
			utils.SendError(c, http.StatusBadRequest, "Tanggal terima pembayaran tidak boleh melebihi hari ini", nil)
			return
		}
		if d.Format("2006-01-02") != payDate.Format("2006-01-02") {
			payDate = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.Local)
		}
	}
	for _, al := range req.Allocations {
		if al.SaleID == nil || *al.SaleID == uuid.Nil || (al.AmountPaid <= 0 && al.Discount <= 0) {
			continue
		}
		var sd models.Sale
		if errS := database.DB.Select("invoice_no, date").Where("id = ? AND company_id = ?", *al.SaleID, companyID).First(&sd).Error; errS == nil &&
			payDate.Format("2006-01-02") < sd.Date.Format("2006-01-02") {
			utils.SendError(c, http.StatusBadRequest,
				fmt.Sprintf("Tanggal terima (%s) tidak boleh sebelum tanggal faktur %s (%s)", payDate.Format("02/01/2006"), sd.InvoiceNo, sd.Date.Format("02/01/2006")), nil)
			return
		}
	}

	tx := database.DB.Begin()

	// Muat retur yang akan diselesaikan bersama pembayaran ini
	returnsToSettle := make([]models.SalesReturn, len(req.Returns))
	var totalReturn float64
	for i, r := range req.Returns {
		if err := tx.Where("id = ? AND company_id = ?", r.ReturnID, companyID).Preload("Customer").First(&returnsToSettle[i]).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusNotFound, "Retur penjualan tidak ditemukan", nil)
			return
		}
		if returnsToSettle[i].CustomerID != req.CustomerID {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Retur %s bukan milik pelanggan yang dipilih.", returnsToSettle[i].ReturnNo), nil)
			return
		}
	}

	payNo, err := services.GenerateDocNumber(tx, companyID, "PAY_IN")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor penerimaan", err.Error())
		return
	}

	var totalAmount float64
	var totalDiscount float64
	for _, a := range req.Allocations {
		totalAmount += a.AmountPaid
		totalDiscount += a.Discount
	}

	payment := models.CustomerPayment{
		CompanyID:     companyID,
		BranchID:      branchID,
		CustomerID:    req.CustomerID,
		PaymentNo:     payNo,
		Date:          payDate,
		BankID:        req.BankID,
		AccountID:     req.AccountID,
		PaymentMethod: req.PaymentMethod,
		BGCheckNo:     req.BGCheckNo,
		TotalAmount:   totalAmount,
		TotalDiscount: totalDiscount,
		TotalReturn:   totalReturn,
		Notes:         req.Notes,
		CreatedBy:     userID,
	}

	if err := tx.Create(&payment).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat pelunasan piutang", err.Error())
		return
	}

	// 1) Selesaikan retur lebih dulu (memotong sisa piutang faktur / kas keluar), ditautkan ke pembayaran ini
	var retCashAccID *uuid.UUID
	if req.AccountID != nil && *req.AccountID != uuid.Nil {
		retCashAccID = req.AccountID
	} else if req.BankID != nil && *req.BankID != uuid.Nil {
		var bank models.Bank
		if errBank := tx.First(&bank, *req.BankID).Error; errBank == nil && bank.AccountID != nil {
			retCashAccID = bank.AccountID
		}
	}
	returnCutBySale := map[uuid.UUID]float64{}
	var returnCutOrder []uuid.UUID
	for i, r := range req.Returns {
		ret := &returnsToSettle[i]
		if sErr := settleSalesReturnTx(tx, ret, r.SettlementType, r.SaleID, retCashAccID, req.Notes, companyID, branchID, userID, &payment.ID, r.Cuts...); sErr != nil {
			tx.Rollback()
			utils.SendError(c, sErr.Status, sErr.Message, sErr.Detail)
			return
		}
		totalReturn += ret.SettledNow
		// Hanya potongan yang dibuat oleh pembayaran ini (retur bisa dipakai bertahap)
		var nowCuts []models.SalesReturnDebtCut
		tx.Where("sales_return_id = ? AND customer_payment_id = ?", ret.ID, payment.ID).Find(&nowCuts)
		for _, ct := range nowCuts {
			if _, ok := returnCutBySale[ct.SaleID]; !ok {
				returnCutOrder = append(returnCutOrder, ct.SaleID)
			}
			returnCutBySale[ct.SaleID] += ct.Amount
		}
	}
	if totalReturn > 0 {
		tx.Model(&payment).Update("total_return", math.Round(totalReturn*100)/100)
	}

	// 2) Alokasi bayar kas / potongan ke faktur
	for _, a := range req.Allocations {
		if a.AmountPaid == 0 && a.Discount == 0 {
			continue
		}
		totalDeduction := a.AmountPaid + a.Discount
		if (a.SalesOrderID != nil && *a.SalesOrderID != uuid.Nil) || a.SourceType == "SALES_ORDER" {
			targetSOID := a.SalesOrderID
			if targetSOID == nil && a.SaleID != nil {
				targetSOID = a.SaleID
			}
			if targetSOID == nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Pesanan penjualan tidak ditemukan", nil)
				return
			}
			if payRejected(c, tx, checkPayment(tx, payDocSO, companyID, req.CustomerID, *targetSOID, a.AmountPaid, a.Discount)) {
				return
			}
			var so models.SalesOrder
			if err := tx.First(&so, targetSOID).Error; err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Pesanan penjualan tidak ditemukan", nil)
				return
			}

			so.PaidAmount += a.AmountPaid
			so.RemainingAmount -= totalDeduction
			if so.RemainingAmount <= 0 {
				so.PaymentStatus = "PAID"
				so.RemainingAmount = 0
			} else {
				so.PaymentStatus = "PARTIAL"
			}
			tx.Save(&so)

			detail := models.CustomerPaymentDetail{
				CustomerPaymentID: payment.ID,
				SalesOrderID:      targetSOID,
				AmountPaid:        a.AmountPaid,
				Discount:          a.Discount,
			}
			tx.Create(&detail)
		} else {
			if a.SaleID == nil || *a.SaleID == uuid.Nil {
				payRejected(c, tx, docErr("Ada pembayaran tanpa faktur. Muat ulang halaman lalu coba lagi"))
				return
			}
			if payRejected(c, tx, checkPayment(tx, payDocSale, companyID, req.CustomerID, *a.SaleID, a.AmountPaid, a.Discount)) {
				return
			}
			var s models.Sale
			if err := tx.First(&s, *a.SaleID).Error; err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, "Faktur penjualan tidak ditemukan", nil)
				return
			}

			s.PaidAmount += a.AmountPaid
			s.RemainingAmount -= totalDeduction
			if s.RemainingAmount <= 0 {
				s.PaymentStatus = "PAID"
				s.RemainingAmount = 0
			} else {
				s.PaymentStatus = "PARTIAL"
			}
			tx.Save(&s)

			detail := models.CustomerPaymentDetail{
				CustomerPaymentID: payment.ID,
				SaleID:            a.SaleID,
				AmountPaid:        a.AmountPaid,
				Discount:          a.Discount,
				ReturnAmount:      returnCutBySale[*a.SaleID],
			}
			delete(returnCutBySale, *a.SaleID)
			tx.Create(&detail)
		}
	}

	// Faktur yang hanya dibayar dengan retur (tanpa bayar kas) tetap dicatat di rincian pembayaran
	for _, sid := range returnCutOrder {
		cut, ok := returnCutBySale[sid]
		if !ok {
			continue
		}
		saleID := sid
		tx.Create(&models.CustomerPaymentDetail{
			CustomerPaymentID: payment.ID,
			SaleID:            &saleID,
			AmountPaid:        0,
			Discount:          0,
			ReturnAmount:      cut,
		})
	}

	if totalAmount+totalDiscount <= 0 {
		// Transaksi hanya berisi penyelesaian retur (jurnal retur sudah dibuat per retur)
		if err := tx.Commit().Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pembayaran piutang: "+err.Error(), nil)
			return
		}
		utils.SendCreated(c, "Penyelesaian retur penjualan berhasil dicatat", payment)
		return
	}

	debitAccount := "1-1110"
	var kasAcc models.Account
	if req.AccountID != nil {
		if errAcc := tx.First(&kasAcc, *req.AccountID).Error; errAcc == nil && kasAcc.Code != "" {
			debitAccount = kasAcc.Code
		}
	} else if req.BankID != nil {
		var bank models.Bank
		if errBank := tx.First(&bank, *req.BankID).Error; errBank == nil && bank.AccountID != nil {
			if errAcc := tx.First(&kasAcc, *bank.AccountID).Error; errAcc == nil && kasAcc.Code != "" {
				debitAccount = kasAcc.Code
			}
		}
	} else if req.PaymentMethod != "CASH" && req.PaymentMethod != "TUNAI" {
		debitAccount = "1-1120"
	}

	custReceivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	totalReceivableSettled := totalAmount + totalDiscount
	entries := []services.JournalEntryParam{
		{AccountCode: debitAccount, Debit: totalAmount, Credit: 0, Description: "Penerimaan Kas/Bank dari Pelanggan"},
	}
	if totalDiscount > 0 {
		salesDiscAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "ar_discount", "sales_discount", "4-1400", "KERINGANAN PIUTANG", "REVENUE", "SALES", "DEBIT")
		entries = append(entries, services.JournalEntryParam{
			AccountCode: salesDiscAcc,
			Debit:       totalDiscount,
			Credit:      0,
			Description: fmt.Sprintf("Keringanan Piutang Penjualan (%s)", payment.PaymentNo),
		})
	}
	entries = append(entries, services.JournalEntryParam{
		AccountCode: custReceivableAcc,
		Debit:       0,
		Credit:      totalReceivableSettled,
		Description: "Pelunasan Piutang Usaha",
	})

	_, err = services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        payDate,
		RefType:     "PAYMENT_IN",
		RefNo:       payment.PaymentNo,
		Description: fmt.Sprintf("Penerimaan Pelunasan Piutang (%s)", payment.PaymentNo),
		CreatedBy:   userID,
		Entries:     entries,
	})
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal penerimaan pembayaran: "+err.Error(), nil)
		return
	}

	if kasAcc.ID != uuid.Nil {
		trxNo, _ := services.GenerateDocNumber(tx, companyID, "BKM")
		var cust models.Customer
		custName := "Pelanggan"
		if errCust := tx.First(&cust, payment.CustomerID).Error; errCust == nil && cust.Name != "" {
			custName = cust.Name
		}
		var piutangAcc models.Account
		_ = tx.Where("company_id = ? AND code = ?", companyID, custReceivableAcc).First(&piutangAcc).Error

		cashTrx := models.CashTransaction{
			CompanyID:      companyID,
			BranchID:       branchID,
			TrxNo:          trxNo,
			Date:           payment.Date,
			Type:           "IN",
			AccountID:      kasAcc.ID,
			Amount:         payment.TotalAmount,
			PayeeRecipient: custName,
			Description:    fmt.Sprintf("Penerimaan Pelunasan Piutang %s (%s)", payment.PaymentNo, custName),
			CreatedBy:      userID,
		}
		if piutangAcc.ID != uuid.Nil {
			cashTrx.OppositeAccID = &piutangAcc.ID
		}
		tx.Create(&cashTrx)
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Pelunasan piutang pelanggan berhasil diproses", payment)
}

// reverseCustomerPaymentTx membalik seluruh efek pembayaran piutang: retur yang ikut
// diselesaikan, alokasi ke faktur/SO, jurnal PAYMENT_IN, dan transaksi kas masuk.
// Dipakai saat pembayaran dihapus maupun saat BG/Cek pelanggan ditolak bank.
func reverseCustomerPaymentTx(tx *gorm.DB, payment *models.CustomerPayment, companyID, userID uuid.UUID) {
	if len(payment.Details) == 0 {
		tx.Where("customer_payment_id = ?", payment.ID).Find(&payment.Details)
	}
	// Batalkan penyelesaian retur yang ikut dalam pembayaran ini (sisa piutang & kas dikembalikan)
	var linkedReturns []models.SalesReturn
	tx.Where("company_id = ? AND (customer_payment_id = ? OR id IN (SELECT sales_return_id FROM sales_return_debt_cuts WHERE customer_payment_id = ? AND deleted_at IS NULL))", companyID, payment.ID, payment.ID).Find(&linkedReturns)
	for i := range linkedReturns {
		unsettleSalesReturnTx(tx, &linkedReturns[i], companyID, userID, payment.ID, payment.PaymentNo)
	}
	if len(linkedReturns) > 0 {
		_ = services.SyncAllAccountBalances(tx, companyID)
	}

	// Revert sale / sales order balances
	for _, d := range payment.Details {
		if d.AmountPaid == 0 && d.Discount == 0 {
			continue // baris hanya berisi potongan retur (sudah dikembalikan di atas)
		}
		totalDeduction := d.AmountPaid + d.Discount
		if d.SalesOrderID != nil {
			var so models.SalesOrder
			if err := tx.First(&so, *d.SalesOrderID).Error; err == nil {
				so.PaidAmount -= d.AmountPaid
				so.RemainingAmount += totalDeduction
				if so.RemainingAmount >= so.TotalAmount || so.PaidAmount <= 0 {
					so.PaymentStatus = "TEMPO"
					so.RemainingAmount = so.TotalAmount
				} else {
					so.PaymentStatus = "PARTIAL"
				}
				tx.Save(&so)
			}
		} else if d.SaleID != nil {
			var s models.Sale
			if err := tx.First(&s, *d.SaleID).Error; err == nil {
				s.PaidAmount -= d.AmountPaid
				if s.PaidAmount < 0 {
					s.PaidAmount = 0
				}
				// Sisa piutang dikembalikan sebesar bayar + potongan saja, agar potongan retur lain pada faktur ini tidak ikut hilang
				s.RemainingAmount, s.PaymentStatus = recomputeDebtStatus(s.TotalAmount, s.PaidAmount, s.RemainingAmount+totalDeduction, "UNPAID")
				tx.Save(&s)
			}
		}
	}

	tx.Where("customer_payment_id = ?", payment.ID).Delete(&models.CustomerPaymentDetail{})

	// Jurnal penerimaan piutang & transaksi kas masuk ikut dibatalkan
	deleteExistingJournal(tx, companyID, "PAYMENT_IN", payment.PaymentNo)
	var cashTrxs []models.CashTransaction
	tx.Where("company_id = ? AND type = 'IN' AND (trx_no = ? OR description LIKE ?)", companyID, payment.PaymentNo, "%"+payment.PaymentNo+"%").Find(&cashTrxs)
	for _, ct := range cashTrxs {
		tx.Where("transaction_id = ?", ct.ID).Delete(&models.CashTransactionItem{})
		tx.Delete(&ct)
	}
	_ = services.SyncAllAccountBalances(tx, companyID)
}

func (h *SalesHandler) DeleteCustomerPayment(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	tx := database.DB.Begin()
	var payment models.CustomerPayment
	if err := tx.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Details").First(&payment).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Pembayaran piutang tidak ditemukan", nil)
		return
	}

	userID := c.MustGet("user_id").(uuid.UUID)
	// BG yang sudah dibatalkan sudah dibalik saat statusnya diubah ke BATAL
	if payment.CheckStatus != "BATAL" {
		reverseCustomerPaymentTx(tx, &payment, companyID, userID)
	}
	if err := tx.Delete(&payment).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus pembayaran piutang", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Pembayaran piutang berhasil dihapus", nil)
}

func (h *SalesHandler) GetCustomerBGChecks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	customerID := c.Query("customer_id")
	bgNo := c.Query("bg_no")
	showAll := c.Query("show_all") == "true"

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)
	if !showAll {
		query = query.Where("payment_method ILIKE ? OR bg_check_no != ''", "%BG%")
	}
	if customerID != "" && customerID != "all" {
		query = query.Where("customer_id = ?", customerID)
	}
	if s := salesScopeOf(c); s != nil {
		query = query.Where(s.payment("customer_payments"))
	}
	if bgNo != "" {
		query = query.Where("bg_check_no ILIKE ? OR payment_no ILIKE ?", "%"+bgNo+"%", "%"+bgNo+"%")
	}

	var payments []models.CustomerPayment
	if err := query.Preload("Customer").
		Preload("Bank").
		Order("date DESC").Find(&payments).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data status lunas BG/Cek", err.Error())
		return
	}

	utils.SendSuccess(c, "Daftar status lunas BG/Cek piutang", payments)
}

func (h *SalesHandler) UpdateCustomerBGCheckStatus(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		IsCleared   bool       `json:"is_cleared"`
		ClearedDate *time.Time `json:"cleared_date"`
		CheckStatus string     `json:"check_status"` // kosong / BATAL (ditolak bank)
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data status tidak valid", err.Error())
		return
	}

	var payment models.CustomerPayment
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&payment).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pembayaran tidak ditemukan", nil)
		return
	}

	cancel := strings.EqualFold(strings.TrimSpace(req.CheckStatus), "BATAL")
	if payment.CheckStatus == "BATAL" {
		if cancel {
			utils.SendSuccess(c, "BG/Cek sudah berstatus ditolak", payment)
			return
		}
		utils.SendError(c, http.StatusBadRequest, "BG/Cek ini sudah ditolak dan pembayarannya sudah dibalik. Catat pembayaran baru bila pelanggan membayar ulang.", nil)
		return
	}

	tx := database.DB.Begin()
	msg := "Status lunas BG/Cek berhasil diperbarui"
	if cancel {
		// BG pelanggan ditolak bank: piutang dibuka kembali, jurnal & kas masuk dibalik
		reverseCustomerPaymentTx(tx, &payment, companyID, userID)
		payment.CheckStatus = "BATAL"
		payment.IsCleared = false
		payment.ClearedDate = nil
		note := fmt.Sprintf("BG/Cek ditolak %s, pembayaran dibalik (piutang dibuka kembali)", time.Now().Format("02/01/2006 15:04"))
		if strings.TrimSpace(payment.Notes) != "" {
			payment.Notes = payment.Notes + " | " + note
		} else {
			payment.Notes = note
		}
		msg = "BG/Cek ditolak. Piutang pada faktur terkait dibuka kembali dan jurnal penerimaan dibatalkan."
	} else {
		payment.IsCleared = req.IsCleared
		if req.ClearedDate != nil {
			payment.ClearedDate = req.ClearedDate
		} else if req.IsCleared {
			now := time.Now()
			payment.ClearedDate = &now
		} else {
			payment.ClearedDate = nil
		}
	}

	if err := tx.Omit(clause.Associations).Save(&payment).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status lunas", err.Error())
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status lunas", err.Error())
		return
	}

	utils.SendSuccess(c, msg, payment)
}

func (h *SalesHandler) GetSalesCommissions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Scopes(branchScope(c, "sales_commission_payments.branch_id")).Where("sales_commission_payments.company_id = ?", companyID)
	if s := salesScopeOf(c); s != nil {
		query = query.Where("sales_commission_payments.sales_rep_id IN ?", s.reps)
	}

	if search := c.Query("search"); search != "" {
		query = query.Joins("LEFT JOIN sales_representatives ON sales_representatives.id = sales_commission_payments.sales_rep_id").
			Where("sales_commission_payments.payment_no ILIKE ? OR sales_representatives.name ILIKE ? OR sales_representatives.code ILIKE ? OR sales_commission_payments.notes ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("sales_commission_payments.date >= ?", startDate)
	}
	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("sales_commission_payments.date <= ?", inclusiveEndDate(endDate))
	}

	var commissions []models.SalesCommissionPayment
	if err := query.Preload("SalesRep").
		Preload("User").
		Order("sales_commission_payments.date DESC").Find(&commissions).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar insentif sales", err.Error())
		return
	}

	utils.SendSuccess(c, "Daftar pembayaran insentif sales", commissions)
}

func (h *SalesHandler) DeleteSalesCommission(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var comm models.SalesCommissionPayment
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&comm).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pembayaran insentif tidak ditemukan", nil)
		return
	}
	tx := database.DB.Begin()
	deleteExistingJournal(tx, companyID, "SALES_COMMISSION", comm.PaymentNo)
	// Pembayaran dari Insentif Sales: lepaskan tautannya agar bisa dibayar ulang
	var incPeriods []uuid.UUID
	tx.Model(&models.IncentivePayout{}).Where("commission_pay_id = ?", comm.ID).Pluck("period_id", &incPeriods)
	if len(incPeriods) > 0 {
		tx.Model(&models.IncentivePayout{}).Where("commission_pay_id = ?", comm.ID).Updates(map[string]interface{}{"commission_pay_id": nil, "payment_no": ""})
		tx.Model(&models.IncentivePeriod{}).Where("id IN ? AND status = ?", incPeriods, models.IncentivePaid).Updates(map[string]interface{}{"status": models.IncentiveApproved, "paid_at": nil, "paid_by": nil})
	}
	if err := tx.Delete(&comm).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus insentif sales", err.Error())
		return
	}
	_ = services.SyncAllAccountBalances(tx, companyID)
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Pembayaran insentif berhasil dihapus", nil)
}

func (h *SalesHandler) GetSalesCommissionBGChecks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	salesRepID := c.Query("sales_rep_id")
	bgNo := c.Query("bg_no")
	showAll := c.Query("show_all") == "true"

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)
	if !showAll {
		query = query.Where("payment_method ILIKE ? OR bg_check_no != ''", "%BG%")
	}
	if salesRepID != "" && salesRepID != "all" {
		query = query.Where("sales_rep_id = ?", salesRepID)
	}
	if s := salesScopeOf(c); s != nil {
		query = query.Where("sales_rep_id IN ?", s.reps)
	}
	if bgNo != "" {
		query = query.Where("bg_check_no ILIKE ? OR payment_no ILIKE ?", "%"+bgNo+"%", "%"+bgNo+"%")
	}

	var commissions []models.SalesCommissionPayment
	if err := query.Preload("SalesRep").
		Order("date DESC").Find(&commissions).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data status lunas BG/Cek insentif sales", err.Error())
		return
	}

	utils.SendSuccess(c, "Daftar status lunas BG/Cek insentif sales", commissions)
}

func (h *SalesHandler) UpdateSalesCommissionBGCheckStatus(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var req struct {
		IsCleared   bool       `json:"is_cleared"`
		ClearedDate *time.Time `json:"cleared_date"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data status tidak valid", err.Error())
		return
	}

	var comm models.SalesCommissionPayment
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&comm).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pembayaran insentif tidak ditemukan", nil)
		return
	}

	comm.IsCleared = req.IsCleared
	if req.ClearedDate != nil {
		comm.ClearedDate = req.ClearedDate
	} else if req.IsCleared {
		now := time.Now()
		comm.ClearedDate = &now
	} else {
		comm.ClearedDate = nil
	}

	if err := database.DB.Save(&comm).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status lunas insentif", err.Error())
		return
	}

	utils.SendSuccess(c, "Status lunas BG/Cek insentif sales berhasil diperbarui", comm)
}

// ==========================================
// 7. SALES DELIVERIES
// ==========================================

func (h *SalesHandler) GetDeliveries(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)
	if s := salesScopeOf(c); s != nil {
		query = query.Where("delivery_no IN (SELECT x.delivery_order_no FROM sales x WHERE x.company_id = ? AND x.delivery_order_no <> '' AND ?)", companyID, s.sale("x"))
	}

	if search := c.Query("search"); search != "" {
		query = query.Where("delivery_no ILIKE ? OR recipient ILIKE ? OR tracking_no ILIKE ? OR courier ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if trackingNo := c.Query("tracking_no"); trackingNo != "" {
		query = query.Where("tracking_no ILIKE ?", "%"+trackingNo+"%")
	}
	if courier := c.Query("courier"); courier != "" && courier != "all" {
		query = query.Where("courier ILIKE ?", "%"+courier+"%")
	}
	if status := c.Query("status"); status != "" && status != "Semua" {
		query = query.Where("status = ?", status)
	}

	var deliveries []models.SalesDelivery
	if err := query.Preload("User").Order("delivery_date DESC").Find(&deliveries).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data pengiriman", err.Error())
		return
	}

	utils.SendSuccess(c, "Data pengiriman penjualan", deliveries)
}

func (h *SalesHandler) CreateDelivery(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		TrackingNo string  `json:"tracking_no"`
		Courier    string  `json:"courier"`
		Sender     string  `json:"sender"`
		Recipient  string  `json:"recipient" binding:"required"`
		TotalOrder float64 `json:"total_order"`
		Status     string  `json:"status"`
		Notes      string  `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pengiriman tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	delNo, err := services.GenerateDocNumber(tx, companyID, "SJ")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor surat jalan", err.Error())
		return
	}

	status := "DIKIRIM"
	if req.Status != "" {
		status = req.Status
	}
	courier := "JNE"
	if req.Courier != "" {
		courier = req.Courier
	}
	sender := companyName(companyID)
	if req.Sender != "" {
		sender = req.Sender
	}

	del := models.SalesDelivery{
		CompanyID:    companyID,
		BranchID:     branchID,
		DeliveryNo:   delNo,
		TrackingNo:   req.TrackingNo,
		Courier:      courier,
		Sender:       sender,
		Recipient:    req.Recipient,
		TotalOrder:   req.TotalOrder,
		Status:       status,
		DeliveryDate: time.Now(),
		Notes:        req.Notes,
		CreatedBy:    userID,
	}

	if err := tx.Create(&del).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pengiriman", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Data pengiriman berhasil dibuat", del)
}

func (h *SalesHandler) UpdateDelivery(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var del models.SalesDelivery
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&del).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pengiriman tidak ditemukan", nil)
		return
	}

	var req struct {
		TrackingNo string `json:"tracking_no"`
		Status     string `json:"status"`
		Courier    string `json:"courier"`
		Notes      string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if req.TrackingNo != "" {
		del.TrackingNo = req.TrackingNo
	}
	if req.Status != "" {
		del.Status = req.Status
	}
	if req.Courier != "" {
		del.Courier = req.Courier
	}
	if req.Notes != "" {
		del.Notes = req.Notes
	}

	if err := database.DB.Save(&del).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui pengiriman", err.Error())
		return
	}

	utils.SendSuccess(c, "Pengiriman berhasil diperbarui", del)
}

// ==========================================
// 8. CUSTOMER POINTS & POINT REPAIR
// ==========================================

func (h *SalesHandler) GetCustomerPoints(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	customerIDStr := c.Query("customer_id")

	type PointTransaction struct {
		TransactionNo   string    `json:"transaction_no"`
		TransactionType string    `json:"transaction_type"`
		Date            time.Time `json:"date"`
		TotalAmount     float64   `json:"total_amount"`
		PointAmount     float64   `json:"point_amount"`
		Notes           string    `json:"notes"`
	}

	pointTx := []PointTransaction{}
	var openingBalance, totalEarned, totalRedeemed, balance float64

	custID, err := uuid.Parse(customerIDStr)
	if err == nil && denyCustomerScope(c, custID) {
		return
	}
	if err == nil && custID != uuid.Nil {
		var start, end *time.Time
		if t, err := time.ParseInLocation("2006-01-02", c.Query("start_date"), time.Local); err == nil {
			start = &t
		}
		if t, err := time.ParseInLocation("2006-01-02", c.Query("end_date"), time.Local); err == nil {
			e := t.Add(24*time.Hour - time.Nanosecond)
			end = &e
		}

		base := database.DB.Model(&models.Sale{}).
			Where("company_id = ? AND customer_id = ? AND status <> 'CANCELLED'", companyID, custID)

		balance = customerPointBalance(database.DB, companyID, custID, uuid.Nil)
		if start != nil {
			base.Session(&gorm.Session{}).Where("date < ?", *start).
				Select("COALESCE(SUM(points_earned - points_redeemed), 0)").Scan(&openingBalance)
			var adjBefore float64
			database.DB.Model(&models.CustomerPointAdjustment{}).
				Select("COALESCE(SUM(points), 0)").
				Where("company_id = ? AND customer_id = ? AND date < ?", companyID, custID, *start).
				Scan(&adjBefore)
			openingBalance += adjBefore
		}

		// Saldo awal point & tutup point dalam periode
		adjQ := database.DB.Where("company_id = ? AND customer_id = ?", companyID, custID)
		if start != nil {
			adjQ = adjQ.Where("date >= ?", *start)
		}
		if end != nil {
			adjQ = adjQ.Where("date <= ?", *end)
		}
		var adjs []models.CustomerPointAdjustment
		adjQ.Order("date ASC").Find(&adjs)
		for _, a := range adjs {
			code, label := "SA", "Saldo awal point"
			if a.Type == pointAdjClosing {
				code, label = "TP", "Tutup point (hangus)"
			} else if a.Type == pointAdjReturn {
				code, label = "RJ", "Retur penjualan"
			}
			if a.Points >= 0 {
				totalEarned += a.Points
			} else {
				totalRedeemed += -a.Points
			}
			no := a.BatchNo
			if no == "" {
				no = label
			}
			notes := a.Notes
			if notes == "" {
				notes = label
			}
			pointTx = append(pointTx, PointTransaction{
				TransactionNo:   no,
				TransactionType: code,
				Date:            a.Date,
				PointAmount:     a.Points,
				Notes:           notes,
			})
		}

		q := base.Session(&gorm.Session{}).Where("points_earned <> 0 OR points_redeemed <> 0")
		if start != nil {
			q = q.Where("date >= ?", *start)
		}
		if end != nil {
			q = q.Where("date <= ?", *end)
		}
		var sales []models.Sale
		q.Order("date ASC").Find(&sales)

		for _, s := range sales {
			if s.PointsEarned != 0 {
				totalEarned += s.PointsEarned
				pointTx = append(pointTx, PointTransaction{
					TransactionNo:   s.InvoiceNo,
					TransactionType: "JL",
					Date:            s.Date,
					TotalAmount:     s.TotalAmount,
					PointAmount:     s.PointsEarned,
					Notes:           "Point dari penjualan " + s.InvoiceNo,
				})
			}
			if s.PointsRedeemed != 0 {
				totalRedeemed += s.PointsRedeemed
				pointTx = append(pointTx, PointTransaction{
					TransactionNo:   s.InvoiceNo,
					TransactionType: "TK",
					Date:            s.Date,
					TotalAmount:     s.PointDiscount,
					PointAmount:     -s.PointsRedeemed,
					Notes:           fmt.Sprintf("Tukar point jadi potongan %s", formatRupiah(s.PointDiscount)),
				})
			}
		}
	}

	sort.SliceStable(pointTx, func(i, j int) bool { return pointTx[i].Date.Before(pointTx[j].Date) })

	utils.SendSuccess(c, "Data point penjualan pelanggan", gin.H{
		"opening_balance":       openingBalance,
		"total_points_earned":   totalEarned,
		"total_points_redeemed": totalRedeemed,
		"balance":               balance,
		"transactions":          pointTx,
	})
}

func (h *SalesHandler) ProcessCustomerPointsFix(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	var req struct {
		CustomerID *uuid.UUID `json:"customer_id"`
		ProcessAll bool       `json:"process_all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data perbaikan point tidak valid", err.Error())
		return
	}
	if !req.ProcessAll && (req.CustomerID == nil || *req.CustomerID == uuid.Nil) {
		utils.SendError(c, http.StatusBadRequest, "Pilih pelanggan atau centang proses semua pelanggan", nil)
		return
	}

	setting, enabled := loadPointSetting(database.DB, companyID)
	if !enabled {
		utils.SendError(c, http.StatusBadRequest, "Point pelanggan belum diaktifkan. Atur tipe point & kelipatan belanja di Master > Point Pelanggan terlebih dahulu.", nil)
		return
	}

	// Hitung ulang point yang DIDAPAT setiap penjualan sesuai pengaturan saat ini.
	// Point yang sudah DITUKAR tidak diubah.
	query := database.DB.Where("company_id = ? AND status <> 'CANCELLED' AND NOT is_opening", companyID)
	if !req.ProcessAll {
		query = query.Where("customer_id = ?", *req.CustomerID)
	}
	var sales []models.Sale
	query.Select("id, customer_id, date, total_amount, shipping_fee, points_earned").Find(&sales)

	generalCache := map[uuid.UUID]bool{}
	customers := map[uuid.UUID]bool{}
	changed := 0
	tx := database.DB.Begin()
	for _, s := range sales {
		customers[s.CustomerID] = true
		general, ok := generalCache[s.CustomerID]
		if !ok {
			general = isGeneralCustomer(tx, companyID, s.CustomerID, setting)
			generalCache[s.CustomerID] = general
		}
		pts := 0.0
		if (!general || setting.NonMemberEarnPoints) && isPeriodActive(setting.CollectStartDate, setting.CollectEndDate, s.Date) {
			pts = math.Floor((s.TotalAmount - s.ShippingFee) / setting.InvoiceMultipleAmount)
			if pts < 0 {
				pts = 0
			}
		}
		if pts != s.PointsEarned {
			if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Update("points_earned", pts).Error; err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui point penjualan", err.Error())
				return
			}
			changed++
		}
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, fmt.Sprintf("Perbaikan point selesai: %d pelanggan, %d transaksi diperbarui", len(customers), changed), gin.H{
		"processed_count": len(customers),
		"sales_count":     len(sales),
		"updated_count":   changed,
	})
}

func syncSaleCashTransaction(tx *gorm.DB, sale *models.Sale, companyID, branchID, userID uuid.UUID, cashCode string, effectivePaid float64) {
	var existingCashTrx models.CashTransaction
	descPattern := "%" + sale.InvoiceNo + "%"
	err := tx.Where("company_id = ? AND type = 'IN' AND description LIKE ?", companyID, descPattern).First(&existingCashTrx).Error

	if effectivePaid <= 0 {
		// Bayar multi metode punya beberapa kas masuk: hapus semuanya
		var olds []models.CashTransaction
		tx.Where("company_id = ? AND type = 'IN' AND description LIKE ?", companyID, "Penerimaan Kas/Bank Penjualan Faktur "+sale.InvoiceNo+" (%").Find(&olds)
		if len(olds) == 0 && err == nil {
			olds = append(olds, existingCashTrx)
		}
		for i := range olds {
			tx.Where("transaction_id = ?", olds[i].ID).Delete(&models.CashTransactionItem{})
			tx.Delete(&olds[i])
		}
		return
	}

	if cashCode == "" {
		cashCode = "1-1110"
	}

	var kasAcc models.Account
	if errKas := tx.Where("company_id = ? AND code = ?", companyID, cashCode).First(&kasAcc).Error; errKas != nil {
		if errK2 := tx.Where("company_id = ? AND code = '1-1110'", companyID).First(&kasAcc).Error; errK2 != nil {
			tx.Where("company_id = ? AND subtype = 'CASH_BANK' AND is_header = false", companyID).First(&kasAcc)
		}
	}

	var revenueAcc models.Account
	_ = tx.Where("company_id = ? AND code = '4-1000'", companyID).First(&revenueAcc).Error

	var customer models.Customer
	customerName := "Pelanggan Umum"
	if sale.CustomerID != uuid.Nil {
		if errCust := tx.First(&customer, sale.CustomerID).Error; errCust == nil && customer.Name != "" {
			customerName = customer.Name
		}
	}

	desc := fmt.Sprintf("Penerimaan Kas/Bank Penjualan Faktur %s (%s)", sale.InvoiceNo, customerName)

	if err == nil {
		existingCashTrx.Amount = effectivePaid
		existingCashTrx.Date = sale.Date
		existingCashTrx.AccountID = kasAcc.ID
		if revenueAcc.ID != uuid.Nil {
			existingCashTrx.OppositeAccID = &revenueAcc.ID
		}
		existingCashTrx.PayeeRecipient = customerName
		existingCashTrx.Description = desc
		tx.Save(&existingCashTrx)
	} else {
		trxNo, _ := services.GenerateDocNumber(tx, companyID, "BKM")
		cashTrx := models.CashTransaction{
			CompanyID:      companyID,
			BranchID:       branchID,
			TrxNo:          trxNo,
			Date:           sale.Date,
			Type:           "IN",
			AccountID:      kasAcc.ID,
			Amount:         effectivePaid,
			PayeeRecipient: customerName,
			Description:    desc,
			CreatedBy:      userID,
		}
		if revenueAcc.ID != uuid.Nil {
			cashTrx.OppositeAccID = &revenueAcc.ID
		}
		tx.Create(&cashTrx)
	}
}

// GetSalesOrderPrintData returns formatted printable dot-matrix data matching PBF standard for Sales Orders
func (h *SalesHandler) GetSalesOrderPrintData(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").
		Preload("Warehouse").
		Preload("SalesRep").
		Preload("User").
		Preload("Items.Product").
		Preload("Items.Unit").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	var company models.Company
	database.DB.First(&company, companyID)
	companyInfo := unitPrintInfo(database.DB, &company, so.BranchID)

	saleEquivalent := gin.H{
		"id":               so.ID,
		"invoice_no":       so.OrderNo,
		"order_no":         so.OrderNo,
		"date":             so.Date,
		"due_date":         so.ExpectedDate,
		"status":           so.Status,
		"payment_status":   so.PaymentStatus,
		"customer":         so.Customer,
		"warehouse":        so.Warehouse,
		"sales_rep":        so.SalesRep,
		"user":             so.User,
		"items":            so.Items,
		"subtotal":         so.Subtotal,
		"discount":         so.Discount,
		"tax_amount":       so.TaxAmount,
		"tax_include":      so.TaxInclude,
		"total_amount":     so.TotalAmount,
		"paid_amount":      so.PaidAmount,
		"remaining_amount": so.RemainingAmount,
		"is_printed":       so.IsPrinted,
		"print_count":      so.PrintCount,
		"printed_at":       so.PrintedAt,
	}

	utils.SendSuccess(c, "Data cetak faktur pesanan penjualan", gin.H{
		"sales_order": so,
		"sale":        saleEquivalent,
		"company":     companyInfo,
	})
}

// PrintSalesOrder marks the sales order as printed (ONLY ALLOWED ONCE per PBF regulation)
func (h *SalesHandler) PrintSalesOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan penjualan tidak ditemukan", nil)
		return
	}

	if so.Status == "SELESAI" || so.Status == "COMPLETED" || so.ProcessStatus == "Selesai" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan Penjualan sudah selesai. Transaksi yang sudah selesai tidak dapat diedit.", nil)
		return
	}

	if so.IsPrinted || so.PrintCount > 0 {
		utils.SendError(c, http.StatusForbidden, "Faktur Pesanan Penjualan sudah pernah dicetak fisik sebelumnya (Regulasi PBF: 1 kali cetak)", nil)
		return
	}

	now := time.Now()
	so.IsPrinted = true
	so.PrintCount++
	so.PrintedAt = &now
	so.PrintedBy = &userID

	if err := database.DB.Save(&so).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate status cetak pesanan penjualan", err.Error())
		return
	}

	utils.SendSuccess(c, "Pesanan penjualan berhasil ditandai telah dicetak", gin.H{
		"is_printed":  so.IsPrinted,
		"print_count": so.PrintCount,
		"printed_at":  so.PrintedAt,
	})
}

// GetSalesOrderPaymentHistory returns full payment timeline for Sales Order
func (h *SalesHandler) GetSalesOrderPaymentHistory(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)

	var so models.SalesOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").Preload("Warehouse").Preload("SalesRep").Preload("User").
		First(&so).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan Penjualan tidak ditemukan", err.Error())
		return
	}

	type PaymentHistoryItem struct {
		ID            string    `json:"id"`
		Date          time.Time `json:"date"`
		TrxNo         string    `json:"trx_no"`
		Category      string    `json:"category"`
		PaymentMethod string    `json:"payment_method"`
		AccountName   string    `json:"account_name"`
		Amount        float64   `json:"amount"`
		Notes         string    `json:"notes"`
		CreatedBy     string    `json:"created_by"`
	}

	var history []PaymentHistoryItem

	// 1. Initial Cash Transaction for SO
	var cashTrx models.CashTransaction
	descPattern := "%" + so.OrderNo + "%"
	if err := database.DB.Preload("Account").Preload("User").
		Where("company_id = ? AND type = 'IN' AND (trx_no = ? OR description LIKE ?)", companyID, so.OrderNo, descPattern).
		First(&cashTrx).Error; err == nil {
		accName := "KAS BESAR"
		if cashTrx.Account != nil && cashTrx.Account.Name != "" {
			accName = fmt.Sprintf("%s (%s)", cashTrx.Account.Name, cashTrx.Account.Code)
		}
		userName := "Petugas"
		if cashTrx.User != nil && cashTrx.User.FullName != "" {
			userName = cashTrx.User.FullName
		}
		cat := "Pembayaran DP / Kas"
		if so.PaymentStatus == "PAID" {
			cat = "Pembayaran Tunai Lunas"
		} else if so.PaymentStatus == "DP" {
			cat = "Uang Muka (DP)"
		} else if so.PaymentStatus == "PARTIAL" {
			cat = "Pembayaran Sebagian"
		}
		history = append(history, PaymentHistoryItem{
			ID:            cashTrx.ID.String(),
			Date:          cashTrx.Date,
			TrxNo:         cashTrx.TrxNo,
			Category:      cat,
			PaymentMethod: "TUNAI",
			AccountName:   accName,
			Amount:        cashTrx.Amount,
			Notes:         cashTrx.Description,
			CreatedBy:     userName,
		})
	} else if so.PaidAmount > 0 || so.DPAmount > 0 {
		amt := so.PaidAmount
		if amt == 0 {
			amt = so.DPAmount
		}
		creator := "Petugas"
		if so.User != nil && so.User.FullName != "" {
			creator = so.User.FullName
		}
		history = append(history, PaymentHistoryItem{
			ID:            so.ID.String() + "-initial",
			Date:          so.Date,
			TrxNo:         so.OrderNo,
			Category:      "Uang Muka (DP)",
			PaymentMethod: "TUNAI",
			AccountName:   "KAS BESAR (1-1121)",
			Amount:        amt,
			Notes:         "Penerimaan pembayaran awal Pesanan Penjualan",
			CreatedBy:     creator,
		})
	}

	// 2. Subsequent payments via Bayar Piutang (CustomerPayment)
	var details []models.CustomerPaymentDetail
	database.DB.Where("sales_order_id = ?", so.ID).
		Preload("SalesOrder").
		Find(&details)

	for _, d := range details {
		var cp models.CustomerPayment
		if errCP := database.DB.Preload("Bank").Preload("User").Where("id = ?", d.CustomerPaymentID).First(&cp).Error; errCP == nil {
			accName := "Kas Tunai"
			if cp.Bank != nil && cp.Bank.Name != "" {
				accName = fmt.Sprintf("%s - %s", cp.Bank.Name, cp.Bank.AccountNumber)
			}
			userName := "Petugas"
			if cp.User != nil && cp.User.FullName != "" {
				userName = cp.User.FullName
			}
			history = append(history, PaymentHistoryItem{
				ID:            d.ID.String(),
				Date:          cp.Date,
				TrxNo:         cp.PaymentNo,
				Category:      "Bayar Piutang",
				PaymentMethod: cp.PaymentMethod,
				AccountName:   accName,
				Amount:        d.AmountPaid,
				Notes:         cp.Notes,
				CreatedBy:     userName,
			})
		}
	}

	utils.SendSuccess(c, "Riwayat Pembayaran SO", gin.H{
		"order":   so,
		"history": history,
	})
}

// GetSalePaymentHistory returns full payment timeline for Sales Invoice
func (h *SalesHandler) GetSalePaymentHistory(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)

	var s models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Customer").Preload("Warehouse").Preload("SalesRep").Preload("User").
		First(&s).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Faktur Penjualan tidak ditemukan", err.Error())
		return
	}

	type PaymentHistoryItem struct {
		ID            string    `json:"id"`
		Date          time.Time `json:"date"`
		TrxNo         string    `json:"trx_no"`
		Category      string    `json:"category"`
		PaymentMethod string    `json:"payment_method"`
		AccountName   string    `json:"account_name"`
		Amount        float64   `json:"amount"`
		Notes         string    `json:"notes"`
		CreatedBy     string    `json:"created_by"`
	}

	var history []PaymentHistoryItem

	// 1. Initial Cash Transaction for Sale
	// Transaksi kasir: satu baris per metode bayar
	var salePays []models.SalePayment
	if s.Channel == "KASIR" {
		database.DB.Preload("EMoney").Where("sale_id = ? AND account_id IS NOT NULL", s.ID).Order("created_at asc").Find(&salePays)
	}
	var cashTrx models.CashTransaction
	descPattern := "%" + s.InvoiceNo + "%"
	if len(salePays) > 0 {
		creator := "Petugas"
		if s.User != nil && s.User.FullName != "" {
			creator = s.User.FullName
		}
		for _, p := range salePays {
			var acc models.Account
			accName := "-"
			if err := database.DB.Select("id, code, name").First(&acc, *p.AccountID).Error; err == nil {
				accName = fmt.Sprintf("%s (%s)", acc.Name, acc.Code)
			}
			label := salePaymentLabel(p)
			note := "Pembayaran kasir " + label
			if p.ReferenceNo != "" && p.ReferenceNo != "TUNAI" {
				note += " - Ref: " + p.ReferenceNo
			}
			history = append(history, PaymentHistoryItem{
				ID:            p.ID.String(),
				Date:          s.Date,
				TrxNo:         s.InvoiceNo,
				Category:      "Pembayaran Kasir",
				PaymentMethod: label,
				AccountName:   accName,
				Amount:        p.Amount,
				Notes:         note,
				CreatedBy:     creator,
			})
		}
	} else if err := database.DB.Preload("Account").Preload("User").
		Where("company_id = ? AND type = 'IN' AND (trx_no = ? OR description LIKE ?)", companyID, s.InvoiceNo, descPattern).
		First(&cashTrx).Error; err == nil {
		accName := "KAS KECIL"
		if cashTrx.Account != nil && cashTrx.Account.Name != "" {
			accName = fmt.Sprintf("%s (%s)", cashTrx.Account.Name, cashTrx.Account.Code)
		}
		userName := "Petugas"
		if cashTrx.User != nil && cashTrx.User.FullName != "" {
			userName = cashTrx.User.FullName
		}
		cat := "Pembayaran Tunai Penjualan"
		if s.PaymentStatus == "PAID" {
			cat = "Pembayaran Tunai Lunas"
		} else if s.PaymentStatus == "PARTIAL" {
			cat = "Pembayaran DP / Sebagian"
		}
		history = append(history, PaymentHistoryItem{
			ID:            cashTrx.ID.String(),
			Date:          cashTrx.Date,
			TrxNo:         cashTrx.TrxNo,
			Category:      cat,
			PaymentMethod: "TUNAI",
			AccountName:   accName,
			Amount:        cashTrx.Amount,
			Notes:         cashTrx.Description,
			CreatedBy:     userName,
		})
	} else if s.PaidAmount > 0 {
		creator := "Petugas"
		if s.User != nil && s.User.FullName != "" {
			creator = s.User.FullName
		}
		history = append(history, PaymentHistoryItem{
			ID:            s.ID.String() + "-initial",
			Date:          s.Date,
			TrxNo:         s.InvoiceNo,
			Category:      "Pembayaran Awal Penjualan",
			PaymentMethod: "TUNAI",
			AccountName:   "KAS KECIL (1-1110)",
			Amount:        s.PaidAmount,
			Notes:         "Pembayaran awal Faktur Penjualan",
			CreatedBy:     creator,
		})
	}

	// 2. Subsequent payments via Bayar Piutang (CustomerPayment)
	var details []models.CustomerPaymentDetail
	database.DB.Where("sale_id = ?", s.ID).
		Preload("Sale").
		Find(&details)

	for _, d := range details {
		var cp models.CustomerPayment
		if errCP := database.DB.Preload("Bank").Preload("User").Where("id = ?", d.CustomerPaymentID).First(&cp).Error; errCP == nil {
			accName := "Kas Tunai"
			if cp.Bank != nil && cp.Bank.Name != "" {
				accName = fmt.Sprintf("%s - %s", cp.Bank.Name, cp.Bank.AccountNumber)
			}
			userName := "Petugas"
			if cp.User != nil && cp.User.FullName != "" {
				userName = cp.User.FullName
			}
			if d.AmountPaid > 0 {
				history = append(history, PaymentHistoryItem{
					ID:            d.ID.String(),
					Date:          cp.Date,
					TrxNo:         cp.PaymentNo,
					Category:      "Bayar Piutang",
					PaymentMethod: cp.PaymentMethod,
					AccountName:   accName,
					Amount:        d.AmountPaid,
					Notes:         cp.Notes,
					CreatedBy:     userName,
				})
			}
			if d.Discount > 0 {
				history = append(history, PaymentHistoryItem{
					ID:            d.ID.String() + "-disc",
					Date:          cp.Date,
					TrxNo:         cp.PaymentNo,
					Category:      "Potongan Piutang",
					PaymentMethod: "POTONGAN",
					AccountName:   "-",
					Amount:        d.Discount,
					Notes:         "Keringanan / potongan piutang",
					CreatedBy:     userName,
				})
			}
		}
	}

	// 3. Potongan piutang dari retur penjualan
	// (rincian per faktur di sales_return_debt_cuts; data lama lewat settled_sale_id)
	var cutReturns []models.SalesReturn
	database.DB.Where("company_id = ? AND settlement_status IN ('SETTLED', 'PARTIAL') AND settlement_type = 'POTONG_PIUTANG' AND (id IN (SELECT sales_return_id FROM sales_return_debt_cuts WHERE sale_id = ? AND deleted_at IS NULL) OR (settled_sale_id = ? AND NOT EXISTS (SELECT 1 FROM sales_return_debt_cuts dc WHERE dc.sales_return_id = sales_returns.id AND dc.deleted_at IS NULL)))", s.CompanyID, s.ID, s.ID).
		Order("settled_at asc").Find(&cutReturns)
	for _, r := range cutReturns {
		// Satu retur bisa memotong faktur ini di beberapa pembayaran → satu baris per pembayaran
		type cutGroup struct {
			payID  *uuid.UUID
			amount float64
			date   time.Time
		}
		var groups []*cutGroup
		var rows []models.SalesReturnDebtCut
		database.DB.Where("sales_return_id = ? AND sale_id = ?", r.ID, s.ID).Order("created_at asc").Find(&rows)
		if len(rows) == 0 {
			for _, ct := range salesReturnDebtCuts(database.DB, &r) {
				if ct.SaleID == s.ID {
					groups = append(groups, &cutGroup{payID: r.CustomerPaymentID, amount: ct.Amount})
				}
			}
		}
		byPay := map[string]*cutGroup{}
		for _, ct := range rows {
			key := ""
			if ct.CustomerPaymentID != nil {
				key = ct.CustomerPaymentID.String()
			}
			g, ok := byPay[key]
			if !ok {
				payID := ct.CustomerPaymentID
				if payID == nil {
					payID = r.CustomerPaymentID
				}
				g = &cutGroup{payID: payID, date: ct.CreatedAt}
				byPay[key] = g
				groups = append(groups, g)
			}
			g.amount += ct.Amount
		}
		for _, g := range groups {
			trxNo := r.ReturnNo
			if g.payID != nil {
				var cp models.CustomerPayment
				if err := database.DB.Select("payment_no").First(&cp, *g.payID).Error; err == nil {
					trxNo = cp.PaymentNo
				}
			}
			date := g.date
			if date.IsZero() {
				date = r.Date
				if r.SettledAt != nil {
					date = *r.SettledAt
				}
			}
			history = append(history, PaymentHistoryItem{
				ID:            r.ID.String(),
				Date:          date,
				TrxNo:         trxNo,
				Category:      "Potong Retur " + r.ReturnNo,
				PaymentMethod: "RETUR",
				AccountName:   "-",
				Amount:        math.Round(g.amount*100) / 100,
				Notes:         fmt.Sprintf("Retur %s memotong piutang faktur %s", r.ReturnNo, s.InvoiceNo),
				CreatedBy:     "-",
			})
		}
	}

	sort.SliceStable(history, func(i, j int) bool { return history[i].Date.Before(history[j].Date) })

	utils.SendSuccess(c, "Riwayat Pembayaran Penjualan", gin.H{
		"sale":    s,
		"history": history,
	})
}

// updatePostedCashierSale mengubah transaksi kasir (POS) yang sudah diposting: stok item lama dikembalikan
// ke batch asalnya, jurnal & kas lama dihapus, lalu transaksi diposting ulang dengan data baru
// (nomor faktur tetap). Ditolak bila transaksi sudah punya retur atau pembayaran piutang.
func updatePostedCashierSale(c *gin.Context, sale *models.Sale) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data ubah transaksi kasir tidak valid", err.Error())
		return
	}
	if len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Barang penjualan tidak boleh kosong", nil)
		return
	}
	if st, msg := kasirRetailOnly(sale.Channel, req.Items); st != 0 {
		utils.SendError(c, st, msg, nil)
		return
	}

	var retCount int64
	database.DB.Model(&models.SalesReturn{}).
		Where("company_id = ? AND status NOT IN ('CANCELLED', 'DITOLAK') AND (sale_id = ? OR id IN (SELECT sales_return_id FROM sales_return_items WHERE original_invoice_no = ? AND deleted_at IS NULL))", companyID, sale.ID, sale.InvoiceNo).
		Count(&retCount)
	if retCount > 0 {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Transaksi kasir %s sudah memiliki retur penjualan sehingga tidak dapat diubah.", sale.InvoiceNo), nil)
		return
	}
	var payCount int64
	database.DB.Model(&models.CustomerPaymentDetail{}).Where("sale_id = ?", sale.ID).Count(&payCount)
	if payCount > 0 {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Transaksi kasir %s sudah dibayar lewat Bayar Piutang sehingga tidak dapat diubah.", sale.InvoiceNo), nil)
		return
	}

	tx := database.DB.Begin()

	// Regulasi kasir retail: obat keras wajib resep, golongan lebih ketat ditolak
	if msg := checkRetailRx(tx, companyID, sale.CustomerID, true, req.Items, sale.ID); msg != "" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}

	// 1) Batalkan posting lama: stok kembali ke batch asal, item, pembayaran, jurnal & kas dihapus
	var oldItems []models.SaleItem
	tx.Where("sale_id = ?", sale.ID).Find(&oldItems)
	oldLines, errOld := saleStockToReturn(tx, companyID, sale.WarehouseID, sale.InvoiceNo, oldItems)
	if errOld != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca stok transaksi lama", errOld.Error())
		return
	}
	for _, m := range oldLines {
		if _, err := services.MutateStock(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  sale.WarehouseID,
			ProductID:    m.ProductID,
			DocType:      "SALE_VOID",
			DocNo:        sale.InvoiceNo,
			MovementType: "IN",
			Qty:          m.Qty,
			UnitCost:     m.Cost,
			BatchNumber:  m.BatchNumber,
			ExpiredDate:  m.ExpiredDate,
			Notes:        fmt.Sprintf("Koreksi Ubah Transaksi Kasir: %s (stok lama dikembalikan)", sale.InvoiceNo),
			CreatedBy:    userID,
		}); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Gagal mengembalikan stok transaksi lama: "+err.Error(), nil)
			return
		}
	}
	tx.Where("sale_id = ?", sale.ID).Delete(&models.SaleItem{})
	tx.Where("sale_id = ?", sale.ID).Delete(&models.SalePayment{})
	services.DeleteJournalByRef(tx, companyID, "SALE", sale.InvoiceNo)
	syncSaleCashTransaction(tx, sale, companyID, branchID, userID, "", 0)

	// 2) Hitung ulang nilai transaksi (sama seperti simpan baru)
	var newCustID uuid.UUID
	if req.CustomerID != nil && *req.CustomerID != uuid.Nil {
		newCustID = *req.CustomerID
	} else {
		newCustID = resolveKasirCustomer(tx, companyID)
	}
	// Promo dihitung ulang; saldo point tanpa transaksi ini sendiri
	promo, promoStatus, promoMsg := applySalePromotions(tx, companyID, &req, "POS", newCustID, sale.ID, time.Now())
	if promoStatus != 0 {
		tx.Rollback()
		utils.SendError(c, promoStatus, promoMsg, nil)
		return
	}

	var subtotal float64
	for _, it := range req.Items {
		subtotal += (it.Qty * it.UnitPrice) - it.Discount
	}
	taxAmount, taxAddOn := salesTax(subtotal-req.Discount, req.TaxPercent, req.TaxInclude)
	totalAmount := subtotal - req.Discount + taxAddOn + req.ShippingFee
	var totalPaid float64
	for _, p := range req.Payments {
		totalPaid += p.Amount
	}
	if totalPaid == 0 && req.PaidAmount > 0 {
		totalPaid = req.PaidAmount
		method := "CASH"
		if req.TenderMethod != "" {
			method = req.TenderMethod
		}
		req.Payments = append(req.Payments, CheckoutPayment{Method: method, Amount: req.PaidAmount, ReferenceNo: "TUNAI"})
	}
	if sale.Channel == "KASIR" || strings.EqualFold(strings.TrimSpace(req.Channel), "KASIR") {
		// Transaksi kasir yang sudah lunas tidak bisa dibayar ulang: hanya metode bayar yang boleh berubah
		if sale.Channel == "KASIR" && sale.PaymentStatus == "PAID" && math.Abs(totalAmount-sale.TotalAmount) > 0.5 {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, "Transaksi kasir sudah dibayar: barang & nominal tidak bisa diubah, hanya metode bayar.", nil)
			return
		}
		if msg := validateKasirPayment(req.Payments, totalPaid, totalAmount); msg != "" {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, msg, nil)
			return
		}
		totalPaid = settleKasirPayment(req.Payments, totalPaid, totalAmount)
		sale.Channel = "KASIR"
	}
	var changeAmount, remainingAmount float64
	paymentStatus := "UNPAID"
	if totalPaid >= totalAmount {
		paymentStatus = "PAID"
		changeAmount = totalPaid - totalAmount
	} else if totalPaid > 0 {
		paymentStatus = "PARTIAL"
		remainingAmount = totalAmount - totalPaid
	} else {
		remainingAmount = totalAmount
	}

	if req.WarehouseID != uuid.Nil {
		sale.WarehouseID = req.WarehouseID
	}
	sale.SalesRepID = models.SalesForDoc(tx, newCustID, req.SalesRepID, sale.CustomerID != newCustID)
	sale.CustomerID = newCustID
	if req.InvoiceDate != nil {
		sale.Date = *req.InvoiceDate
	}
	sale.Notes = req.Notes
	sale.TaxPercent = req.TaxPercent
	sale.TaxInclude = req.TaxInclude
	sale.TaxAmount = taxAmount
	sale.Discount = req.Discount
	sale.DiscountPercent = req.DiscountPercent
	sale.NotaDiscountPercent = req.NotaDiscountPercent
	sale.ShippingFee = req.ShippingFee
	sale.Subtotal = subtotal
	sale.TotalAmount = totalAmount
	sale.PaidAmount = totalPaid - changeAmount
	sale.ChangeAmount = changeAmount
	sale.RemainingAmount = remainingAmount
	sale.PaymentStatus = paymentStatus
	sale.PromoCode = promo.PromoCode
	sale.PromoPercent = promo.PromoPercent
	sale.PromoDiscount = promo.PromoDiscount
	sale.PointsRedeemed = promo.PointsRedeemed
	sale.PointDiscount = promo.PointDiscount
	pointSetting, pointEnabled := loadPointSetting(tx, companyID)
	sale.PointsEarned = pointsEarnedFor(tx, companyID, sale.CustomerID, pointSetting, pointEnabled, totalAmount-req.ShippingFee, sale.Date)
	sale.UpdatedBy = &userID
	sale.ComputerName = getComputerName(c, req.ComputerName)
	if err := tx.Omit(clause.Associations).Save(sale).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui transaksi kasir", err.Error())
		return
	}

	// 3) Posting ulang: potong stok, item, pembayaran, jurnal & kas
	if status, msg := postSaleLinesTx(tx, sale, req, "POS", totalPaid, changeAmount, remainingAmount, taxAmount, companyID, branchID, userID); status != 0 {
		tx.Rollback()
		utils.SendError(c, status, msg, nil)
		return
	}

	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan perubahan transaksi kasir", err.Error())
		return
	}
	utils.SendSuccess(c, "Transaksi kasir berhasil diperbarui", sale)
}

// resolveKasirCustomer mengembalikan pelanggan default transaksi kasir bernama "KASIR" (dibuat bila belum ada).
func resolveKasirCustomer(tx *gorm.DB, companyID uuid.UUID) uuid.UUID {
	var cust models.Customer
	if err := tx.Where("company_id = ? AND (UPPER(code) = 'KASIR' OR UPPER(name) = 'KASIR')", companyID).First(&cust).Error; err == nil && cust.ID != uuid.Nil {
		return cust.ID
	}
	cust = models.Customer{
		CompanyID:    companyID,
		Code:         "KASIR",
		Name:         "KASIR",
		PharmacyType: "UMUM",
	}
	tx.Create(&cust)
	return cust.ID
}

// GetKasirCustomer: pelanggan default menu kasir ("KASIR"), dibuat otomatis bila belum ada.
func (h *SalesHandler) GetKasirCustomer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id := resolveKasirCustomer(database.DB, companyID)
	var cust models.Customer
	if err := database.DB.First(&cust, id).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyiapkan pelanggan KASIR", err.Error())
		return
	}
	utils.SendSuccess(c, "Pelanggan default kasir", cust)
}

// postSaleLinesTx memposting isi transaksi penjualan: potong stok per batch, simpan item & pembayaran,
// jurnal penjualan + HPP, dan kas masuk. Dipakai saat simpan baru maupun saat ubah transaksi kasir.
// Mengembalikan (status HTTP, pesan) bila gagal; (0, "") bila berhasil.
func postSaleLinesTx(tx *gorm.DB, sale *models.Sale, req CheckoutRequest, saleType string, totalPaid, changeAmount, remainingAmount, taxAmount float64, companyID, branchID, userID uuid.UUID) (int, string) {
	// Process Items, stock deduction, and calculate total COGS
	var totalCOGS float64
	for _, it := range req.Items {
		var balance models.StockBalance
		err := tx.Where("warehouse_id = ? AND product_id = ?", req.WarehouseID, it.ProductID).
			First(&balance).Error

		costPrice := 0.0
		if err == nil {
			costPrice = balance.AvgCost
		} else {
			var prod models.Product
			if errProd := tx.First(&prod, it.ProductID).Error; errProd == nil {
				costPrice = prod.PurchasePrice
			}
		}

		costPrice *= services.UnitMultiplier(tx, it.ProductID, it.UnitID) // stok & HPP rata-rata per satuan dasar
		totalCOGS += costPrice * it.Qty

		// Deduct stock using chosen Batch/ED (if specified) or FEFO (First Expired, First Out)
		mutBal, deductedBatches, err := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     branchID,
			WarehouseID:  req.WarehouseID,
			ProductID:    it.ProductID,
			DocType:      "SALE_INVOICE",
			UnitID:       &it.UnitID,
			DocNo:        sale.InvoiceNo,
			MovementType: "OUT",
			Qty:          it.Qty,
			UnitCost:     costPrice,
			BatchNumber:  it.BatchNumber,
			ExpiredDate:  it.ExpiredDate,
			Notes:        fmt.Sprintf("Penjualan Faktur: %s", sale.InvoiceNo),
			CreatedBy:    userID,
			RespectHold:  true,
		})
		if err != nil {
			return http.StatusBadRequest, err.Error()
		}

		if len(deductedBatches) > 0 {
			for _, db := range deductedBatches {
				proportion := 1.0
				if it.Qty > 0 {
					proportion = db.Qty / it.Qty
				}
				itemDisc := it.Discount * proportion
				itemTotal := (db.Qty * it.UnitPrice) - itemDisc
				itemCost := costPrice
				if db.CostPrice > 0 {
					itemCost = db.CostPrice
				}
				saleItem := models.SaleItem{
					SaleID:       sale.ID,
					ProductID:    it.ProductID,
					UnitID:       it.UnitID,
					Qty:          db.Qty,
					UnitPrice:    it.UnitPrice,
					CostPrice:    itemCost,
					Discount:     itemDisc,
					TotalAmount:  itemTotal,
					BatchNumber:  db.BatchNumber,
					ExpiredDate:  db.ExpiredDate,
					TebusMurahID: it.TebusMurahID,
				}
				if err := tx.Create(&saleItem).Error; err != nil {
					return http.StatusInternalServerError, "Gagal menyimpan item penjualan"
				}
			}
		} else {
			batchNo := ""
			var expDate *time.Time
			if mutBal != nil {
				batchNo = mutBal.BatchNumber
				expDate = mutBal.ExpiredDate
			}

			saleItem := models.SaleItem{
				SaleID:       sale.ID,
				ProductID:    it.ProductID,
				UnitID:       it.UnitID,
				Qty:          it.Qty,
				UnitPrice:    it.UnitPrice,
				CostPrice:    costPrice,
				Discount:     it.Discount,
				TotalAmount:  (it.Qty * it.UnitPrice) - it.Discount,
				BatchNumber:  batchNo,
				ExpiredDate:  expDate,
				TebusMurahID: it.TebusMurahID,
			}
			if err := tx.Create(&saleItem).Error; err != nil {
				return http.StatusInternalServerError, "Gagal menyimpan item penjualan"
			}
		}
	}

	// Pembayaran bisa beberapa metode; tiap metode punya akun kas/bank sendiri
	effectivePaid := math.Round(math.Max(0, totalPaid-changeAmount)*100) / 100
	cashLines, errPay := resolveSalePaymentAccounts(tx, companyID, &req, saleType, effectivePaid)
	if errPay != nil {
		return http.StatusBadRequest, errPay.Error()
	}
	for _, pay := range req.Payments {
		sp := models.SalePayment{
			SaleID:      sale.ID,
			Method:      pay.Method,
			BankID:      pay.BankID,
			EMoneyID:    pay.EMoneyID,
			AccountID:   pay.AccountID,
			Amount:      pay.Amount,
			ReferenceNo: pay.ReferenceNo,
		}
		if err := tx.Create(&sp).Error; err != nil {
			return http.StatusInternalServerError, "Gagal menyimpan pembayaran"
		}
	}

	// Resolve accounts from setting
	salesDiscAcc := services.ResolveSettingAccountCodeWithFallback(tx, companyID, "sales_price_discount", "sales_discount", "4-1200", "POTONGAN PENJUALAN", "REVENUE", "SALES", "DEBIT")
	salesIncomeAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_income", "4-1000", "Pendapatan Penjualan Obat", "REVENUE", "SALES", "CREDIT")
	receivableAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_credit_receivable", "1-1201", "Piutang Usaha Pelanggan", "ASSET", "RECEIVABLE", "DEBIT")
	taxAcc := services.ResolveSettingAccountCode(tx, companyID, "sales_tax", "2-4110", "Utang PPN Keluaran", "LIABILITY", "TAX_PAYABLE", "CREDIT")
	hppAcc := services.ResolveSettingAccountCode(tx, companyID, "cogs", "5-1000", "HPP Penjualan", "EXPENSE", "COGS", "DEBIT")
	inventoryAcc := services.ResolveSettingAccountCode(tx, companyID, "inventory", "1-1300", "Persediaan Barang", "ASSET", "INVENTORY", "DEBIT")

	var itemDiscounts float64
	for _, it := range req.Items {
		itemDiscounts += it.Discount
	}
	totalDiscount := math.Round(math.Max(0, itemDiscounts+req.Discount)*100) / 100

	// Double-entry journal entries (rounded consistently so Debit == Credit to 0.00)
	var journalEntries []services.JournalEntryParam
	remainingRounded := math.Round(math.Max(0, remainingAmount)*100) / 100
	taxCredit := math.Round(math.Max(0, taxAmount)*100) / 100
	if taxCredit > effectivePaid+remainingRounded+totalDiscount {
		taxCredit = math.Round((effectivePaid+remainingRounded+totalDiscount)*100) / 100
	}
	for _, l := range cashLines {
		desc := fmt.Sprintf("Penerimaan Kas/Bank Faktur %s", sale.InvoiceNo)
		if len(cashLines) > 1 {
			desc += " - " + l.Label
		}
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: l.Account.Code,
			Debit:       l.Amount,
			Credit:      0,
			Description: desc,
		})
	}

	if remainingRounded > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: receivableAcc, // Piutang Usaha
			Debit:       remainingRounded,
			Credit:      0,
			Description: fmt.Sprintf("Piutang Penjualan Faktur %s", sale.InvoiceNo),
		})
	}

	// Akun Penampung Potongan Penjualan (POTONGAN PENJUALAN) di DEBIT
	if totalDiscount > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: salesDiscAcc,
			Debit:       totalDiscount,
			Credit:      0,
			Description: fmt.Sprintf("Potongan Penjualan Faktur %s", sale.InvoiceNo),
		})
	}

	// Gross Sales di KREDIT (sebelum potongan)
	grossSalesAmount := math.Round(math.Max(0, effectivePaid+remainingRounded+totalDiscount-taxCredit)*100) / 100
	journalEntries = append(journalEntries, services.JournalEntryParam{
		AccountCode: salesIncomeAcc, // Pendapatan Penjualan
		Debit:       0,
		Credit:      grossSalesAmount,
		Description: fmt.Sprintf("Pendapatan Penjualan Faktur %s", sale.InvoiceNo),
	})

	if taxCredit > 0 {
		journalEntries = append(journalEntries, services.JournalEntryParam{
			AccountCode: taxAcc, // Utang PPN Keluaran
			Debit:       0,
			Credit:      taxCredit,
			Description: fmt.Sprintf("PPN Keluaran Faktur %s", sale.InvoiceNo),
		})
	}

	if totalCOGS > 0 {
		journalEntries = append(journalEntries,
			services.JournalEntryParam{AccountCode: hppAcc, Debit: totalCOGS, Credit: 0, Description: fmt.Sprintf("HPP Faktur %s", sale.InvoiceNo)},
			services.JournalEntryParam{AccountCode: inventoryAcc, Debit: 0, Credit: totalCOGS, Description: fmt.Sprintf("Pengurangan Persediaan Faktur %s", sale.InvoiceNo)},
		)
	}

	_, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
		CompanyID:   companyID,
		BranchID:    branchID,
		Date:        time.Now(),
		RefType:     "SALE",
		RefNo:       sale.InvoiceNo,
		Description: fmt.Sprintf("Jurnal Penjualan Faktur %s", sale.InvoiceNo),
		CreatedBy:   userID,
		Entries:     journalEntries,
	})
	if err != nil {
		return http.StatusInternalServerError, "Gagal membuat jurnal transaksi penjualan: " + err.Error()
	}

	if len(cashLines) == 1 {
		syncSaleCashTransaction(tx, sale, companyID, branchID, userID, cashLines[0].Account.Code, effectivePaid)
	} else if len(cashLines) > 1 {
		if err := createSplitSaleCashTransactions(tx, sale, companyID, branchID, userID, cashLines); err != nil {
			return http.StatusInternalServerError, "Gagal mencatat kas masuk: " + err.Error()
		}
	}
	return 0, ""
}

// UpdateSaleTaxInvoice mengisi / mengubah No. Faktur Pajak Keluaran sebuah penjualan
// (hanya kolom tax_invoice_no; stok, jurnal & pembayaran tidak disentuh).
func (h *SalesHandler) UpdateSaleTaxInvoice(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID penjualan tidak valid", nil)
		return
	}
	var req struct {
		TaxInvoiceNo string `json:"tax_invoice_no"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	no := strings.TrimSpace(req.TaxInvoiceNo)

	var sale models.Sale
	if err := database.DB.Select("id, invoice_no, status").Where("company_id = ? AND id = ?", companyID, id).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Penjualan tidak ditemukan", nil)
		return
	}
	if sale.Status == "CANCELLED" {
		utils.SendError(c, http.StatusBadRequest, "Penjualan sudah dibatalkan, No. Faktur Pajak tidak dapat diubah", nil)
		return
	}
	if no != "" {
		var dup models.Sale
		if err := database.DB.Select("id, invoice_no").
			Where("company_id = ? AND id <> ? AND LOWER(TRIM(tax_invoice_no)) = LOWER(?)", companyID, id, no).
			First(&dup).Error; err == nil {
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("No. Faktur Pajak %s sudah dipakai pada penjualan %s", no, dup.InvoiceNo), nil)
			return
		}
	}
	if err := database.DB.Model(&models.Sale{}).Where("id = ?", id).Update("tax_invoice_no", no).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan No. Faktur Pajak", err.Error())
		return
	}
	utils.SendSuccess(c, "No. Faktur Pajak berhasil disimpan", gin.H{"id": id, "invoice_no": sale.InvoiceNo, "tax_invoice_no": no})
}

func kasirChannel(isKasir bool) string {
	if isKasir {
		return "KASIR"
	}
	return ""
}

// validateKasirPayment: pembayaran kasir wajib ada dan nominalnya pas dengan total (tidak kurang, tidak lebih).
func validateKasirPayment(payments []CheckoutPayment, totalPaid, totalAmount float64) string {
	if len(payments) == 0 || totalPaid <= 0 {
		return "Transaksi kasir wajib dibayar."
	}
	for _, p := range payments {
		if p.Amount <= 0 {
			return "Nominal setiap metode bayar harus lebih dari 0."
		}
		if strings.EqualFold(p.Method, "EMONEY") && p.EMoneyID == nil {
			return "Pilih jenis E-Money / QRIS untuk pembayaran."
		}
	}
	diff := totalPaid - totalAmount
	if diff < -0.5 {
		return fmt.Sprintf("Pembayaran kurang Rp %s. Nominal bayar kasir harus sama dengan total.", formatRupiahPlain(-diff))
	}
	if diff > 0.5 {
		return fmt.Sprintf("Pembayaran lebih Rp %s. Nominal bayar kasir harus sama dengan total.", formatRupiahPlain(diff))
	}
	return ""
}

func formatRupiahPlain(v float64) string {
	n := int64(math.Round(v))
	str := fmt.Sprintf("%d", n)
	var out []byte
	for i := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, str[i])
	}
	return string(out)
}

// salesReturnUnitCost: HPP per satuan barang retur = HPP saat barang keluar pada faktur asalnya (kartu stok),
// bukan harga beli master / harga jual. Cadangan: rata-rata biaya stok gudang, lalu harga beli master.
func salesReturnUnitCost(tx *gorm.DB, companyID uuid.UUID, ret *models.SalesReturn, it *models.SalesReturnItem) float64 {
	var cost float64 // per satuan dasar
	q := "SELECT COALESCE(SUM(m.total_cost) / NULLIF(SUM(m.qty), 0), 0) FROM stock_movements m JOIN sales s ON s.company_id = m.company_id " +
		"AND m.doc_no IN (s.invoice_no, NULLIF(s.delivery_order_no, '')) WHERE s.company_id = ? AND m.product_id = ? AND m.movement_type = 'OUT' " +
		"AND m.total_cost > 0 AND m.deleted_at IS NULL AND s.deleted_at IS NULL"
	if inv := strings.TrimSpace(it.OriginalInvoiceNo); inv != "" {
		tx.Raw(q+" AND s.invoice_no = ?", companyID, it.ProductID, inv).Row().Scan(&cost)
	}
	if cost <= 0 && ret.SaleID != nil {
		tx.Raw(q+" AND s.id = ?", companyID, it.ProductID, *ret.SaleID).Row().Scan(&cost)
	}
	if cost <= 0 {
		var bal models.StockBalance
		if tx.Where("warehouse_id = ? AND product_id = ?", ret.WarehouseID, it.ProductID).First(&bal).Error == nil && bal.AvgCost > 0 {
			cost = bal.AvgCost
		}
	}
	if cost <= 0 {
		var prod models.Product
		if tx.Select("id, purchase_price").First(&prod, it.ProductID).Error == nil {
			cost = prod.PurchasePrice
		}
	}
	return cost * services.UnitMultiplier(tx, it.ProductID, it.UnitID)
}

// saleStockToReturn: stok yang harus kembali saat faktur dibatalkan / diubah. Diambil dari kartu stok;
// bila faktur tidak punya catatan sama sekali (data pindahan), dari isi faktur dalam satuan dasar.
func saleStockToReturn(tx *gorm.DB, companyID, warehouseID uuid.UUID, invoiceNo string, items []models.SaleItem) ([]services.MovedLine, error) {
	var n int64
	if err := tx.Model(&models.StockMovement{}).Where("company_id = ? AND warehouse_id = ? AND doc_no = ?", companyID, warehouseID, invoiceNo).Count(&n).Error; err != nil {
		return nil, err
	}
	if n > 0 {
		return services.MovedByDoc(tx, companyID, warehouseID, invoiceNo, "OUT")
	}
	out := make([]services.MovedLine, len(items))
	for i, it := range items {
		m := services.UnitMultiplier(tx, it.ProductID, it.UnitID)
		out[i] = services.MovedLine{ProductID: it.ProductID, BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, Qty: it.Qty * m, Cost: it.CostPrice / m}
	}
	return out, nil
}
