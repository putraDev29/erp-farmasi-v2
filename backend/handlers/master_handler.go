package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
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
	"gorm.io/gorm/clause"
)

type MasterHandler struct{}

func NewMasterHandler() *MasterHandler {
	return &MasterHandler{}
}

// UploadProductImage handles uploading a product image to ./uploads/products
func (h *MasterHandler) UploadProductImage(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File gambar wajib dipilih", err.Error())
		return
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
	default:
		utils.SendError(c, http.StatusBadRequest, "Format gambar tidak didukung (gunakan JPG, PNG, WEBP, atau GIF)", "")
		return
	}

	uploadDir := filepath.Join(".", "uploads", "products")
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat direktori upload", err.Error())
		return
	}

	storedFileName := fmt.Sprintf("%s%s", uuid.New().String(), ext)
	destPath := filepath.Join(uploadDir, storedFileName)
	if err := c.SaveUploadedFile(fileHeader, destPath); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan file gambar", err.Error())
		return
	}

	utils.CompressImageFile(destPath) // kecilkan foto agar hemat ruang & cepat dimuat

	webPath := fmt.Sprintf("/uploads/products/%s", storedFileName)
	utils.SendSuccess(c, "Gambar produk berhasil diunggah", gin.H{
		"url": webPath,
	})
}

// Products
func (h *MasterHandler) GetProducts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	warehouseID := c.Query("warehouse_id")
	categoryID := c.Query("category_id")
	brandID := c.Query("brand_id")
	prodType := c.Query("type")
	rack := c.Query("rack")
	stockOption := c.Query("stock_option")
	discontinued := c.Query("discontinued")
	sortBy := c.DefaultQuery("sort_by", "code")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "asc"))
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "25"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 25
	}

	baseQuery := database.DB.Model(&models.Product{}).
		Where("company_id = ?", companyID).
		Preload("Category").Preload("SubCategory").Preload("Brand").Preload("BaseUnit").
		Preload("Conversions", "deleted_at IS NULL").Preload("Conversions.FromUnit"). // untuk tampilan stok dalam Box + satuan terkecil
		Preload("Supplier").Preload("StockBalances", "warehouse_id IN (?)", viewWarehouseIDs(c))

	if c.Query("include_prices") == "true" {
		baseQuery = baseQuery.Preload("Prices", "deleted_at IS NULL")
	}

	if keyword2 := strings.TrimSpace(c.Query("keyword2")); keyword2 != "" {
		like := "%" + keyword2 + "%"
		baseQuery = baseQuery.Where(`(
			rack ILIKE ? OR
			EXISTS (SELECT 1 FROM unit_racks ur WHERE ur.product_id = products.id AND ur.deleted_at IS NULL AND ur.rack ILIKE ?) OR
			EXISTS (SELECT 1 FROM categories cat WHERE cat.id = products.category_id AND cat.deleted_at IS NULL AND cat.name ILIKE ?) OR
			EXISTS (SELECT 1 FROM units u WHERE u.id = products.base_unit_id AND u.deleted_at IS NULL AND (u.code ILIKE ? OR u.name ILIKE ?)) OR
			EXISTS (SELECT 1 FROM unit_conversions uc JOIN units u2 ON u2.id = uc.from_unit_id WHERE uc.product_id = products.id AND uc.deleted_at IS NULL AND u2.deleted_at IS NULL AND (u2.code ILIKE ? OR u2.name ILIKE ?))
		)`, like, like, like, like, like, like, like)
	}
	if categoryID != "" && categoryID != "ALL" && categoryID != "Semua" {
		baseQuery = baseQuery.Where("category_id = ?", categoryID)
	}
	if brandID != "" && brandID != "ALL" && brandID != "Semua" {
		baseQuery = baseQuery.Where("brand_id = ?", brandID)
	}
	if prodType != "" && prodType != "ALL" && prodType != "Semua" {
		baseQuery = baseQuery.Where("type = ?", prodType)
	}
	if rack != "" {
		baseQuery = baseQuery.Where("rack ILIKE ?", "%"+rack+"%")
	}
	if discontinued == "true" {
		baseQuery = baseQuery.Where("sales_status IN ('TIDAK_DIJUAL', 'BISA_BELI_TIDAK_DIJUAL')")
	} else if discontinued == "false" {
		baseQuery = baseQuery.Where("sales_status = 'MASIH_DIJUAL'")
	}

	// Filter Regulasi Obat PBF vs Apotek
	distChannel := c.Query("distribution_channel")
	isSoldPharmacy := c.Query("is_sold_in_pharmacy")
	drugClass := c.Query("drug_classification")
	targetFacility := c.Query("target_facility")

	if distChannel != "" && distChannel != "ALL" && distChannel != "Semua" {
		baseQuery = baseQuery.Where("distribution_channel = ?", distChannel)
	}
	if isSoldPharmacy == "true" {
		baseQuery = baseQuery.Where("is_sold_in_pharmacy = true AND distribution_channel != 'PBF_ONLY'")
	} else if isSoldPharmacy == "false" {
		baseQuery = baseQuery.Where("is_sold_in_pharmacy = false OR distribution_channel = 'PBF_ONLY'")
	}
	if drugClass != "" && drugClass != "ALL" && drugClass != "Semua" {
		baseQuery = baseQuery.Where("drug_classification = ?", drugClass)
	}
	if strings.ToLower(targetFacility) == "apotek" {
		baseQuery = baseQuery.Where("is_sold_in_pharmacy = true AND distribution_channel != 'PBF_ONLY'")
	}

	// Filter Khusus Penjualan Kasir Retail OTC:
	// Hanya menampilkan Obat Bebas, Obat Bebas Terbatas, Alkes, dan Lainnya (Vitamin/Herbal).
	// Obat Keras hanya tampil di unit Apotek (wajib unggah resep). Narkotika, Psikotropika, Prekursor, OOT, dan Khusus RS TIDAK DITAMPILKAN.
	retailOnly := c.Query("retail_only")
	if retailOnly == "true" {
		baseQuery = baseQuery.Where("is_sold_in_pharmacy = true AND distribution_channel != 'PBF_ONLY' AND sales_status = 'MASIH_DIJUAL'")
		classes := []string{"OBAT_BEBAS", "OBAT_BEBAS_TERBATAS", "ALKES", "LAINNYA", "BEBAS", "BEBAS_TERBATAS"}
		if isApotekCompany(database.DB, c.MustGet("company_id").(uuid.UUID)) {
			classes = append(classes, "OBAT_KERAS", "KERAS") // dijual kasir apotek dengan unggah resep
		}
		baseQuery = baseQuery.Where("drug_classification IN ?", classes)
	}

	kw := strings.TrimSpace(search)
	kwRunes := []rune(strings.ToLower(kw))
	useAlpha := c.Query("fallback_alpha") == "true"

	query := baseQuery.Session(&gorm.Session{})
	if kw != "" {
		if useAlpha && len(kwRunes) == 1 {
			// 1 huruf: tampilkan berdasarkan huruf pertama
			query = query.Where("LOWER(TRIM(name)) LIKE ?", string(kwRunes)+"%")
		} else {
			query = query.Where("name ILIKE ? OR code ILIKE ? OR barcode ILIKE ? OR sku ILIKE ?", "%"+kw+"%", "%"+kw+"%", "%"+kw+"%", "%"+kw+"%")
		}
	}

	// Order by clause
	direction := "ASC"
	if strings.ToLower(sortDir) == "desc" {
		direction = "DESC"
	}
	orderClause := "code " + direction
	switch strings.ToLower(sortBy) {
	case "name":
		orderClause = "LOWER(TRIM(name)) " + direction + ", name " + direction
	case "purchase_price":
		orderClause = "purchase_price " + direction
	case "selling_price":
		orderClause = "selling_price " + direction
	case "rack":
		orderClause = "rack " + direction
	case "created_at", "waktu_input", "terbaru":
		orderClause = "created_at " + direction
	case "code", "kode":
		orderClause = "code " + direction
	default:
		orderClause = "created_at DESC"
	}

	var total int64
	query.Count(&total)
	if total == 0 && useAlpha && len(kwRunes) == 1 {
		query, total = alphaFallbackProductQuery(baseQuery, string(kwRunes[:1]))
		orderClause = "LOWER(TRIM(name)) ASC, name ASC"
	}

	var products []models.Product
	qFind := query.Preload("Images").Offset((page - 1) * pageSize).Limit(pageSize)
	if useAlpha && len(kwRunes) > 0 {
		prefix := string(kwRunes) + "%"
		firstPrefix := string(kwRunes[:1]) + "%"
		qFind = qFind.Clauses(clause.OrderBy{
			Expression: clause.Expr{
				SQL:  "CASE WHEN LOWER(TRIM(name)) LIKE ? THEN 0 WHEN LOWER(TRIM(name)) LIKE ? THEN 1 ELSE 2 END ASC, " + orderClause,
				Vars: []interface{}{prefix, firstPrefix},
			},
		})
	} else {
		qFind = qFind.Order(orderClause)
	}
	qFind.Find(&products)

	ids := make([]uuid.UUID, 0, len(products))
	for _, p := range products {
		ids = append(ids, p.ID)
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
	expired := map[[2]uuid.UUID]float64{}
	expIDs := make([]uuid.UUID, 0, len(products))
	for i := range products {
		expIDs = append(expIDs, products[i].ID)
	}
	expRows, err := services.BlockedStock(database.DB, expIDs)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok kedaluwarsa/karantina", err.Error())
		return
	}
	for _, r := range expRows {
		expired[[2]uuid.UUID{r.WarehouseID, r.ProductID}] = r.Qty
	}

	// Calculate and assign TotalStock and AvgCost per product
	for i := range products {
		var totalQty float64
		var totalCost float64
		var countBalance float64
		for _, sb := range products[i].StockBalances {
			if warehouseID == "" || warehouseID == "all" || warehouseID == "Semua" || sb.WarehouseID.String() == warehouseID {
				totalQty += sb.Qty
				products[i].HeldStock += held[[2]uuid.UUID{sb.WarehouseID, sb.ProductID}]
				products[i].ExpiredStock += expired[[2]uuid.UUID{sb.WarehouseID, sb.ProductID}]
				if sb.AvgCost > 0 {
					totalCost += sb.AvgCost
					countBalance++
				}
			}
		}
		products[i].TotalStock = totalQty
		products[i].AvailableStock = max(totalQty-products[i].HeldStock-products[i].ExpiredStock, 0)
		products[i].Stock = totalQty
		if countBalance > 0 {
			products[i].AvgCost = totalCost / countBalance
		} else {
			products[i].AvgCost = products[i].PurchasePrice
		}
	}

	// Rak & isi per satuan untuk daftar item
	var rackWh interface{} = viewWarehouseIDs(c)
	if id, err := uuid.Parse(warehouseID); err == nil {
		rackWh = []uuid.UUID{id}
	}
	units, errRack := rackUnits(database.DB, products, rackWh)
	if errRack != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat rak", errRack.Error())
		return
	}
	for i := range products {
		products[i].RackUnits = units[products[i].ID]
	}

	// Optional filtering by stock level in memory if requested
	if stockOption != "" && stockOption != "ALL" && stockOption != "Semua Data" {
		var filtered []models.Product
		for _, p := range products {
			switch stockOption {
			case "STOK_ADA":
				if p.TotalStock > 0 {
					filtered = append(filtered, p)
				}
			case "STOK_KOSONG":
				if p.TotalStock == 0 {
					filtered = append(filtered, p)
				}
			case "STOK_MINUS":
				if p.TotalStock < 0 {
					filtered = append(filtered, p)
				}
			case "STOK_MINIMUM":
				if p.TotalStock <= p.MinStock {
					filtered = append(filtered, p)
				}
			default:
				filtered = append(filtered, p)
			}
		}
		products = filtered
	}

	utils.SendPaginated(c, "Daftar produk", products, total, page, pageSize)
}

// alphaFallbackProductQuery menampilkan item obat berdasarkan huruf pertama (atau abjad terdekat bila kosong).
func alphaFallbackProductQuery(base *gorm.DB, firstChar string) (*gorm.DB, int64) {
	var total int64
	qPrefix := base.Session(&gorm.Session{}).Where("LOWER(TRIM(name)) LIKE ?", firstChar+"%")
	qPrefix.Count(&total)
	if total > 0 {
		return qPrefix, total
	}
	qGe := base.Session(&gorm.Session{}).Where("LOWER(TRIM(name)) >= ?", firstChar)
	qGe.Count(&total)
	if total > 0 {
		return qGe, total
	}
	qAll := base.Session(&gorm.Session{})
	qAll.Count(&total)
	return qAll, total
}

func (h *MasterHandler) GetProductByID(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	var product models.Product
	if err := database.DB.
		Preload("Category").Preload("SubCategory").Preload("Brand").Preload("BaseUnit").
		Preload("Supplier").Preload("ShareWarehouse").Preload("StockBalances", "warehouse_id IN (?)", viewWarehouseIDs(c)).
		Preload("CogsAccount").Preload("SalesAccount").Preload("ServiceRevenueAccount").
		Preload("InventoryAccount").Preload("NonInventoryAccount").Preload("WipAccount").
		Preload("AssemblyLaborAccount").Preload("AssemblyOverheadAccount").
		Preload("Conversions.ToUnit").Preload("Prices").
		Preload("Discounts").Preload("Images").
		First(&product, id).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Produk tidak ditemukan", err.Error())
		return
	}

	var totalQty float64
	for _, sb := range product.StockBalances {
		totalQty += sb.Qty
	}
	product.TotalStock = totalQty
	heldRows, err := services.HeldByWarehouse(database.DB, []uuid.UUID{product.ID})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok yang ditahan", err.Error())
		return
	}
	for _, r := range heldRows {
		for _, sb := range product.StockBalances {
			if sb.WarehouseID == r.WarehouseID {
				product.HeldStock += r.Qty
			}
		}
	}
	expRows, err := services.BlockedStock(database.DB, []uuid.UUID{product.ID})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok kedaluwarsa/karantina", err.Error())
		return
	}
	for _, r := range expRows {
		for _, sb := range product.StockBalances {
			if sb.WarehouseID == r.WarehouseID {
				product.ExpiredStock += r.Qty
			}
		}
	}
	product.AvailableStock = max(totalQty-product.HeldStock-product.ExpiredStock, 0)
	product.Stock = totalQty

	utils.SendSuccess(c, "Detail produk", product)
}

// productPriceError menolak harga/stok yang negatif pada master item.
func productPriceError(p *models.Product) string {
	switch {
	case p.PurchasePrice < 0:
		return "Harga beli tidak boleh negatif"
	case p.SellingPrice < 0:
		return "Harga jual tidak boleh negatif"
	case p.MarkupPercent < 0:
		return "Markup tidak boleh negatif"
	case p.MinStock < 0 || p.MaxStock < 0:
		return "Stok minimum/maksimum tidak boleh negatif"
	}
	return ""
}

func (h *MasterHandler) CreateProduct(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var product models.Product
	if err := c.ShouldBindJSON(&product); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data produk tidak valid", err.Error())
		return
	}

	product.Name = strings.TrimSpace(product.Name)
	if product.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama item wajib diisi", nil)
		return
	}
	if msg := productPriceError(&product); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	if product.Weight < 0 || product.Weight > maxItemWeight || (product.Weight == 0 && productNeedsWeight(&product)) {
		utils.SendError(c, http.StatusBadRequest, "Isi berat per satuan terkecil (gram) di tab Dimensi Barang", nil)
		return
	}
	product.CompanyID = companyID
	product.UpdatedBy = &userID
	product.DosageForm = strings.ToUpper(strings.TrimSpace(product.DosageForm))
	if !services.ValidDosageForm(product.DosageForm) {
		utils.SendError(c, http.StatusBadRequest, "Bentuk sediaan tidak dikenal", nil)
		return
	}
	if !docResult(c, checkRackMaster(database.DB, companyID, product.Rack)) {
		return
	}

	// Auto generate code if empty or "Auto"
	if isAutoCode(product.Code) {
		product.Code = nextAutoCode(&models.Product{}, companyID, "ITM-%04d")
	}
	product.Code = strings.TrimSpace(product.Code)

	// Barcode: kosong tetap kosong
	product.Barcode = strings.TrimSpace(product.Barcode)
	// Barcode kosong tetap kosong: belum terdaftar, diisi petugas lewat scan HP (bukan diisi kode item)

	if rejectDuplicateCode(c, &models.Product{}, companyID, product.Code, uuid.Nil, "item") ||
		rejectDuplicateBarcode(c, companyID, product.Barcode, uuid.Nil) {
		return
	}

	tx := database.DB.Begin()
	if err := tx.Create(&product).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Gagal menambahkan produk (kode atau barcode mungkin duplikat)", err.Error())
		return
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Produk berhasil ditambahkan", product)
}

func (h *MasterHandler) UpdateProduct(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	var existing models.Product
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&existing).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Produk tidak ditemukan", err.Error())
		return
	}

	var payload models.Product
	if err := c.ShouldBindJSON(&payload); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data produk tidak valid", err.Error())
		return
	}

	payload.Name = strings.TrimSpace(payload.Name)
	if payload.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama item wajib diisi", nil)
		return
	}
	if msg := productPriceError(&payload); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	payload.DosageForm = strings.ToUpper(strings.TrimSpace(payload.DosageForm))
	if !services.ValidDosageForm(payload.DosageForm) {
		utils.SendError(c, http.StatusBadRequest, "Bentuk sediaan tidak dikenal", nil)
		return
	}
	if !strings.EqualFold(strings.TrimSpace(existing.Rack), strings.TrimSpace(payload.Rack)) {
		if !docResult(c, checkRackMaster(database.DB, companyID, payload.Rack)) {
			return
		}
	}

	if payload.Weight < 0 || payload.Weight > maxItemWeight || (payload.Weight == 0 && existing.Weight > 0 && productNeedsWeight(&payload)) {
		utils.SendError(c, http.StatusBadRequest, "Berat per satuan terkecil (gram) tidak boleh dikosongkan", nil)
		return
	}
	payload.ID = id
	payload.CompanyID = existing.CompanyID
	uid := c.MustGet("user_id").(uuid.UUID)
	payload.UpdatedBy = &uid
	payload.CreatedAt = existing.CreatedAt
	payload.Code = strings.TrimSpace(payload.Code)
	if payload.Code == "" {
		payload.Code = existing.Code
	}
	payload.Barcode = strings.TrimSpace(payload.Barcode)
	if rejectDuplicateCode(c, &models.Product{}, companyID, payload.Code, id, "item") ||
		rejectDuplicateBarcode(c, companyID, payload.Barcode, id) {
		return
	}

	// Isi satuan / satuan terkecil berubah pada item yang sudah punya stok: minta persetujuan dulu (X-Confirm-Unit-Change)
	if c.GetHeader(confirmUnitChangeHeader) != "true" {
		if msg := unitChangeWarning(database.DB, &existing, &payload); msg != "" {
			c.JSON(http.StatusConflict, gin.H{"success": false, "code": "UNIT_CHANGE_CONFIRM", "message": msg})
			return
		}
	}

	tx := database.DB.Begin()
	// Update conversions if provided
	if payload.Conversions != nil {
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.UnitConversion{})
		for i := range payload.Conversions {
			payload.Conversions[i].ID = uuid.Nil
			payload.Conversions[i].ProductID = id
		}
	}
	// Update prices if provided
	if payload.Prices != nil {
		tx.Unscoped().Where("product_id = ?", id).Delete(&models.ProductPrice{})
		for i := range payload.Prices {
			payload.Prices[i].ID = uuid.Nil
			payload.Prices[i].ProductID = id
		}
	}
	// Update discounts if provided
	if len(payload.Discounts) > 0 {
		tx.Where("product_id = ?", id).Delete(&models.ItemDiscount{})
		for i := range payload.Discounts {
			payload.Discounts[i].ProductID = id
		}
	}
	// Update images if provided
	if len(payload.Images) > 0 {
		tx.Where("product_id = ?", id).Delete(&models.ProductImage{})
		for i := range payload.Images {
			payload.Images[i].ProductID = id
		}
	}

	if err := tx.Save(&payload).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusBadRequest, "Gagal memperbarui produk", err.Error())
		return
	}
	if payload.Weight > 0 {
		if err := models.FillMissingWeights(tx, id); err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal melengkapi berat transaksi", err.Error())
			return
		}
	}

	// Rak / lokasi di formulir item juga dicatat (satuan dasar; tidak terikat gudang tertentu)
	if existing.Rack != payload.Rack || existing.StorageLocation != payload.StorageLocation {
		if payload.BaseUnitID != nil {
			if err := logRackEdits(tx, c, payload, uuid.Nil,
				[]rackUnit{{UnitID: *payload.BaseUnitID, Rack: existing.Rack, StorageLocation: existing.StorageLocation}},
				[]rackUnit{{UnitID: *payload.BaseUnitID, Rack: payload.Rack, StorageLocation: payload.StorageLocation}}); err != nil {
				tx.Rollback()
				utils.SendError(c, http.StatusInternalServerError, "Gagal mencatat perubahan rak", err.Error())
				return
			}
		}
	}

	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, "Produk berhasil diperbarui", payload)
}

// UpdateProductSellingPrice memperbarui harga jual dan persentase margin produk (serta level harga 1..6) dari transaksi pembelian/PO.
func (h *MasterHandler) UpdateProductSellingPrice(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}
	type tierInput struct {
		TierIndex     int     `json:"tier_index"`
		MarkupPercent float64 `json:"markup_percent"`
		Price         float64 `json:"price"`
	}
	var req struct {
		UnitID        string      `json:"unit_id"`
		MarkupPercent float64     `json:"markup_percent"`
		SellingPrice  float64     `json:"selling_price"`
		Tiers         []tierInput `json:"tiers"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data harga jual tidak valid", err.Error())
		return
	}
	if math.IsNaN(req.SellingPrice) || math.IsInf(req.SellingPrice, 0) || req.SellingPrice < 0 ||
		math.IsNaN(req.MarkupPercent) || math.IsInf(req.MarkupPercent, 0) || req.MarkupPercent < 0 {
		utils.SendError(c, http.StatusBadRequest, "Harga jual dan persentase harus bernilai 0 atau positif", nil)
		return
	}
	for _, t := range req.Tiers {
		if t.TierIndex < 1 || t.TierIndex > 6 || math.IsNaN(t.Price) || t.Price < 0 || math.IsNaN(t.MarkupPercent) || t.MarkupPercent < 0 {
			utils.SendError(c, http.StatusBadRequest, "Data level harga tidak valid", nil)
			return
		}
		if t.TierIndex == 1 && (t.Price > 0 || t.MarkupPercent > 0) {
			req.SellingPrice = t.Price
			req.MarkupPercent = t.MarkupPercent
		}
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var product models.Product
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&product).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Produk tidak ditemukan", err.Error())
		return
	}

	unitIDStr := strings.TrimSpace(req.UnitID)
	isBase := unitIDStr == "" || (product.BaseUnitID != nil && unitIDStr == product.BaseUnitID.String())
	var targetUnitID uuid.UUID
	if isBase && product.BaseUnitID != nil {
		targetUnitID = *product.BaseUnitID
	} else if unitIDStr != "" {
		parsedUID, err := uuid.Parse(unitIDStr)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, "Satuan tidak valid", nil)
			return
		}
		targetUnitID = parsedUID
	}

	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if isBase {
			if err := tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", id, companyID).Updates(map[string]any{
				"selling_price":  req.SellingPrice,
				"markup_percent": req.MarkupPercent,
				"updated_by":     userID,
			}).Error; err != nil {
				return err
			}
		} else {
			var conv models.UnitConversion
			if err := tx.Where("product_id = ? AND from_unit_id = ?", id, targetUnitID).First(&conv).Error; err != nil {
				if err := tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", id, companyID).Updates(map[string]any{
					"selling_price":  req.SellingPrice,
					"markup_percent": req.MarkupPercent,
					"updated_by":     userID,
				}).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Model(&models.UnitConversion{}).Where("id = ?", conv.ID).Updates(map[string]any{
					"selling_price":  req.SellingPrice,
					"markup_percent": req.MarkupPercent,
				}).Error; err != nil {
					return err
				}
				if product.SellingPrice <= 0 && conv.Multiplier > 0 {
					baseSell := math.Round((req.SellingPrice/conv.Multiplier)*100) / 100
					if err := tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", id, companyID).Updates(map[string]any{
						"selling_price":  baseSell,
						"markup_percent": req.MarkupPercent,
						"updated_by":     userID,
					}).Error; err != nil {
						return err
					}
				}
			}
		}

		if len(req.Tiers) > 0 && targetUnitID != uuid.Nil {
			for _, t := range req.Tiers {
				var existing models.ProductPrice
				findErr := tx.Where("product_id = ? AND unit_id = ? AND price_type = 'LEVEL' AND tier_index = ?", id, targetUnitID, t.TierIndex).First(&existing).Error
				if t.Price <= 0 && t.MarkupPercent <= 0 {
					if findErr == nil {
						if err := tx.Delete(&existing).Error; err != nil {
							return err
						}
					}
					continue
				}
				if findErr == nil {
					if err := tx.Model(&existing).Updates(map[string]any{
						"price":          t.Price,
						"markup_percent": t.MarkupPercent,
					}).Error; err != nil {
						return err
					}
				} else {
					np := models.ProductPrice{
						ProductID:     id,
						UnitID:        targetUnitID,
						PriceType:     "LEVEL",
						TierIndex:     t.TierIndex,
						MinQty:        1,
						MarkupPercent: t.MarkupPercent,
						Price:         t.Price,
					}
					if err := tx.Create(&np).Error; err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal memperbarui harga jual", err.Error())
		return
	}

	utils.SendSuccess(c, "Harga jual berhasil diperbarui", gin.H{
		"id":             id,
		"unit_id":        unitIDStr,
		"selling_price":  req.SellingPrice,
		"markup_percent": req.MarkupPercent,
	})
}

func (h *MasterHandler) DeleteProduct(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", err.Error())
		return
	}

	companyID := c.MustGet("company_id").(uuid.UUID)
	var product models.Product
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&product).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Item tidak ditemukan", err.Error())
		return
	}
	if rejectIfInUse(c, id, "Item", productRefs) {
		return
	}
	var stockLeft float64
	database.DB.Model(&models.StockBalance{}).Where("product_id = ?", id).Select("COALESCE(SUM(ABS(qty)), 0)").Scan(&stockLeft)
	if stockLeft > 0 {
		utils.SendError(c, http.StatusConflict, "Item tidak dapat dihapus karena masih memiliki saldo stok. Nonaktifkan saja bila tidak dipakai lagi.", "in use")
		return
	}

	// Item belum pernah ditransaksikan: hapus beserta data turunannya (harga, konversi, gambar, diskon, saldo stok kosong)
	tx := database.DB.Begin()
	tx.Where("product_id = ?", id).Delete(&models.UnitConversion{})
	tx.Where("product_id = ?", id).Delete(&models.ProductPrice{})
	tx.Where("product_id = ?", id).Delete(&models.ProductImage{})
	tx.Where("product_id = ?", id).Delete(&models.ItemDiscount{})
	tx.Where("product_id = ?", id).Delete(&models.StockBalance{})
	if err := tx.Delete(&product).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus item", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}

	utils.SendSuccess(c, "Item berhasil dihapus", nil)
}

// Categories
func (h *MasterHandler) GetCategories(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var categories []models.Category
	query.Order("name ASC").Find(&categories)
	utils.SendSuccess(c, "Daftar kategori", categories)
}

func (h *MasterHandler) CreateCategory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var cat models.Category
	if err := c.ShouldBindJSON(&cat); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data kategori tidak valid", err.Error())
		return
	}
	cat.CompanyID = companyID
	if !requireName(c, &cat.Name, "kategori") {
		return
	}
	if isAutoCode(cat.Code) {
		cat.Code = nextAutoCode(&models.Category{}, companyID, "KAT-%03d")
	}
	cat.Code = strings.TrimSpace(cat.Code)
	if rejectDuplicateCode(c, &models.Category{}, companyID, cat.Code, uuid.Nil, "jenis") {
		return
	}
	if err := database.DB.Create(&cat).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat kategori", err.Error())
		return
	}
	utils.SendCreated(c, "Kategori berhasil dibuat", cat)
}

func (h *MasterHandler) UpdateCategory(c *gin.Context) {
	updateMasterRecord[models.Category](c, "Kategori", "jenis")
}

func (h *MasterHandler) DeleteCategory(c *gin.Context) {
	deleteMasterRecord[models.Category](c, "Jenis", categoryRefs)
}

// Brands
func (h *MasterHandler) GetBrands(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var brands []models.Brand
	query.Order("name ASC").Find(&brands)
	utils.SendSuccess(c, "Daftar merek", brands)
}

func (h *MasterHandler) CreateBrand(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var brand models.Brand
	if err := c.ShouldBindJSON(&brand); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data merek tidak valid", err.Error())
		return
	}
	brand.CompanyID = companyID
	if !requireName(c, &brand.Name, "merek") {
		return
	}
	if isAutoCode(brand.Code) {
		brand.Code = nextAutoCode(&models.Brand{}, companyID, "MRK-%03d")
	}
	brand.Code = strings.TrimSpace(brand.Code)
	if rejectDuplicateCode(c, &models.Brand{}, companyID, brand.Code, uuid.Nil, "merek") {
		return
	}
	if err := database.DB.Create(&brand).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat merek", err.Error())
		return
	}
	utils.SendCreated(c, "Merek berhasil dibuat", brand)
}

func (h *MasterHandler) UpdateBrand(c *gin.Context) {
	updateMasterRecord[models.Brand](c, "Merek", "merek")
}

func (h *MasterHandler) DeleteBrand(c *gin.Context) {
	deleteMasterRecord[models.Brand](c, "Merek", brandRefs)
}

// Units
func (h *MasterHandler) GetUnits(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var units []models.Unit
	query.Order("name ASC").Find(&units)
	utils.SendSuccess(c, "Daftar satuan", units)
}

func (h *MasterHandler) CreateUnit(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var unit models.Unit
	if err := c.ShouldBindJSON(&unit); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data satuan tidak valid", err.Error())
		return
	}
	unit.CompanyID = companyID
	if !requireName(c, &unit.Name, "satuan") {
		return
	}
	if strings.TrimSpace(unit.Code) == "" || strings.EqualFold(unit.Code, "auto") {
		if strings.TrimSpace(unit.Name) != "" {
			unit.Code = strings.ToUpper(strings.TrimSpace(unit.Name))
			if len(unit.Code) > 15 {
				unit.Code = unit.Code[:15]
			}
		} else {
			unit.Code = nextAutoCode(&models.Unit{}, companyID, "STN-%02d")
		}
	}
	unit.Code = strings.TrimSpace(unit.Code)
	if strings.TrimSpace(unit.Name) == "" {
		unit.Name = unit.Code
	}
	if rejectDuplicateCode(c, &models.Unit{}, companyID, unit.Code, uuid.Nil, "satuan") {
		return
	}
	if err := database.DB.Create(&unit).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat satuan", err.Error())
		return
	}
	utils.SendCreated(c, "Satuan berhasil dibuat", unit)
}

func (h *MasterHandler) UpdateUnit(c *gin.Context) {
	updateMasterRecord[models.Unit](c, "Satuan", "satuan")
}

func (h *MasterHandler) DeleteUnit(c *gin.Context) {
	deleteMasterRecord[models.Unit](c, "Satuan", unitRefs)
}

// Suppliers
func (h *MasterHandler) GetSuppliers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}
	sortBy := c.DefaultQuery("sort_by", "name")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "asc"))

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(city) LIKE ? OR LOWER(address) LIKE ? OR LOWER(phone) LIKE ?",
			searchPattern, searchPattern, searchPattern, searchPattern, searchPattern)
	}

	orderClause := "created_at DESC"
	switch sortBy {
	case "code":
		orderClause = "code " + sortDir
	case "city":
		orderClause = "city " + sortDir
	case "created_at", "waktu_input", "terbaru":
		orderClause = "created_at " + sortDir
	default:
		if sortBy == "name" {
			orderClause = "name " + sortDir
		} else {
			orderClause = "created_at DESC"
		}
	}

	var suppliers []models.Supplier
	query.Order(orderClause).Find(&suppliers)
	utils.SendSuccess(c, "Daftar pemasok", suppliers)
}

// sanitizeEmptyJSONFields removes keys whose JSON value is "" so optional *time.Time / *uuid.UUID fields bind as nil.
func sanitizeEmptyJSONFields(c *gin.Context, fields ...string) error {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return err
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		return nil
	}
	changed := false
	for _, f := range fields {
		if s, ok := obj[f].(string); ok && strings.TrimSpace(s) == "" {
			delete(obj, f)
			changed = true
		}
	}
	if changed {
		cleaned, err := json.Marshal(obj)
		if err != nil {
			return err
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(cleaned))
	} else {
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	}
	return nil
}

func (h *MasterHandler) CreateSupplier(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if err := sanitizeEmptyJSONFields(c, "id", "pbf_license_expiry_date", "cdob_license_expiry_date", "apj_sipa_expiry_date"); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pemasok tidak valid", err.Error())
		return
	}
	var sup models.Supplier
	if err := c.ShouldBindJSON(&sup); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pemasok tidak valid", err.Error())
		return
	}
	sup.CompanyID = companyID
	sup.Name = strings.TrimSpace(sup.Name)
	if sup.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama supplier wajib diisi", nil)
		return
	}
	if isAutoCode(sup.Code) {
		sup.Code = nextAutoCode(&models.Supplier{}, companyID, "SUP-%04d")
	}
	sup.Code = strings.TrimSpace(sup.Code)
	if rejectDuplicateCode(c, &models.Supplier{}, companyID, sup.Code, uuid.Nil, "supplier") {
		return
	}
	if err := database.DB.Create(&sup).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat pemasok", err.Error())
		return
	}
	utils.SendCreated(c, "Pemasok berhasil dibuat", sup)
}

func (h *MasterHandler) UpdateSupplier(c *gin.Context) {
	if err := sanitizeEmptyJSONFields(c, "id", "pbf_license_expiry_date", "cdob_license_expiry_date", "apj_sipa_expiry_date"); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pemasok tidak valid", err.Error())
		return
	}
	updateMasterRecord[models.Supplier](c, "Pemasok", "supplier")
}

func (h *MasterHandler) DeleteSupplier(c *gin.Context) {
	deleteMasterRecord[models.Supplier](c, "Supplier", supplierRefs)
}

// SyncCompanyCustomersSpending updates all customers' total_spent and total_orders based on active sales
func SyncCompanyCustomersSpending(companyID uuid.UUID) {
	database.DB.Exec(`
		UPDATE customers c
		SET 
			total_spent = COALESCE(s.total_spent, 0),
			total_orders = COALESCE(s.total_orders, 0)
		FROM (
			SELECT customer_id, COUNT(id)::numeric as total_orders, COALESCE(SUM(total_amount), 0)::numeric as total_spent
			FROM sales
			WHERE company_id = ? AND status != 'CANCELLED' AND NOT is_opening
			GROUP BY customer_id
		) s
		WHERE c.id = s.customer_id AND c.company_id = ?
	`, companyID, companyID)

	database.DB.Exec(`
		UPDATE customers
		SET total_spent = 0, total_orders = 0
		WHERE company_id = ? AND id NOT IN (
			SELECT DISTINCT customer_id FROM sales WHERE company_id = ? AND status != 'CANCELLED' AND NOT is_opening
		) AND (total_spent != 0 OR total_orders != 0)
	`, companyID, companyID)
}

// Customers
func (h *MasterHandler) GetCustomers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	// Sinkronkan total belanja dan transaksi pelanggan dari riwayat penjualan nyata
	SyncCompanyCustomersSpending(companyID)

	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}
	sortBy := c.DefaultQuery("sort_by", "name")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "asc"))

	query := database.DB.Where("company_id = ?", companyID).Preload("CustomerGroup").Preload("Territory").Preload("SalesRep", func(db *gorm.DB) *gorm.DB { return db.Select("id, code, name") })
	if isUserPelanggan(c) {
		query = query.Where("user_id = ?", c.MustGet("user_id").(uuid.UUID))
	}
	if s := queryScope(c); s != nil {
		query = query.Where(s.customer("customers"))
	}
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(city) LIKE ? OR LOWER(address) LIKE ? OR LOWER(phone) LIKE ?",
			searchPattern, searchPattern, searchPattern, searchPattern, searchPattern)
	}

	orderClause := "created_at DESC"
	switch sortBy {
	case "code":
		orderClause = "code " + sortDir
	case "total_spent":
		orderClause = "total_spent " + sortDir
	case "created_at", "waktu_input", "terbaru":
		orderClause = "created_at " + sortDir
	default:
		if sortBy == "name" {
			orderClause = "name " + sortDir
		} else {
			orderClause = "created_at DESC"
		}
	}

	var customers []models.Customer
	query.Order(orderClause).Find(&customers)

	// Jumlah dokumen yang menunggu diperiksa per pelanggan
	var pending []struct {
		EntityID uuid.UUID
		N        int64
	}
	database.DB.Model(&models.DocumentAttachment{}).Select("entity_id, COUNT(*) AS n").
		Where("company_id = ? AND entity_type = 'customer' AND approval_status = 'PENDING'", companyID).Group("entity_id").Find(&pending)
	counts := map[uuid.UUID]int64{}
	for _, p := range pending {
		counts[p.EntityID] = p.N
	}
	for i := range customers {
		customers[i].PendingDocs = counts[customers[i].ID]
	}
	utils.SendSuccess(c, "Daftar pelanggan", customers)
}

type CustomerInput struct {
	ID                       *uuid.UUID `json:"id"`
	Code                     string     `json:"code"`
	Name                     string     `json:"name"`
	CustomerGroupID          *uuid.UUID `json:"customer_group_id"`
	TerritoryID              *uuid.UUID `json:"territory_id"`
	SalesRepID               *uuid.UUID `json:"sales_rep_id"`
	Phone                    string     `json:"phone"`
	Email                    string     `json:"email"`
	Address                  string     `json:"address"`
	City                     string     `json:"city"`
	Province                 string     `json:"province"`
	ContactPerson            string     `json:"contact_person"`
	Notes                    string     `json:"notes"`
	CreditLimit              float64    `json:"credit_limit"`
	TermOfPaymentDays        int        `json:"term_of_payment_days"`
	IsPharmacyFacility       bool       `json:"is_pharmacy_facility"`
	PharmacyType             string     `json:"pharmacy_type"`
	CustomerStatus           string     `json:"customer_status"`
	NIB                      string     `json:"nib"`
	OperationalLicenseNumber string     `json:"operational_license_number"`
	NPWP                     string     `json:"npwp"`
	SIANumber                string     `json:"sia_number"`
	SIAExpiryDate            *string    `json:"sia_expiry_date"`
	APJName                  string     `json:"apj_name"`
	APJSTRANumber            string     `json:"apj_stra_number"`
	APJSIPANumber            string     `json:"apj_sipa_number"`
	APJSIPAExpiryDate        *string    `json:"apj_sipa_expiry_date"`
	APJPhone                 string     `json:"apj_phone"`
	APJEmail                 string     `json:"apj_email"`
	IsActive                 *bool      `json:"is_active"`
	// Versi data yang sedang diedit; bila sudah diubah pihak lain (web / aplikasi) penyimpanan ditolak
	UpdatedAt *time.Time `json:"updated_at"`
	models.CustomerProfile
}

func parseCustomerDate(dateStr *string) *time.Time {
	if dateStr == nil {
		return nil
	}
	s := strings.TrimSpace(*dateStr)
	if s == "" || s == "null" {
		return nil
	}
	formats := []string{
		"2006-01-02",
		time.RFC3339,
		"2006-01-02T15:04:05",
		"02/01/2006",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return &t
		}
	}
	return nil
}

func (h *MasterHandler) CreateCustomer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyPelanggan(c) {
		return
	}
	var req CustomerInput
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pelanggan tidak valid", err.Error())
		return
	}

	var cust models.Customer
	if req.ID != nil && *req.ID != uuid.Nil {
		cust.ID = *req.ID
	}
	cust.CompanyID = companyID
	cust.Code = strings.TrimSpace(req.Code)
	cust.Name = strings.TrimSpace(req.Name)
	if cust.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama pelanggan wajib diisi", nil)
		return
	}
	cust.CustomerGroupID = req.CustomerGroupID
	cust.TerritoryID = req.TerritoryID
	cust.SalesRepID = cleanUUIDPtr(req.SalesRepID)
	if s := salesScopeOf(c); s != nil { // pelanggan baru dari sales: miliknya sendiri, atau bawahannya bila dipilih
		if cust.SalesRepID == nil || !s.hasRep(*cust.SalesRepID) {
			if s.rep == nil {
				utils.SendError(c, http.StatusBadRequest, "Akun ini belum dihubungkan ke Master Sales. Minta Admin menghubungkannya.", nil)
				return
			}
			cust.SalesRepID = &s.rep.ID
		}
	}
	if cust.SalesRepID == nil {
		cust.SalesRepID = defaultSalesForTerritory(database.DB, companyID, cust.TerritoryID)
	}
	if cust.SalesRepID != nil {
		now := time.Now()
		cust.SalesAssignedAt = &now
	}
	cust.Phone = req.Phone
	cust.Email = req.Email
	cust.Address = req.Address
	cust.City = req.City
	cust.Province = req.Province
	cust.ContactPerson = req.ContactPerson
	cust.Notes = req.Notes
	cust.CreditLimit = req.CreditLimit
	cust.TermOfPaymentDays = req.TermOfPaymentDays
	cust.IsPharmacyFacility = req.IsPharmacyFacility
	cust.PharmacyType = req.PharmacyType
	if cust.PharmacyType == "" {
		if cust.IsPharmacyFacility {
			cust.PharmacyType = "KLINIK"
		} else {
			cust.PharmacyType = "UMUM"
		}
	}
	cust.CustomerStatus = req.CustomerStatus
	if cust.CustomerStatus == "" {
		cust.CustomerStatus = "Terdaftar"
	}
	cust.NIB = req.NIB
	cust.OperationalLicenseNumber = req.OperationalLicenseNumber
	cust.NPWP = req.NPWP
	cust.SIANumber = req.SIANumber
	cust.SIAExpiryDate = parseCustomerDate(req.SIAExpiryDate)
	cust.APJName = req.APJName
	cust.APJSTRANumber = req.APJSTRANumber
	cust.APJSIPANumber = req.APJSIPANumber
	cust.APJSIPAExpiryDate = parseCustomerDate(req.APJSIPAExpiryDate)
	cust.APJPhone = req.APJPhone
	cust.APJEmail = req.APJEmail
	cust.CustomerProfile = req.CustomerProfile
	if req.IsActive != nil {
		cust.IsActive = *req.IsActive
	} else {
		cust.IsActive = true
	}

	if isAutoCode(cust.Code) {
		cust.Code = nextAutoCode(&models.Customer{}, companyID, "CUST-%04d")
	}
	cust.Code = strings.TrimSpace(cust.Code)
	if rejectDuplicateCode(c, &models.Customer{}, companyID, cust.Code, uuid.Nil, "pelanggan") {
		return
	}
	if err := database.DB.Create(&cust).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat pelanggan", err.Error())
		return
	}
	utils.SendCreated(c, "Pelanggan berhasil dibuat", cust)
}

func (h *MasterHandler) GetCustomerByID(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)
	var cust models.Customer
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).
		Preload("CustomerGroup").Preload("Territory").First(&cust).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", err.Error())
		return
	}
	if !ownsCustomer(c, cust.ID) {
		return
	}
	utils.SendSuccess(c, "Detail pelanggan", cust)
}

func (h *MasterHandler) UpdateCustomer(c *gin.Context) {
	id := c.Param("id")
	companyID := c.MustGet("company_id").(uuid.UUID)
	var cust models.Customer
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&cust).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", err.Error())
		return
	}

	var req CustomerInput
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}

	if !ownsCustomer(c, cust.ID) {
		return
	}
	if req.UpdatedAt != nil && req.UpdatedAt.Sub(cust.UpdatedAt).Abs() > time.Millisecond {
		utils.SendError(c, http.StatusConflict, "Data pelanggan baru saja diubah dari web / aplikasi. Muat ulang data terbaru lalu ulangi perubahan Anda.", nil)
		return
	}
	if isUserPelanggan(c) {
		updateOwnCustomer(c, &cust, &req)
		return
	}

	if strings.TrimSpace(req.Code) != "" {
		cust.Code = strings.TrimSpace(req.Code)
		if rejectDuplicateCode(c, &models.Customer{}, companyID, cust.Code, cust.ID, "pelanggan") {
			return
		}
	}
	if req.Name != "" {
		cust.Name = strings.TrimSpace(req.Name)
	}
	cust.CustomerGroupID = req.CustomerGroupID
	if salesScopeOf(c) == nil { // penanggung jawab & wilayah menentukan insentif: hanya Admin yang memindahkan
		cust.TerritoryID = req.TerritoryID
		to := cleanUUIDPtr(req.SalesRepID)
		if msg := customerLocked(database.DB, loadIncentiveScheme(database.DB, companyID), &cust, to); msg != "" {
			utils.SendError(c, http.StatusConflict, msg, nil)
			return
		}
		uid := c.MustGet("user_id").(uuid.UUID)
		if err := moveCustomerSales(database.DB, &cust, to, &uid, ""); err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal memindahkan pelanggan", err.Error())
			return
		}
	}
	cust.Phone = req.Phone
	cust.Email = req.Email
	cust.Address = req.Address
	cust.City = req.City
	cust.Province = req.Province
	cust.ContactPerson = req.ContactPerson
	cust.Notes = req.Notes
	cust.CreditLimit = req.CreditLimit
	cust.TermOfPaymentDays = req.TermOfPaymentDays
	cust.IsPharmacyFacility = req.IsPharmacyFacility
	if req.PharmacyType != "" {
		cust.PharmacyType = req.PharmacyType
	}
	// Terverifikasi / Ditolak hanya lewat tombol verifikasi; memilih "Menunggu Verifikasi" membatalkan verifikasi
	statusChanged := false
	if s := req.CustomerStatus; s != "" && s != cust.CustomerStatus && s != custVerified && s != custRejected {
		if s == custWaiting {
			if cust.IsVerified && !canVerifyCustomer(c) {
				return
			}
			statusChanged = cust.IsVerified
			setCustomerVerification(&cust, custWaiting, "")
		} else {
			cust.CustomerStatus = s
		}
	}
	cust.NIB = req.NIB
	cust.OperationalLicenseNumber = req.OperationalLicenseNumber
	cust.NPWP = req.NPWP
	cust.SIANumber = req.SIANumber
	cust.SIAExpiryDate = parseCustomerDate(req.SIAExpiryDate)
	cust.APJName = req.APJName
	cust.APJSTRANumber = req.APJSTRANumber
	cust.APJSIPANumber = req.APJSIPANumber
	cust.APJSIPAExpiryDate = parseCustomerDate(req.APJSIPAExpiryDate)
	cust.APJPhone = req.APJPhone
	cust.APJEmail = req.APJEmail
	cust.CustomerProfile = req.CustomerProfile
	if req.IsActive != nil {
		cust.IsActive = *req.IsActive
	}

	if err := database.DB.Save(&cust).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui pelanggan", err.Error())
		return
	}
	if statusChanged {
		pushCustomerVerification(&cust)
	} else {
		pushCustomerApp(&cust, "customer_data", "", "") // aplikasi pelanggan memuat data terbaru
	}
	utils.SendSuccess(c, "Pelanggan berhasil diperbarui", cust)
}

func (h *MasterHandler) DeleteCustomer(c *gin.Context) {
	if denyPelanggan(c) {
		return
	}
	deleteMasterRecord[models.Customer](c, "Pelanggan", customerRefs)
}

// POST /customers/:id/verify {action: verify | unverify | reject, notes}
// Tanpa action: membalik status seperti sebelumnya.
func (h *MasterHandler) VerifyCustomer(c *gin.Context) {
	if !canVerifyCustomer(c) {
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Action string `json:"action"`
		Notes  string `json:"notes"`
	}
	_ = c.ShouldBindJSON(&req)
	var cust models.Customer
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&cust).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", err.Error())
		return
	}
	if req.Action == "" {
		req.Action = map[bool]string{true: "unverify", false: "verify"}[cust.IsVerified]
	}
	req.Notes = strings.TrimSpace(req.Notes)

	var msg string
	switch req.Action {
	case "verify":
		setCustomerVerification(&cust, custVerified, "Diverifikasi & Disetujui oleh Apoteker Penanggung Jawab (APJ)")
		msg = "Pelanggan berhasil diverifikasi (Legalitas CDOB Aktif)"
	case "unverify":
		setCustomerVerification(&cust, custWaiting, req.Notes)
		msg = "Verifikasi pelanggan berhasil dibatalkan"
	case "reject":
		if req.Notes == "" {
			utils.SendError(c, http.StatusBadRequest, "Alasan penolakan wajib diisi", nil)
			return
		}
		setCustomerVerification(&cust, custRejected, req.Notes)
		msg = "Pelanggan ditolak, alasan dikirim ke aplikasi pelanggan"
	default:
		utils.SendError(c, http.StatusBadRequest, "Aksi verifikasi tidak dikenali", nil)
		return
	}

	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if cust.IsVerified {
			// Dokumen yang masih menunggu ikut disetujui
			if err := tx.Model(&models.DocumentAttachment{}).
				Where("company_id = ? AND entity_type = 'customer' AND entity_id = ? AND approval_status = 'PENDING'", companyID, cust.ID).
				Updates(map[string]interface{}{
					"approval_status": "APPROVED",
					"approval_notes":  "Disetujui bersamaan dengan verifikasi legalitas sarana pelanggan oleh APJ",
					"approved_by":     c.MustGet("user_id").(uuid.UUID),
					"approved_at":     cust.VerifiedAt,
				}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&cust).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengubah status verifikasi", err.Error())
		return
	}
	pushCustomerVerification(&cust)
	utils.SendSuccess(c, msg, cust)
}

// Sales Representatives
func (h *MasterHandler) GetSalesReps(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}
	sortBy := c.DefaultQuery("sort_by", "created_at")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "desc"))

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(city) LIKE ? OR LOWER(phone) LIKE ?",
			searchPattern, searchPattern, searchPattern, searchPattern)
	}

	orderClause := "created_at " + sortDir
	if sortBy == "code" {
		orderClause = "code " + sortDir
	} else if sortBy == "name" {
		orderClause = "name " + sortDir
	} else if sortBy == "city" {
		orderClause = "city " + sortDir
	}

	if v := c.Query("level"); v != "" {
		query = query.Where("level = ?", normSalesLevel(v))
	}
	if c.Query("active") == "1" {
		query = query.Where("is_active = true")
	}
	if s := salesScopeOf(c); s != nil {
		query = query.Where("id IN ?", s.reps)
	}
	var reps []models.SalesRepresentative
	query.Preload("Territory").Order(orderClause).Find(&reps)
	var off []uuid.UUID
	database.DB.Model(&models.User{}).Where("company_id = ? AND is_active = false", companyID).Pluck("id", &off)
	inactive := map[uuid.UUID]bool{}
	for _, id := range off {
		inactive[id] = true
	}
	for i := range reps {
		reps[i].UserInactive = reps[i].UserID != nil && inactive[*reps[i].UserID]
	}
	utils.SendSuccess(c, "Daftar sales", reps)
}

// CreateSalesRep / UpdateSalesRep: lihat sales_incentive_master.go (validasi struktur & riwayat atasan).

func (h *MasterHandler) DeleteSalesRep(c *gin.Context) {
	deleteMasterRecord[models.SalesRepresentative](c, "Sales", salesRepRefs)
}

// Customer Groups
func (h *MasterHandler) GetCustomerGroups(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ?", searchPattern, searchPattern)
	}

	var groups []models.CustomerGroup
	query.Order("name ASC").Find(&groups)
	utils.SendSuccess(c, "Daftar grup pelanggan", groups)
}

func (h *MasterHandler) CreateCustomerGroup(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var group models.CustomerGroup
	if err := c.ShouldBindJSON(&group); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data grup pelanggan tidak valid", err.Error())
		return
	}
	group.Name = strings.TrimSpace(group.Name)
	if group.Name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama grup pelanggan wajib diisi", nil)
		return
	}
	if group.DiscountPercent < 0 || group.DiscountPercent > 100 {
		utils.SendError(c, http.StatusBadRequest, "Potongan (%) harus antara 0 sampai 100", "invalid discount_percent")
		return
	}
	group.CompanyID = companyID
	if isAutoCode(group.Code) {
		group.Code = nextAutoCode(&models.CustomerGroup{}, companyID, "GRP-%02d")
	}
	group.Code = strings.TrimSpace(group.Code)
	if rejectDuplicateCode(c, &models.CustomerGroup{}, companyID, group.Code, uuid.Nil, "grup pelanggan") {
		return
	}
	if err := database.DB.Create(&group).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat grup pelanggan", err.Error())
		return
	}
	utils.SendCreated(c, "Grup pelanggan berhasil dibuat", group)
}

func (h *MasterHandler) UpdateCustomerGroup(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var group models.CustomerGroup
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&group).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Grup pelanggan tidak ditemukan", err.Error())
		return
	}
	origID, origCreated, origCode := group.ID, group.CreatedAt, group.Code
	if err := c.ShouldBindJSON(&group); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data grup pelanggan tidak valid", err.Error())
		return
	}
	if group.DiscountPercent < 0 || group.DiscountPercent > 100 {
		utils.SendError(c, http.StatusBadRequest, "Potongan (%) harus antara 0 sampai 100", "invalid discount_percent")
		return
	}
	group.ID = origID
	group.CompanyID = companyID
	group.CreatedAt = origCreated
	if strings.TrimSpace(group.Code) == "" {
		group.Code = origCode
	}
	group.Code = strings.TrimSpace(group.Code)
	if rejectDuplicateCode(c, &models.CustomerGroup{}, companyID, group.Code, origID, "grup pelanggan") {
		return
	}
	if err := database.DB.Save(&group).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui grup pelanggan", err.Error())
		return
	}
	utils.SendSuccess(c, "Grup pelanggan berhasil diperbarui", group)
}

func (h *MasterHandler) DeleteCustomerGroup(c *gin.Context) {
	deleteMasterRecord[models.CustomerGroup](c, "Grup pelanggan", customerGroupRefs)
}

// Territories
func (h *MasterHandler) GetTerritories(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ?", searchPattern, searchPattern)
	}

	var territories []models.Territory
	query.Order("name ASC").Find(&territories)
	utils.SendSuccess(c, "Daftar wilayah", territories)
}

func (h *MasterHandler) CreateTerritory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var t models.Territory
	if err := c.ShouldBindJSON(&t); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data wilayah tidak valid", err.Error())
		return
	}
	t.CompanyID = companyID
	if !requireName(c, &t.Name, "wilayah") {
		return
	}
	if isAutoCode(t.Code) {
		t.Code = nextAutoCode(&models.Territory{}, companyID, "WIL-%03d")
	}
	t.Code = strings.TrimSpace(t.Code)
	if rejectDuplicateCode(c, &models.Territory{}, companyID, t.Code, uuid.Nil, "wilayah") {
		return
	}
	if err := database.DB.Create(&t).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat wilayah", err.Error())
		return
	}
	utils.SendCreated(c, "Wilayah berhasil dibuat", t)
}

func (h *MasterHandler) UpdateTerritory(c *gin.Context) {
	updateMasterRecord[models.Territory](c, "Wilayah", "wilayah")
}

func (h *MasterHandler) DeleteTerritory(c *gin.Context) {
	deleteMasterRecord[models.Territory](c, "Wilayah", territoryRefs)
}

// Sub Territories
func (h *MasterHandler) GetSubTerritories(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID).Preload("Territory")
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ?", searchPattern, searchPattern)
	}

	var subTerritories []models.SubTerritory
	query.Order("name ASC").Find(&subTerritories)
	utils.SendSuccess(c, "Daftar sub wilayah", subTerritories)
}

func (h *MasterHandler) CreateSubTerritory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var st models.SubTerritory
	if err := c.ShouldBindJSON(&st); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data sub wilayah tidak valid", err.Error())
		return
	}
	st.CompanyID = companyID
	if !requireName(c, &st.Name, "sub wilayah") {
		return
	}
	if isAutoCode(st.Code) {
		st.Code = nextAutoCode(&models.SubTerritory{}, companyID, "SWIL-%03d")
	}
	st.Code = strings.TrimSpace(st.Code)
	if rejectDuplicateCode(c, &models.SubTerritory{}, companyID, st.Code, uuid.Nil, "sub wilayah") {
		return
	}
	if err := database.DB.Create(&st).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sub wilayah", err.Error())
		return
	}
	utils.SendCreated(c, "Sub wilayah berhasil dibuat", st)
}

func (h *MasterHandler) UpdateSubTerritory(c *gin.Context) {
	updateMasterRecord[models.SubTerritory](c, "Sub wilayah", "sub wilayah")
}

func (h *MasterHandler) DeleteSubTerritory(c *gin.Context) {
	deleteMasterRecord[models.SubTerritory](c, "Sub wilayah", nil)
}

// Periodic Discounts
func (h *MasterHandler) GetPeriodicDiscounts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var list []models.PeriodicDiscount
	database.DB.Where("company_id = ?", companyID).Order("priority ASC").Find(&list)
	utils.SendSuccess(c, "Daftar diskon periode", list)
}

func normalizePeriodType(p string) string {
	s := strings.ToUpper(strings.TrimSpace(p))
	s = strings.ReplaceAll(s, " ", "_")
	if s == "" {
		return "HARIAN"
	}
	return s
}

func (h *MasterHandler) CreatePeriodicDiscount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var item models.PeriodicDiscount
	if err := c.ShouldBindJSON(&item); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data diskon tidak valid", err.Error())
		return
	}
	if !rejectBadPeriod(c, item.StartDate, item.EndDate) {
		return
	}
	if item.DiscountPercent < 0 || item.DiscountPercent > 100 {
		utils.SendError(c, http.StatusBadRequest, "Potongan (%) harus antara 0 sampai 100", "invalid discount_percent")
		return
	}
	item.PeriodType = normalizePeriodType(item.PeriodType)
	item.CompanyID = companyID
	if isAutoCode(item.Code) {
		item.Code = nextAutoCode(&models.PeriodicDiscount{}, companyID, "DSK-%03d")
	}
	item.Code = strings.TrimSpace(item.Code)
	if rejectDuplicateCode(c, &models.PeriodicDiscount{}, companyID, item.Code, uuid.Nil, "diskon periode") {
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat diskon", err.Error())
		return
	}
	utils.SendCreated(c, "Diskon periode berhasil dibuat", item)
}

func (h *MasterHandler) UpdatePeriodicDiscount(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var item models.PeriodicDiscount
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), companyID).First(&item).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Diskon periode tidak ditemukan", err.Error())
		return
	}
	origID, origCreated, origCode := item.ID, item.CreatedAt, item.Code
	if err := c.ShouldBindJSON(&item); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data diskon periode tidak valid", err.Error())
		return
	}
	if !rejectBadPeriod(c, item.StartDate, item.EndDate) {
		return
	}
	if item.DiscountPercent < 0 || item.DiscountPercent > 100 {
		utils.SendError(c, http.StatusBadRequest, "Potongan (%) harus antara 0 sampai 100", "invalid discount_percent")
		return
	}
	item.PeriodType = normalizePeriodType(item.PeriodType)
	item.ID = origID
	item.CompanyID = companyID
	item.CreatedAt = origCreated
	if strings.TrimSpace(item.Code) == "" {
		item.Code = origCode
	}
	item.Code = strings.TrimSpace(item.Code)
	if rejectDuplicateCode(c, &models.PeriodicDiscount{}, companyID, item.Code, origID, "diskon periode") {
		return
	}
	if err := database.DB.Save(&item).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memperbarui diskon periode", err.Error())
		return
	}
	utils.SendSuccess(c, "Diskon periode berhasil diperbarui", item)
}

func (h *MasterHandler) DeletePeriodicDiscount(c *gin.Context) {
	deleteMasterRecord[models.PeriodicDiscount](c, "Diskon periode", nil)
}

// Periodic Promotions
func (h *MasterHandler) GetPeriodicPromotions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var list []models.PeriodicPromotion
	database.DB.Where("company_id = ?", companyID).Order("priority ASC").Find(&list)
	utils.SendSuccess(c, "Daftar periode promosi", list)
}

func (h *MasterHandler) CreatePeriodicPromotion(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var item models.PeriodicPromotion
	if err := c.ShouldBindJSON(&item); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data promosi tidak valid", err.Error())
		return
	}
	if !rejectBadPeriod(c, item.StartDate, item.EndDate) {
		return
	}
	item.CompanyID = companyID
	if isAutoCode(item.Code) {
		item.Code = nextAutoCode(&models.PeriodicPromotion{}, companyID, "PRM-%03d")
	}
	item.Code = strings.TrimSpace(item.Code)
	if rejectDuplicateCode(c, &models.PeriodicPromotion{}, companyID, item.Code, uuid.Nil, "promosi") {
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat promosi", err.Error())
		return
	}
	utils.SendCreated(c, "Periode promosi berhasil dibuat", item)
}

func (h *MasterHandler) UpdatePeriodicPromotion(c *gin.Context) {
	updateMasterRecord[models.PeriodicPromotion](c, "Periode promosi", "promosi")
}

func (h *MasterHandler) DeletePeriodicPromotion(c *gin.Context) {
	deleteMasterRecord[models.PeriodicPromotion](c, "Periode promosi", nil)
}

// Tebus Murah Promotions
func (h *MasterHandler) GetTebusMurahPromotions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var list []models.TebusMurahPromotion
	database.DB.Where("company_id = ?", companyID).Preload("Product").Preload("Unit").Order("priority ASC").Find(&list)
	utils.SendSuccess(c, "Daftar periode tebus murah", list)
}

func (h *MasterHandler) CreateTebusMurahPromotion(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var item models.TebusMurahPromotion
	if err := c.ShouldBindJSON(&item); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tebus murah tidak valid", err.Error())
		return
	}
	if !rejectBadPeriod(c, item.StartDate, item.EndDate) {
		return
	}
	item.CompanyID = companyID
	if isAutoCode(item.Code) {
		item.Code = nextAutoCode(&models.TebusMurahPromotion{}, companyID, "TBM-%03d")
	}
	item.Code = strings.TrimSpace(item.Code)
	if rejectDuplicateCode(c, &models.TebusMurahPromotion{}, companyID, item.Code, uuid.Nil, "tebus murah") {
		return
	}
	if err := database.DB.Create(&item).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat tebus murah", err.Error())
		return
	}
	utils.SendCreated(c, "Periode tebus murah berhasil dibuat", item)
}

func (h *MasterHandler) UpdateTebusMurahPromotion(c *gin.Context) {
	updateMasterRecord[models.TebusMurahPromotion](c, "Periode tebus murah", "tebus murah")
}

func (h *MasterHandler) DeleteTebusMurahPromotion(c *gin.Context) {
	deleteMasterRecord[models.TebusMurahPromotion](c, "Periode tebus murah", nil)
}

// Customer Point Settings
func (h *MasterHandler) GetCustomerPointSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var setting models.CustomerPointSetting
	err := database.DB.Where("company_id = ?", companyID).First(&setting).Error
	if err != nil {
		// Provide default values if not exists yet
		setting = models.CustomerPointSetting{
			CompanyID:              companyID,
			PointType:              "TIDAK_MEMAKAI",
			InvoiceMultipleAmount:  100000,
			CollectStartDate:       "2023-01-01",
			CollectEndDate:         "2026-12-31",
			RedeemStartDate:        "2023-01-01",
			RedeemEndDate:          "2026-12-31",
			GeneralCustomerName:    "KASIR",
			NonMemberEarnPoints:    false,
			PrintNoteDefault:       "Point Transaksi : [PNT], Periode penukaran Point dari [TTD] s/d [TTS]. Kumpulkan sebanyak banyaknya dapatkan hadiahnya.",
			PointRedeemValue:       100,
			PointValidityDays:      30,
			ShowClaimButtonInSales: false,
			PrintNoteVoucher:       "Nilai Point Nominal [PNT]. Tukarkan sebagai Voucher belanja, sampai tanggal [TBP]",
			PrintNoteGift:          "Point Transaksi : [PNT], Periode penukaran Point dari [TTD] s/d [TTS], Kumpulkan sebanyak banyaknya dapatkan hadiahnya, Total Point : [TOP]",
		}
		database.DB.Create(&setting)
	}
	utils.SendSuccess(c, "Pengaturan point pelanggan", setting)
}

func (h *MasterHandler) UpdateCustomerPointSettings(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var setting models.CustomerPointSetting
	err := database.DB.Where("company_id = ?", companyID).First(&setting).Error
	if err != nil {
		setting.CompanyID = companyID
	}
	prevType := setting.PointType
	if err := c.ShouldBindJSON(&setting); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pengaturan tidak valid", err.Error())
		return
	}
	if msg := validatePointSetting(&setting, prevType); msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	setting.CompanyID = companyID
	database.DB.Save(&setting)
	utils.SendSuccess(c, "Pengaturan point pelanggan berhasil disimpan", setting)
}

// Banks
func (h *MasterHandler) GetBanks(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ?", searchPattern, searchPattern)
	}

	var banks []models.Bank
	query.Order("name ASC").Find(&banks)
	utils.SendSuccess(c, "Daftar rekening bank", banks)
}

func (h *MasterHandler) CreateBank(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var bank models.Bank
	if err := c.ShouldBindJSON(&bank); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data bank tidak valid", err.Error())
		return
	}
	bank.CompanyID = companyID
	if !requireName(c, &bank.Name, "bank") {
		return
	}
	if isAutoCode(bank.Code) {
		bank.Code = nextAutoCode(&models.Bank{}, companyID, "BNK-%02d")
	}
	bank.Code = strings.TrimSpace(bank.Code)
	if rejectDuplicateCode(c, &models.Bank{}, companyID, bank.Code, uuid.Nil, "bank") {
		return
	}
	if err := database.DB.Create(&bank).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat bank", err.Error())
		return
	}
	utils.SendCreated(c, "Bank berhasil dibuat", bank)
}

func (h *MasterHandler) UpdateBank(c *gin.Context) {
	updateMasterRecord[models.Bank](c, "Bank", "bank")
}

func (h *MasterHandler) DeleteBank(c *gin.Context) {
	deleteMasterRecord[models.Bank](c, "Bank", bankRefs)
}

// Variants
func (h *MasterHandler) GetVariants(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var variants []models.Variant
	query.Order("name ASC").Find(&variants)
	utils.SendSuccess(c, "Daftar varian", variants)
}

func (h *MasterHandler) CreateVariant(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var v models.Variant
	if err := c.ShouldBindJSON(&v); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data varian tidak valid", err.Error())
		return
	}
	v.CompanyID = companyID
	if !requireName(c, &v.Name, "varian") {
		return
	}
	if isAutoCode(v.Code) {
		v.Code = nextAutoCode(&models.Variant{}, companyID, "VAR-%03d")
	}
	v.Code = strings.TrimSpace(v.Code)
	if rejectDuplicateCode(c, &models.Variant{}, companyID, v.Code, uuid.Nil, "varian") {
		return
	}
	if err := database.DB.Create(&v).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat varian", err.Error())
		return
	}
	utils.SendCreated(c, "Varian berhasil dibuat", v)
}

func (h *MasterHandler) UpdateVariant(c *gin.Context) {
	updateMasterRecord[models.Variant](c, "Varian", "varian")
}

func (h *MasterHandler) DeleteVariant(c *gin.Context) {
	deleteMasterRecord[models.Variant](c, "Varian", nil)
}

// E-Money
func (h *MasterHandler) GetEMoneys(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID)
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var emoneys []models.EMoney
	query.Order("name ASC").Find(&emoneys)
	utils.SendSuccess(c, "Daftar e-money", emoneys)
}

func (h *MasterHandler) CreateEMoney(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var em models.EMoney
	if err := c.ShouldBindJSON(&em); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data e-money tidak valid", err.Error())
		return
	}
	em.CompanyID = companyID
	if isAutoCode(em.Code) {
		em.Code = nextAutoCode(&models.EMoney{}, companyID, "EMN-%02d")
	}
	em.Code = strings.TrimSpace(em.Code)
	if rejectDuplicateCode(c, &models.EMoney{}, companyID, em.Code, uuid.Nil, "e-money") {
		return
	}
	if err := database.DB.Create(&em).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat e-money", err.Error())
		return
	}
	utils.SendCreated(c, "E-Money berhasil dibuat", em)
}

func (h *MasterHandler) UpdateEMoney(c *gin.Context) {
	updateMasterRecord[models.EMoney](c, "E-Money", "e-money")
}

func (h *MasterHandler) DeleteEMoney(c *gin.Context) {
	deleteMasterRecord[models.EMoney](c, "E-Money", nil)
}

// Shipping Fees / Ongkir
func (h *MasterHandler) GetShippingFees(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	expedition := c.Query("expedition")
	fromCity := c.Query("from_city")
	toCity := c.Query("to_city")
	sortBy := c.DefaultQuery("sort_by", "expedition")
	sortDir := utils.SortDir(c.DefaultQuery("sort_dir", "asc"))

	query := database.DB.Where("company_id = ?", companyID)
	if expedition != "" {
		query = query.Where("LOWER(expedition) LIKE ?", "%"+strings.ToLower(expedition)+"%")
	}
	if fromCity != "" {
		query = query.Where("LOWER(from_city) LIKE ?", "%"+strings.ToLower(fromCity)+"%")
	}
	if toCity != "" {
		query = query.Where("LOWER(to_city) LIKE ?", "%"+strings.ToLower(toCity)+"%")
	}

	orderClause := "expedition ASC"
	switch sortBy {
	case "from_city":
		orderClause = "from_city " + sortDir
	case "to_city":
		orderClause = "to_city " + sortDir
	default:
		orderClause = "expedition " + sortDir
	}

	var fees []models.ShippingFee
	query.Order(orderClause).Find(&fees)
	utils.SendSuccess(c, "Daftar ongkir", fees)
}

func (h *MasterHandler) CreateShippingFee(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var fee models.ShippingFee
	if err := c.ShouldBindJSON(&fee); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data ongkir tidak valid", err.Error())
		return
	}
	fee.CompanyID = companyID
	if !requireName(c, &fee.Expedition, "ekspedisi") || !requireName(c, &fee.FromCity, "kota asal") || !requireName(c, &fee.ToCity, "kota tujuan") {
		return
	}
	if fee.Cost1 < 0 || fee.Cost2 < 0 || fee.Cost3 < 0 {
		utils.SendError(c, http.StatusBadRequest, "Biaya ongkir tidak boleh negatif", nil)
		return
	}
	if fee.Country == "" {
		fee.Country = "Indonesia"
	}
	if err := database.DB.Create(&fee).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat ongkir", err.Error())
		return
	}
	utils.SendCreated(c, "Ongkir berhasil dibuat", fee)
}

func (h *MasterHandler) UpdateShippingFee(c *gin.Context) {
	updateMasterRecord[models.ShippingFee](c, "Ongkir", "")
}

func (h *MasterHandler) DeleteShippingFee(c *gin.Context) {
	deleteMasterRecord[models.ShippingFee](c, "Ongkir", nil)
}

// Sub Categories
func (h *MasterHandler) GetSubCategories(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	search := c.Query("search")
	if search == "" {
		search = c.Query("q")
	}

	query := database.DB.Where("company_id = ?", companyID).Preload("Category")
	if search != "" {
		searchPattern := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?", searchPattern, searchPattern, searchPattern)
	}

	var subCats []models.SubCategory
	query.Order("name ASC").Find(&subCats)
	utils.SendSuccess(c, "Daftar sub jenis", subCats)
}

func (h *MasterHandler) CreateSubCategory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var subCat models.SubCategory
	if err := c.ShouldBindJSON(&subCat); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data sub jenis tidak valid", err.Error())
		return
	}
	subCat.CompanyID = companyID
	if !requireName(c, &subCat.Name, "sub jenis") {
		return
	}
	if isAutoCode(subCat.Code) {
		subCat.Code = nextAutoCode(&models.SubCategory{}, companyID, "SKAT-%03d")
	}
	subCat.Code = strings.TrimSpace(subCat.Code)
	if rejectDuplicateCode(c, &models.SubCategory{}, companyID, subCat.Code, uuid.Nil, "sub jenis") {
		return
	}
	if err := database.DB.Create(&subCat).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat sub jenis", err.Error())
		return
	}
	utils.SendCreated(c, "Sub jenis berhasil dibuat", subCat)
}

func (h *MasterHandler) UpdateSubCategory(c *gin.Context) {
	updateMasterRecord[models.SubCategory](c, "Sub jenis", "sub jenis")
}

func (h *MasterHandler) DeleteSubCategory(c *gin.Context) {
	deleteMasterRecord[models.SubCategory](c, "Sub jenis", subCategoryRefs)
}

// Payment Methods
func (h *MasterHandler) GetPaymentMethods(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var pms []models.PaymentMethod
	database.DB.Where("company_id = ?", companyID).Preload("Bank").Order("name ASC").Find(&pms)
	utils.SendSuccess(c, "Daftar metode pembayaran", pms)
}

// requireName memangkas spasi dan menolak nama kosong pada master data sederhana.
func requireName(c *gin.Context, name *string, label string) bool {
	*name = strings.TrimSpace(*name)
	if *name == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama "+label+" wajib diisi", nil)
		return false
	}
	return true
}

// rejectBadPeriod menolak periode yang tanggal akhirnya mendahului tanggal mulai (format YYYY-MM-DD).
func rejectBadPeriod(c *gin.Context, start, end string) bool {
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	if start != "" && end != "" && end < start {
		utils.SendError(c, http.StatusBadRequest, "Tanggal akhir tidak boleh sebelum tanggal mulai", nil)
		return false
	}
	return true
}
