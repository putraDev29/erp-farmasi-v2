package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type InventoryHandler struct{}

func NewInventoryHandler() *InventoryHandler {
	return &InventoryHandler{}
}

// ==========================================
// 1. SALDO STOK & KARTU STOK
// ==========================================

func (h *InventoryHandler) GetStockBalances(c *gin.Context) {
	warehouseID := c.Query("warehouse_id")
	search := c.Query("search")
	lowStockOnly := c.Query("low_stock") == "true"

	query := database.DB.Model(&models.StockBalance{}).
		Scopes(warehouseScope(c, "stock_balances.warehouse_id")).
		Preload("Product.Category").Preload("Product.BaseUnit").Preload("Warehouse")

	if warehouseID != "" && warehouseID != "all" {
		query = query.Where("stock_balances.warehouse_id = ?", warehouseID)
	}

	if search != "" {
		query = query.Joins("JOIN products ON products.id = stock_balances.product_id").
			Where("products.name ILIKE ? OR products.sku ILIKE ? OR products.barcode ILIKE ?",
				"%"+search+"%", "%"+search+"%", "%"+search+"%")
	}

	var balances []models.StockBalance
	query.Find(&balances)

	// Tampilkan stok yang ditahan nota di Picker/Checker (hanya untuk tampilan, tidak disimpan)
	ids := make([]uuid.UUID, 0, len(balances))
	for _, b := range balances {
		ids = append(ids, b.ProductID)
	}
	heldRows, err := services.HeldByWarehouse(database.DB, ids)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok yang ditahan", err.Error())
		return
	}
	held := map[[2]uuid.UUID]float64{}
	for _, r := range heldRows {
		held[[2]uuid.UUID{r.WarehouseID, r.ProductID}] = r.Qty
	}
	for i := range balances {
		b := &balances[i]
		b.ReservedQty += held[[2]uuid.UUID{b.WarehouseID, b.ProductID}]
		b.AvailableQty = b.Qty - b.ReservedQty
	}

	var filtered []models.StockBalance
	if lowStockOnly {
		for _, b := range balances {
			if b.Product != nil && b.AvailableQty <= b.Product.MinStock {
				filtered = append(filtered, b)
			}
		}
		balances = filtered
	}

	utils.SendSuccess(c, "Daftar saldo stok gudang", balances)
}

func (h *InventoryHandler) GetStockCard(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	productID := c.Query("product_id")
	warehouseID := c.Query("warehouse_id")

	if productID == "" {
		utils.SendError(c, http.StatusBadRequest, "Parameter product_id wajib diisi", nil)
		return
	}

	query := database.DB.Model(&models.StockMovement{}).
		Where("company_id = ? AND product_id = ?", companyID, productID).
		Scopes(warehouseScope(c, "warehouse_id")).
		Preload("Product.BaseUnit").Preload("Warehouse").Preload("User")

	if warehouseID != "" && warehouseID != "all" {
		query = query.Where("warehouse_id = ?", warehouseID)
	}

	var movements []models.StockMovement
	query.Order("created_at ASC").Find(&movements)

	var purchaseDocNos []string
	var saleDocNos []string
	var soDocNos []string

	for _, m := range movements {
		if m.DocNo == "" {
			continue
		}
		if m.DocType == "PURCHASE" || strings.HasPrefix(m.DocNo, "PI/") {
			purchaseDocNos = append(purchaseDocNos, m.DocNo)
		} else if m.DocType == "SALE" || m.DocType == "SALE_INVOICE" || m.DocType == "SALE_VOID" || strings.HasPrefix(m.DocNo, "INV/") {
			saleDocNos = append(saleDocNos, m.DocNo)
		} else if m.DocType == "SALES_ORDER" || strings.HasPrefix(m.DocNo, "SO/") {
			soDocNos = append(soDocNos, m.DocNo)
		}
	}

	type docInfo struct {
		ID        uuid.UUID
		PartyName string
	}
	type purchRow struct {
		ID           uuid.UUID `gorm:"column:id"`
		InvoiceNo    string    `gorm:"column:invoice_no"`
		SupplierName string    `gorm:"column:supplier_name"`
	}
	type saleRow struct {
		ID           uuid.UUID `gorm:"column:id"`
		InvoiceNo    string    `gorm:"column:invoice_no"`
		CustomerName string    `gorm:"column:customer_name"`
	}
	type soRow struct {
		ID           uuid.UUID `gorm:"column:id"`
		OrderNo      string    `gorm:"column:order_no"`
		CustomerName string    `gorm:"column:customer_name"`
	}
	type returnPartyRow struct {
		ID        uuid.UUID `gorm:"column:id"`
		ReturnNo  string    `gorm:"column:return_no"`
		PartyName string    `gorm:"column:party_name"`
	}

	invoiceMap := make(map[string]docInfo)
	if len(purchaseDocNos) > 0 {
		var rows []purchRow
		database.DB.Table("purchases").
			Select("purchases.id, purchases.invoice_no, suppliers.name as supplier_name").
			Joins("LEFT JOIN suppliers ON suppliers.id = purchases.supplier_id").
			Where("purchases.company_id = ? AND purchases.invoice_no IN ?", companyID, purchaseDocNos).
			Find(&rows)
		for _, r := range rows {
			invoiceMap[r.InvoiceNo] = docInfo{ID: r.ID, PartyName: r.SupplierName}
		}
	}

	saleMap := make(map[string]docInfo)
	if len(saleDocNos) > 0 {
		var rows []saleRow
		database.DB.Table("sales").
			Select("sales.id, sales.invoice_no, customers.name as customer_name").
			Joins("LEFT JOIN customers ON customers.id = sales.customer_id").
			Where("sales.company_id = ? AND sales.invoice_no IN ?", companyID, saleDocNos).
			Find(&rows)
		for _, r := range rows {
			saleMap[r.InvoiceNo] = docInfo{ID: r.ID, PartyName: r.CustomerName}
		}
	}

	soMap := make(map[string]docInfo)
	if len(soDocNos) > 0 {
		var rows []soRow
		database.DB.Table("sales_orders").
			Select("sales_orders.id, sales_orders.order_no, customers.name as customer_name").
			Joins("LEFT JOIN customers ON customers.id = sales_orders.customer_id").
			Where("sales_orders.company_id = ? AND sales_orders.order_no IN ?", companyID, soDocNos).
			Find(&rows)
		for _, r := range rows {
			soMap[r.OrderNo] = docInfo{ID: r.ID, PartyName: r.CustomerName}
		}
	}

	// build return doc → party name maps
	var purchReturnDocNos, saleReturnDocNos []string
	for _, m := range movements {
		if m.DocNo == "" {
			continue
		}
		if strings.Contains(m.DocType, "PURCHASE_RETURN") || strings.HasPrefix(m.DocNo, "RB/") {
			purchReturnDocNos = append(purchReturnDocNos, m.DocNo)
		} else if (strings.Contains(m.DocType, "SALE_RETURN") || strings.Contains(m.DocType, "SALES_RETURN")) || strings.HasPrefix(m.DocNo, "RS/") || strings.HasPrefix(m.DocNo, "RJ/") {
			saleReturnDocNos = append(saleReturnDocNos, m.DocNo)
		}
	}

	purchReturnMap := make(map[string]docInfo)
	if len(purchReturnDocNos) > 0 {
		var rows []returnPartyRow
		database.DB.Table("purchase_returns").
			Select("purchase_returns.id, purchase_returns.return_no, suppliers.name as party_name").
			Joins("LEFT JOIN suppliers ON suppliers.id = purchase_returns.supplier_id").
			Where("purchase_returns.company_id = ? AND purchase_returns.return_no IN ?", companyID, purchReturnDocNos).
			Find(&rows)
		for _, r := range rows {
			purchReturnMap[r.ReturnNo] = docInfo{ID: r.ID, PartyName: r.PartyName}
		}
	}

	saleReturnMap := make(map[string]docInfo)
	if len(saleReturnDocNos) > 0 {
		var rows []returnPartyRow
		database.DB.Table("sales_returns").
			Select("sales_returns.id, sales_returns.return_no, customers.name as party_name").
			Joins("LEFT JOIN customers ON customers.id = sales_returns.customer_id").
			Where("sales_returns.company_id = ? AND sales_returns.return_no IN ?", companyID, saleReturnDocNos).
			Find(&rows)
		for _, r := range rows {
			saleReturnMap[r.ReturnNo] = docInfo{ID: r.ID, PartyName: r.PartyName}
		}
	}

	// Item Masuk → halaman detail item masuk
	itemInMap := make(map[string]docInfo)
	{
		var inNos []string
		for _, m := range movements {
			if m.DocType == "ITEM_IN" && m.DocNo != "" {
				inNos = append(inNos, m.DocNo)
			}
		}
		if len(inNos) > 0 {
			var rows []models.ItemEntry
			database.DB.Select("id", "doc_no").Where("company_id = ? AND doc_no IN ?", companyID, inNos).Find(&rows)
			for _, r := range rows {
				itemInMap[r.DocNo] = docInfo{ID: r.ID}
			}
		}
	}

	type StockMovementDetail struct {
		models.StockMovement
		PurchaseID    *uuid.UUID `json:"purchase_id,omitempty"`
		SaleID        *uuid.UUID `json:"sale_id,omitempty"`
		SalesOrderID  *uuid.UUID `json:"sales_order_id,omitempty"`
		TargetURL     string     `json:"target_url,omitempty"`
		PartyName     string     `json:"party_name,omitempty"`
		ExpiryBarcode string     `json:"expiry_barcode,omitempty"`
	}

	// Barcode expired per batch (dibuat saat verifikasi Admin faktur pembelian)
	type batchBarcodeRow struct {
		WarehouseID uuid.UUID
		BatchNumber string
		ExpiredDate time.Time
	}
	var bbRows []batchBarcodeRow
	database.DB.Model(&models.ProductBatch{}).
		Select("warehouse_id, batch_number, expired_date").
		Where("company_id = ? AND product_id = ? AND COALESCE(expiry_barcode, '') <> ''", companyID, productID).
		Scan(&bbRows)
	barcodeByWhBatch := make(map[string]string)
	barcodeByBatch := make(map[string]string)
	for _, r := range bbRows {
		code := services.BuildExpiryBarcode(r.BatchNumber, r.ExpiredDate)
		barcodeByWhBatch[r.WarehouseID.String()+"|"+r.BatchNumber] = code
		barcodeByBatch[r.BatchNumber] = code
	}

	result := make([]StockMovementDetail, len(movements))
	for i, m := range movements {
		result[i].StockMovement = m
		if bc, ok := barcodeByWhBatch[m.WarehouseID.String()+"|"+m.BatchNumber]; ok {
			result[i].ExpiryBarcode = bc
		} else if bc, ok := barcodeByBatch[m.BatchNumber]; ok && m.BatchNumber != "" {
			result[i].ExpiryBarcode = bc
		}
		var targetURL, partyName string

		isPurchReturn := strings.Contains(m.DocType, "PURCHASE_RETURN") || strings.HasPrefix(m.DocNo, "RB/")
		isSaleReturn := strings.Contains(m.DocType, "SALE_RETURN") || strings.Contains(m.DocType, "SALES_RETURN") || strings.HasPrefix(m.DocNo, "RS/") || strings.HasPrefix(m.DocNo, "RJ/")

		// Tujuan link mengikuti tipe dokumen: retur → detail retur, dst.
		if isPurchReturn {
			if info, ok := purchReturnMap[m.DocNo]; ok {
				partyName = info.PartyName
				targetURL = fmt.Sprintf("/purchasing/returns/%s", info.ID.String())
			} else {
				targetURL = fmt.Sprintf("/purchasing/returns?keyword=%s", m.DocNo)
			}
		} else if isSaleReturn {
			if info, ok := saleReturnMap[m.DocNo]; ok {
				partyName = info.PartyName
				targetURL = fmt.Sprintf("/sales/returns/%s", info.ID.String())
			} else {
				targetURL = fmt.Sprintf("/sales/returns?keyword=%s", m.DocNo)
			}
		} else if info, ok := itemInMap[m.DocNo]; ok && m.DocType == "ITEM_IN" {
			targetURL = fmt.Sprintf("/inventory/in/%s/edit", info.ID.String())
		} else if info, ok := invoiceMap[m.DocNo]; ok {
			id := info.ID
			result[i].PurchaseID = &id
			partyName = info.PartyName
			targetURL = fmt.Sprintf("/purchasing/invoices/%s/edit", info.ID.String())
		} else if m.DocType == "PURCHASE" || strings.HasPrefix(m.DocNo, "PI/") {
			targetURL = fmt.Sprintf("/purchasing/invoices?search=%s", m.DocNo)
		} else if info, ok := saleMap[m.DocNo]; ok {
			id := info.ID
			result[i].SaleID = &id
			partyName = info.PartyName
			targetURL = fmt.Sprintf("/sales/invoices/%s/edit", info.ID.String())
		} else if m.DocType == "SALE" || m.DocType == "SALE_INVOICE" || m.DocType == "SALE_VOID" || strings.HasPrefix(m.DocNo, "INV/") {
			targetURL = fmt.Sprintf("/sales/invoices?search=%s", m.DocNo)
		} else if info, ok := soMap[m.DocNo]; ok {
			id := info.ID
			result[i].SalesOrderID = &id
			partyName = info.PartyName
			targetURL = fmt.Sprintf("/sales/orders/%s/edit", info.ID.String())
		} else if m.DocType == "SALES_ORDER" || strings.HasPrefix(m.DocNo, "SO/") {
			targetURL = fmt.Sprintf("/sales/orders?search=%s", m.DocNo)
		} else if m.DocType == "SALES_DELIVERY" || strings.HasPrefix(m.DocNo, "SJ/") {
			targetURL = fmt.Sprintf("/sales/deliveries?search=%s", m.DocNo)
		} else if m.DocType == "OPENING" || strings.HasPrefix(m.DocNo, "OP-STK") {
			targetURL = "/inventory/initial-stock"
		} else if m.DocType == "TRANSFER_IN" || m.DocType == "TRANSFER_OUT" || strings.HasPrefix(m.DocNo, "TF/") {
			targetURL = fmt.Sprintf("/inventory/transfers?search=%s", m.DocNo)
		} else if m.DocType == "ITEM_IN" || strings.HasPrefix(m.DocNo, "IN/") {
			targetURL = fmt.Sprintf("/inventory/in?search=%s", m.DocNo)
		} else if m.DocType == "ITEM_OUT" || m.DocType == "ITEM_OUT_VOID" || strings.HasPrefix(m.DocNo, "OUT/") {
			targetURL = fmt.Sprintf("/inventory/out?search=%s", m.DocNo)
		} else if m.DocType == "OPNAME" || strings.HasPrefix(m.DocNo, "OPN") || strings.HasPrefix(m.DocNo, "SO-STK") {
			targetURL = fmt.Sprintf("/inventory/opname?search=%s", m.DocNo)
		}

		result[i].TargetURL = targetURL
		result[i].PartyName = partyName
	}

	utils.SendSuccess(c, "Kartu stok produk", result)
}

// ==========================================
// 2. ITEM MASUK (INBOUND ITEM ENTRY)
// ==========================================

func (h *InventoryHandler) GetItemEntries(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)

	if search := c.Query("search"); search != "" {
		like := "%" + search + "%"
		query = query.Where("doc_no ILIKE ? OR notes ILIKE ?", like, like)
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		if wid, err := uuid.Parse(warehouseID); err == nil {
			query = query.Where("warehouse_id = ?", wid)
		}
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("date >= ?", startDate+" 00:00:00")
	}

	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	orderClause := "date DESC"
	if sortBy == "No Transaksi" || sortBy == "doc_no" {
		orderClause = "doc_no " + sortDir
	} else if sortBy == "Tanggal" || sortBy == "date" {
		orderClause = "date " + sortDir
	}

	var entries []models.ItemEntry
	query.Preload("Warehouse").Preload("Items.Product").Order(orderClause).Find(&entries)

	utils.SendSuccess(c, "Daftar item masuk", entries)
}

func (h *InventoryHandler) GetItemEntryByID(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var entry models.ItemEntry
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Warehouse").Preload("Items.Product").First(&entry).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item masuk tidak ditemukan", nil)
		return
	}

	utils.SendSuccess(c, "Detail item masuk", entry)
}

func (h *InventoryHandler) CreateItemEntry(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id" binding:"required"`
		AccountCode string    `json:"account_code"`
		Date        *string   `json:"date"`
		Notes       string    `json:"notes"`
		Items       []struct {
			ProductID   uuid.UUID  `json:"product_id" binding:"required"`
			ProductCode string     `json:"product_code"`
			ProductName string     `json:"product_name"`
			Brand       string     `json:"brand"`
			Qty         float64    `json:"qty" binding:"required"`
			UnitID      *uuid.UUID `json:"unit_id"`
			UnitName    string     `json:"unit_name"`
			UnitPrice   float64    `json:"unit_price"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *string    `json:"expired_date"`
		} `json:"items" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data item masuk tidak valid", err.Error())
		return
	}

	if len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Item barang masuk harus ada minimal 1", nil)
		return
	}

	tx := database.DB.Begin()

	docNo, err := services.GenerateDocNumber(tx, companyID, "IM")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor transaksi item masuk", err.Error())
		return
	}

	txnDate := time.Now()
	if req.Date != nil && *req.Date != "" {
		if parsed, err := time.Parse("2006-01-02", *req.Date); err == nil {
			txnDate = parsed
		} else if parsed, err := time.Parse(time.RFC3339, *req.Date); err == nil {
			txnDate = parsed
		}
	}

	accCode := req.AccountCode
	if accCode == "" {
		accCode = "5-2201 - ITEM MASUK"
	}

	var totalItems float64
	var subTotal float64

	var entryItems []models.ItemEntryItem
	for _, it := range req.Items {
		itemTotal := it.Qty * it.UnitPrice
		totalItems += it.Qty
		subTotal += itemTotal

		entryItems = append(entryItems, models.ItemEntryItem{
			ProductID:   it.ProductID,
			ProductCode: it.ProductCode,
			ProductName: it.ProductName,
			Brand:       it.Brand,
			Qty:         it.Qty,
			UnitID:      it.UnitID,
			UnitName:    it.UnitName,
			UnitPrice:   it.UnitPrice,
			TotalPrice:  itemTotal,
			BatchNumber: strings.TrimSpace(it.BatchNumber),
			ExpiredDate: parseDateStrPtr(it.ExpiredDate),
		})
	}

	entry := models.ItemEntry{
		Status:        "MENUNGGU_VERIFIKASI",
		CompanyID:     companyID,
		BranchID:      branchID,
		WarehouseID:   req.WarehouseID,
		DocNo:         docNo,
		Date:          txnDate,
		AccountCode:   accCode,
		TotalItems:    totalItems,
		SubTotal:      subTotal,
		Notes:         req.Notes,
		ComputerName:  utils.GetComputerName(c),
		CreatedBy:     userID,
		CreatedByName: userName,
	}

	if err := tx.Create(&entry).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan transaksi item masuk", err.Error())
		return
	}

	for i := range entryItems {
		entryItems[i].ItemEntryID = entry.ID
		if err := tx.Create(&entryItems[i]).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan rincian item masuk", err.Error())
			return
		}

	}

	// Stok & jurnal BELUM dibukukan: menunggu verifikasi Admin (isi No. Batch & ED).
	tx.Commit()
	utils.SendCreated(c, "Barang masuk "+entry.DocNo+" disimpan dan menunggu verifikasi Admin (isi No. Batch & ED). Stok bertambah setelah diverifikasi.", entry)
}

// VerifyItemEntry — Admin memverifikasi barang masuk: mengisi No. Batch & ED per item, lalu stok
// masuk per batch (ikut FEFO & penelusuran batch) dan jurnal Persediaan vs Pendapatan Lain-lain dibukukan.
func (h *InventoryHandler) VerifyItemEntry(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: verifikasi barang masuk hanya dapat dilakukan oleh Admin, bukan Petugas Gudang.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Items []struct {
			ID          uuid.UUID `json:"id" binding:"required"`
			BatchNumber string    `json:"batch_number"`
			ExpiredDate *string   `json:"expired_date"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data verifikasi tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()
	var entry models.ItemEntry
	if err := tx.Raw("SELECT * FROM item_entries WHERE id = ? AND company_id = ? AND deleted_at IS NULL FOR UPDATE", id, companyID).Scan(&entry).Error; err != nil || entry.ID == uuid.Nil {
		tx.Rollback()
		utils.SendError(c, http.StatusNotFound, "Barang masuk tidak ditemukan", nil)
		return
	}
	if entry.Status != "MENUNGGU_VERIFIKASI" {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Barang masuk ini sudah diverifikasi sebelumnya", nil)
		return
	}
	var items []models.ItemEntryItem
	tx.Preload("Product").Where("item_entry_id = ?", entry.ID).Find(&items)
	for i := range items {
		if items[i].ProductName == "" && items[i].Product != nil {
			items[i].ProductName = items[i].Product.Name
		}
	}

	input := map[uuid.UUID]struct {
		Batch string
		Exp   *time.Time
	}{}
	for _, it := range req.Items {
		input[it.ID] = struct {
			Batch string
			Exp   *time.Time
		}{strings.TrimSpace(it.BatchNumber), parseDateStrPtr(it.ExpiredDate)}
	}

	var subTotal float64
	for i := range items {
		it := &items[i]
		if in, ok := input[it.ID]; ok {
			if in.Batch != "" {
				it.BatchNumber = in.Batch
			}
			if in.Exp != nil {
				it.ExpiredDate = in.Exp
			}
		}
		if it.BatchNumber == "" || it.ExpiredDate == nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("No. Batch dan Tanggal Kedaluwarsa (ED) wajib diisi untuk %s", it.ProductName), nil)
			return
		}
		tx.Model(it).Updates(map[string]interface{}{"batch_number": it.BatchNumber, "expired_date": it.ExpiredDate})

		if _, err := services.MutateStock(tx, services.StockMutationParams{
			CompanyID:    companyID,
			BranchID:     entry.BranchID,
			WarehouseID:  entry.WarehouseID,
			ProductID:    it.ProductID,
			DocType:      "ITEM_IN",
			DocNo:        entry.DocNo,
			MovementType: "IN",
			Qty:          it.Qty,
			UnitCost:     it.UnitPrice,
			BatchNumber:  it.BatchNumber,
			ExpiredDate:  it.ExpiredDate,
			Notes:        fmt.Sprintf("Item Masuk: %s (Batch: %s) %s", entry.DocNo, it.BatchNumber, entry.Notes),
			CreatedBy:    userID,
		}); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		services.AssignExpiryBarcode(tx, entry.WarehouseID, it.ProductID, it.BatchNumber, it.ExpiredDate)
		subTotal += it.Qty * it.UnitPrice
	}

	if subTotal > 0 {
		if _, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    entry.BranchID,
			Date:        entry.Date,
			RefType:     "ITEM_IN",
			RefNo:       entry.DocNo,
			Description: fmt.Sprintf("Jurnal Item Masuk %s", entry.DocNo),
			CreatedBy:   userID,
			Entries: []services.JournalEntryParam{
				{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: subTotal, Description: fmt.Sprintf("Item Masuk Persediaan %s", entry.DocNo)},
				{AccountCode: services.OtherIncomeAccountCode(tx, companyID), Credit: subTotal, Description: fmt.Sprintf("Penyesuaian Masuk %s", entry.DocNo)},
			},
		}); errJ != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal: "+errJ.Error(), nil)
			return
		}
	}

	now := time.Now()
	if err := tx.Model(&models.ItemEntry{}).Where("id = ?", entry.ID).Updates(map[string]interface{}{
		"status": "POSTED", "verified_at": now, "verified_by": userID, "verified_by_name": userName,
	}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui status barang masuk", err.Error())
		return
	}
	tx.Commit()
	utils.SendSuccess(c, "Barang masuk "+entry.DocNo+" terverifikasi. Stok per batch & jurnal telah dibukukan.", gin.H{"id": entry.ID, "status": "POSTED"})
}

// parseDateStrPtr menerima "2006-01-02" atau RFC3339; kosong → nil.
func parseDateStrPtr(v *string) *time.Time {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02T15:04:05.000Z"} {
		if t, err := time.Parse(layout, strings.TrimSpace(*v)); err == nil {
			return &t
		}
	}
	return nil
}

func (h *InventoryHandler) UpdateItemEntry(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var entry models.ItemEntry
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&entry).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item masuk tidak ditemukan", nil)
		return
	}

	var req struct {
		Notes       *string `json:"notes"`
		AccountCode *string `json:"account_code"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if req.Notes != nil {
		entry.Notes = *req.Notes
	}
	if req.AccountCode != nil {
		entry.AccountCode = *req.AccountCode
	}
	entry.UpdatedBy = &userID
	entry.UpdatedByName = userName

	if err := database.DB.Save(&entry).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate item masuk", err.Error())
		return
	}

	utils.SendSuccess(c, "Item masuk berhasil diperbarui", entry)
}

func (h *InventoryHandler) DeleteItemEntry(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var cur models.ItemEntry
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&cur).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item masuk tidak ditemukan", nil)
		return
	}
	if cur.Status != "MENUNGGU_VERIFIKASI" {
		utils.SendError(c, http.StatusBadRequest, "Barang masuk yang sudah diverifikasi tidak dapat dihapus demi integritas stok dan akuntansi. Gunakan Barang Keluar untuk mengoreksi.", nil)
		return
	}

	tx := database.DB.Begin()
	tx.Where("item_entry_id = ?", id).Delete(&models.ItemEntryItem{})
	if err := tx.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.ItemEntry{}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus item masuk", err.Error())
		return
	}

	tx.Commit()
	utils.SendSuccess(c, "Item masuk berhasil dihapus", nil)
}

// ==========================================
// 3. ITEM KELUAR (OUTBOUND ITEM EXIT)
// ==========================================

func (h *InventoryHandler) GetItemExits(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)

	if search := c.Query("search"); search != "" {
		like := "%" + search + "%"
		query = query.Where("doc_no ILIKE ? OR notes ILIKE ?", like, like)
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		if wid, err := uuid.Parse(warehouseID); err == nil {
			query = query.Where("warehouse_id = ?", wid)
		}
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("date >= ?", startDate+" 00:00:00")
	}

	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	orderClause := "date DESC"
	if sortBy == "No Transaksi" || sortBy == "doc_no" {
		orderClause = "doc_no " + sortDir
	} else if sortBy == "Tanggal" || sortBy == "date" {
		orderClause = "date " + sortDir
	}

	var exits []models.ItemExit
	query.Preload("Warehouse").Preload("Items.Product").Order(orderClause).Find(&exits)

	utils.SendSuccess(c, "Daftar item keluar", exits)
}

func (h *InventoryHandler) GetItemExitByID(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var exit models.ItemExit
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("Warehouse").Preload("Items.Product").First(&exit).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item keluar tidak ditemukan", nil)
		return
	}

	utils.SendSuccess(c, "Detail item keluar", exit)
}

func (h *InventoryHandler) UpdateItemExit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var exit models.ItemExit
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&exit).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item keluar tidak ditemukan", nil)
		return
	}

	var req struct {
		Notes       *string `json:"notes"`
		AccountCode *string `json:"account_code"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if req.Notes != nil {
		exit.Notes = *req.Notes
	}
	if req.AccountCode != nil {
		exit.AccountCode = *req.AccountCode
	}
	exit.UpdatedBy = &userID
	exit.UpdatedByName = userName

	if err := database.DB.Save(&exit).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate item keluar", err.Error())
		return
	}

	utils.SendSuccess(c, "Item keluar berhasil diperbarui", exit)
}

// ==========================================
// 4. PESANAN ITEM TRANSFER (TRANSFER ORDERS)
// ==========================================

func (h *InventoryHandler) GetTransferOrders(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)

	if search := c.Query("search"); search != "" {
		like := "%" + search + "%"
		query = query.Where("order_no ILIKE ? OR notes ILIKE ?", like, like)
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		if wid, err := uuid.Parse(warehouseID); err == nil {
			query = query.Where("from_warehouse_id = ? OR to_warehouse_id = ?", wid, wid)
		}
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("date >= ?", startDate+" 00:00:00")
	}

	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}

	if status := c.Query("status"); status != "" && status != "Semua" {
		query = query.Where("status = ?", status)
	}

	if processStatus := c.Query("process_status"); processStatus != "" && processStatus != "Semua" {
		query = query.Where("process_status = ?", processStatus)
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	orderClause := "date DESC"
	if sortBy == "No Transaksi" || sortBy == "order_no" {
		orderClause = "order_no " + sortDir
	} else if sortBy == "Tanggal" || sortBy == "date" {
		orderClause = "date " + sortDir
	}

	var orders []models.ItemTransferOrder
	query.Preload("FromWarehouse").Preload("ToWarehouse").Preload("Items.Product").
		Order(orderClause).Find(&orders)

	utils.SendSuccess(c, "Daftar pesanan item transfer", orders)
}

func (h *InventoryHandler) GetTransferOrderByID(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var order models.ItemTransferOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("FromWarehouse").Preload("ToWarehouse").Preload("Items.Product").First(&order).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan transfer tidak ditemukan", nil)
		return
	}

	utils.SendSuccess(c, "Detail pesanan transfer", order)
}

func (h *InventoryHandler) CreateTransferOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	var req struct {
		FromWarehouseID uuid.UUID `json:"from_warehouse_id" binding:"required"`
		ToWarehouseID   uuid.UUID `json:"to_warehouse_id" binding:"required"`
		Date            *string   `json:"date"`
		DeliveryDate    *string   `json:"delivery_date"`
		Status          string    `json:"status"`
		Notes           string    `json:"notes"`
		Items           []struct {
			ProductID   uuid.UUID  `json:"product_id" binding:"required"`
			ProductCode string     `json:"product_code"`
			ProductName string     `json:"product_name"`
			Brand       string     `json:"brand"`
			Qty         float64    `json:"qty" binding:"required"`
			UnitID      *uuid.UUID `json:"unit_id"`
			UnitName    string     `json:"unit_name"`
		} `json:"items" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pesanan transfer tidak valid", err.Error())
		return
	}

	if req.FromWarehouseID == req.ToWarehouseID {
		utils.SendError(c, http.StatusBadRequest, "Gudang asal dan tujuan tidak boleh sama", nil)
		return
	}

	tx := database.DB.Begin()

	orderNo, err := services.GenerateDocNumber(tx, companyID, "PO-TR")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor pesanan transfer", err.Error())
		return
	}

	txnDate := time.Now()
	if req.Date != nil && *req.Date != "" {
		if parsed, err := time.Parse("2006-01-02", *req.Date); err == nil {
			txnDate = parsed
		} else if parsed, err := time.Parse(time.RFC3339, *req.Date); err == nil {
			txnDate = parsed
		}
	}

	delivDate := txnDate
	if req.DeliveryDate != nil && *req.DeliveryDate != "" {
		if parsed, err := time.Parse("2006-01-02", *req.DeliveryDate); err == nil {
			delivDate = parsed
		} else if parsed, err := time.Parse(time.RFC3339, *req.DeliveryDate); err == nil {
			delivDate = parsed
		}
	}

	var totalQty float64
	var orderItems []models.ItemTransferOrderItem
	for _, it := range req.Items {
		totalQty += it.Qty
		orderItems = append(orderItems, models.ItemTransferOrderItem{
			ProductID:   it.ProductID,
			ProductCode: it.ProductCode,
			ProductName: it.ProductName,
			Brand:       it.Brand,
			Qty:         it.Qty,
			ReceivedQty: 0,
			UnitID:      it.UnitID,
			UnitName:    it.UnitName,
		})
	}

	st := req.Status
	if st == "" {
		st = "PENDING"
	}

	order := models.ItemTransferOrder{
		CompanyID:       companyID,
		BranchID:        branchID,
		OrderNo:         orderNo,
		Date:            txnDate,
		DeliveryDate:    delivDate,
		FromWarehouseID: req.FromWarehouseID,
		ToWarehouseID:   req.ToWarehouseID,
		TotalQty:        totalQty,
		ReceivedQty:     0,
		Status:          st,
		ProcessStatus:   "BELUM",
		Notes:           req.Notes,
		CreatedBy:       userID,
		CreatedByName:   userName,
	}

	if err := tx.Create(&order).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat pesanan transfer", err.Error())
		return
	}

	for i := range orderItems {
		orderItems[i].TransferOrderID = order.ID
		tx.Create(&orderItems[i])
	}

	tx.Commit()
	utils.SendCreated(c, "Pesanan transfer berhasil dibuat", order)
}

func (h *InventoryHandler) UpdateTransferOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var order models.ItemTransferOrder
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&order).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan transfer tidak ditemukan", nil)
		return
	}

	var req struct {
		Notes         *string `json:"notes"`
		Status        *string `json:"status"`
		ProcessStatus *string `json:"process_status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if req.Notes != nil {
		order.Notes = *req.Notes
	}
	if req.Status != nil {
		order.Status = *req.Status
	}
	if req.ProcessStatus != nil {
		order.ProcessStatus = *req.ProcessStatus
	}
	order.UpdatedBy = &userID
	order.UpdatedByName = userName

	if err := database.DB.Save(&order).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate pesanan transfer", err.Error())
		return
	}

	utils.SendSuccess(c, "Pesanan transfer berhasil diperbarui", order)
}

func (h *InventoryHandler) DeleteTransferOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	tx := database.DB.Begin()
	tx.Where("transfer_order_id = ?", id).Delete(&models.ItemTransferOrderItem{})
	if err := tx.Where("id = ? AND company_id = ?", id, companyID).Delete(&models.ItemTransferOrder{}).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus pesanan transfer", err.Error())
		return
	}

	tx.Commit()
	utils.SendSuccess(c, "Pesanan transfer berhasil dihapus", nil)
}

// ==========================================
// 5. ITEM TRANSFER (PHYSICAL TRANSFER)
// ==========================================

func (h *InventoryHandler) GetTransfers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)

	if search := c.Query("search"); search != "" {
		like := "%" + search + "%"
		query = query.Where("transfer_no ILIKE ? OR notes ILIKE ?", like, like)
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		if wid, err := uuid.Parse(warehouseID); err == nil {
			query = query.Where("from_warehouse_id = ? OR to_warehouse_id = ?", wid, wid)
		}
	}

	if startDate := c.Query("start_date"); startDate != "" {
		query = query.Where("date >= ?", startDate+" 00:00:00")
	}

	if endDate := c.Query("end_date"); endDate != "" {
		query = query.Where("date <= ?", endDate+" 23:59:59")
	}

	sortBy := c.DefaultQuery("sort_by", "date")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))
	orderClause := "created_at " + sortDir
	if sortBy == "No Transaksi" || sortBy == "transfer_no" || sortBy == "code" {
		orderClause = "transfer_no " + sortDir
	} else if sortBy == "Tanggal" || sortBy == "date" {
		orderClause = "date " + sortDir
	} else if sortBy == "created_at" || sortBy == "waktu_input" {
		orderClause = "created_at " + sortDir
	}

	var transfers []models.WarehouseTransfer
	query.Preload("FromWarehouse").Preload("ToWarehouse").Preload("TransferOrder").Preload("Items.Product").
		Order(orderClause).Find(&transfers)

	utils.SendSuccess(c, "Daftar mutasi antar gudang", transfers)
}

func (h *InventoryHandler) GetTransferByID(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var transfer models.WarehouseTransfer
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("FromWarehouse").Preload("ToWarehouse").Preload("TransferOrder").Preload("Items.Product").First(&transfer).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item transfer tidak ditemukan", nil)
		return
	}

	utils.SendSuccess(c, "Detail item transfer", transfer)
}

func (h *InventoryHandler) UpdateTransfer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "ADMIN2"
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}

	var transfer models.WarehouseTransfer
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&transfer).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item transfer tidak ditemukan", nil)
		return
	}

	var req struct {
		Notes *string `json:"notes"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if req.Notes != nil {
		transfer.Notes = *req.Notes
	}
	transfer.UpdatedBy = &userID
	transfer.UpdatedByName = userName

	if err := database.DB.Save(&transfer).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate item transfer", err.Error())
		return
	}

	utils.SendSuccess(c, "Item transfer berhasil diperbarui", transfer)
}

// ==========================================
// 6. SALDO AWAL (INITIAL STOCK BALANCE)
// ==========================================

func (h *InventoryHandler) GetInitialStock(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	query := database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID)

	if search := c.Query("search"); search != "" {
		like := "%" + search + "%"
		query = query.Where("product_code ILIKE ? OR product_name ILIKE ? OR notes ILIKE ?", like, like, like)
	}

	if warehouseID := c.Query("warehouse_id"); warehouseID != "" && warehouseID != "all" {
		if wid, err := uuid.Parse(warehouseID); err == nil {
			query = query.Where("warehouse_id = ?", wid)
		}
	}

	var items []models.InitialStockEntry
	query.Preload("Warehouse").Preload("Product").Order("product_code ASC").Find(&items)

	// Summary totals
	var totQty float64
	var subTotal float64
	for _, it := range items {
		if it.Status == docCancelled {
			continue
		}
		totQty += it.Qty
		subTotal += it.TotalPrice
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Daftar saldo awal item",
		"data":    items,
		"meta": gin.H{
			"total_items": totQty,
			"sub_total":   subTotal,
		},
	})
}

// ==========================================
// 7. STOCK OPNAME
// ==========================================

func (h *InventoryHandler) GetStockOpnames(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var opnames []models.StockOpname
	database.DB.Scopes(branchScope(c, "branch_id")).Where("company_id = ?", companyID).
		Preload("Warehouse").Preload("User").Preload("Items.Product").
		Order("date DESC").Find(&opnames)

	utils.SendSuccess(c, "Daftar stok opname", opnames)
}

func (h *InventoryHandler) CreateStockOpname(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id" binding:"required"`
		Notes       string    `json:"notes"`
		Items       []struct {
			ProductID   uuid.UUID `json:"product_id" binding:"required"`
			PhysicalQty float64   `json:"physical_qty"`
			Notes       string    `json:"notes"`
		} `json:"items" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data stok opname tidak valid", err.Error())
		return
	}

	tx := database.DB.Begin()

	opnameNo, err := services.GenerateDocNumber(tx, companyID, "OP")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor dokumen opname", err.Error())
		return
	}

	opname := models.StockOpname{
		CompanyID:   companyID,
		BranchID:    branchID,
		WarehouseID: req.WarehouseID,
		OpnameNo:    opnameNo,
		Date:        time.Now(),
		Status:      "COMPLETED",
		Notes:       req.Notes,
		CreatedBy:   userID,
	}

	if err := tx.Create(&opname).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan opname", err.Error())
		return
	}

	var totalVarianceValue float64

	for _, item := range req.Items {
		var balance models.StockBalance
		tx.Where("warehouse_id = ? AND product_id = ?", req.WarehouseID, item.ProductID).First(&balance)

		diffQty := item.PhysicalQty - balance.Qty
		varianceVal := diffQty * balance.AvgCost
		totalVarianceValue += varianceVal

		opItem := models.StockOpnameItem{
			OpnameID:      opname.ID,
			ProductID:     item.ProductID,
			SystemQty:     balance.Qty,
			PhysicalQty:   item.PhysicalQty,
			DifferenceQty: diffQty,
			CostPerUnit:   balance.AvgCost,
			TotalVariance: varianceVal,
			Notes:         item.Notes,
		}
		tx.Create(&opItem)

		// Mutate stock if difference
		if diffQty > 0 {
			_, err := services.MutateStock(tx, services.StockMutationParams{
				CompanyID:    companyID,
				BranchID:     branchID,
				WarehouseID:  req.WarehouseID,
				ProductID:    item.ProductID,
				DocType:      "OPNAME",
				DocNo:        opname.OpnameNo,
				MovementType: "IN",
				Qty:          diffQty,
				UnitCost:     balance.AvgCost,
				Notes:        fmt.Sprintf("Penyesuaian Opname Lebih Fisik: %s", opname.OpnameNo),
				CreatedBy:    userID,
			})
			if err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
				return
			}
		} else if diffQty < 0 {
			_, err := services.MutateStock(tx, services.StockMutationParams{
				CompanyID:    companyID,
				BranchID:     branchID,
				WarehouseID:  req.WarehouseID,
				ProductID:    item.ProductID,
				DocType:      "OPNAME",
				DocNo:        opname.OpnameNo,
				MovementType: "OUT",
				Qty:          -diffQty,
				UnitCost:     balance.AvgCost,
				Notes:        fmt.Sprintf("Penyesuaian Opname Kurang Fisik: %s", opname.OpnameNo),
				CreatedBy:    userID,
			})
			if err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
				return
			}
		}
	}

	// Post Accounting Journal
	if totalVarianceValue != 0 {
		var entries []services.JournalEntryParam
		if totalVarianceValue > 0 {
			entries = append(entries,
				services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: totalVarianceValue, Credit: 0, Description: "Koreksi Fisik Lebih Stok Opname"},
				services.JournalEntryParam{AccountCode: services.OtherIncomeAccountCode(tx, companyID), Debit: 0, Credit: totalVarianceValue, Description: "Pendapatan Selisih Stok Opname"},
			)
		} else {
			lossVal := -totalVarianceValue
			entries = append(entries,
				services.JournalEntryParam{AccountCode: services.ResolveSettingAccountCode(tx, companyID, "item_out_expense", "6-4000", "Beban Item Keluar / Pemusnahan", "EXPENSE", "OPERATING_EXPENSE", "DEBIT"), Debit: lossVal, Credit: 0, Description: "Beban Selisih Stok Opname Hilang/Rusak"},
				services.JournalEntryParam{AccountCode: services.InventoryAccountCode(tx, companyID), Debit: 0, Credit: lossVal, Description: "Koreksi Fisik Kurang Persediaan"},
			)
		}

		if _, errJ := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID:   companyID,
			BranchID:    branchID,
			Date:        time.Now(),
			RefType:     "OPNAME",
			RefNo:       opname.OpnameNo,
			Description: fmt.Sprintf("Jurnal Penyesuaian Hasil Stok Opname %s", opname.OpnameNo),
			CreatedBy:   userID,
			Entries:     entries,
		}); errJ != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal membuat jurnal: "+errJ.Error(), nil)
			return
		}
	}

	tx.Commit()
	utils.SendCreated(c, "Stok opname berhasil disimpan dan stok disinkronkan", opname)
}

// ==========================================
// 8. PROSES PERBAIKAN SALDO & UTILITIES
// ==========================================

func (h *InventoryHandler) FixStockBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	var products []models.Product
	database.DB.Where("company_id = ?", companyID).Find(&products)

	var warehouses []models.Warehouse
	database.DB.Where("company_id = ?", companyID).Find(&warehouses)

	fixedCount := 0
	for _, w := range warehouses {
		for _, p := range products {
			var movements []models.StockMovement
			database.DB.Where("warehouse_id = ? AND product_id = ?", w.ID, p.ID).
				Order("created_at ASC").Find(&movements)

			var runningQty float64
			for _, m := range movements {
				if m.MovementType == "IN" {
					runningQty += m.Qty
				} else if m.MovementType == "OUT" {
					runningQty -= m.Qty
				}
			}

			var bal models.StockBalance
			if err := database.DB.Where("warehouse_id = ? AND product_id = ?", w.ID, p.ID).First(&bal).Error; err == nil {
				if bal.Qty != runningQty {
					bal.Qty = runningQty
					bal.AvailableQty = runningQty - bal.ReservedQty
					database.DB.Save(&bal)
					fixedCount++
				}
			}
		}
	}

	utils.SendSuccess(c, fmt.Sprintf("Proses perbaikan saldo selesai. Sebanyak %d saldo item disinkronkan kembali.", fixedCount), gin.H{
		"fixed_count": fixedCount,
	})
}
