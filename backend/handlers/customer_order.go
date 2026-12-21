package handlers

// Marketplace: pelanggan memesan sendiri dari aplikasi HP. Pesanan masuk sebagai SO (type MARKETPLACE, source MOBILE)
// berstatus "Order Baru" di menu Pesanan Marketplace; setelah diproses Admin barulah menjadi faktur di menu Penjualan.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
	"gorm.io/gorm"
)

const (
	spAuto   = "AUTO"   // SP dibuat otomatis oleh sistem dari isi pesanan
	spUpload = "UPLOAD" // SP milik pelanggan yang diunggah (foto / PDF)
)

// CustomerOnlyRoutes membatasi akun pelanggan ke endpoint aplikasi pelanggan; data ERP lain (harga beli, faktur, dll.) tertutup.
// Akun sopir dibatasi ke layar antar barang.
func CustomerOnlyRoutes() gin.HandlerFunc {
	allowed := []string{"/auth/", "/devices/", "/customer-app/", "/documents"}
	exact := map[string]bool{
		"GET /categories": true, "GET /customers": true, "GET /customers/:id": true, "PUT /customers/:id": true,
	}
	driver := map[string]bool{
		"GET /fulfillment/my-deliveries": true, "POST /fulfillment/ship/proof": true, "POST /fulfillment/ship/pickup": true, "POST /fulfillment/ship/cancel": true,
		"POST /fulfillment/ship/location": true,
	}
	return func(c *gin.Context) {
		if isDriverOnly(c) {
			path := strings.TrimPrefix(c.FullPath(), "/api/v1")
			if !driver[c.Request.Method+" "+path] && !strings.HasPrefix(path, "/auth/") && !strings.HasPrefix(path, "/devices/") {
				utils.SendError(c, http.StatusForbidden, "Akun sopir hanya untuk aplikasi HP antar barang", nil)
				c.Abort()
				return
			}
			c.Next()
			return
		}
		if !isUserPelanggan(c) {
			c.Next()
			return
		}
		path := strings.TrimPrefix(c.FullPath(), "/api/v1")
		ok := exact[c.Request.Method+" "+path]
		for _, p := range allowed {
			ok = ok || strings.HasPrefix(path, p)
		}
		if !ok {
			utils.SendError(c, http.StatusForbidden, "Akun pelanggan tidak memiliki akses ini. Perbarui aplikasi bila pesan ini muncul saat memesan.", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

func ownCustomer(c *gin.Context) *models.Customer {
	var cust models.Customer
	if database.DB.Where("company_id = ? AND user_id = ?", c.MustGet("company_id").(uuid.UUID), c.MustGet("user_id").(uuid.UUID)).First(&cust).Error != nil {
		utils.SendError(c, http.StatusForbidden, "Akun ini belum terhubung ke data pelanggan", nil)
		return nil
	}
	return &cust
}

// marketplaceWarehouse: gudang pengirim pesanan aplikasi = Gudang Utama, atau gudang dengan stok terbanyak.
// branchID diisi = hanya gudang cabang itu.
func marketplaceWarehouse(companyID uuid.UUID, branchID *uuid.UUID) *models.Warehouse {
	var w models.Warehouse
	q := database.DB
	if branchID != nil {
		q = q.Where("branch_id = ?", *branchID)
	}
	if q.Where("is_active = true AND branch_id IN (SELECT id FROM branches WHERE company_id = ? AND deleted_at IS NULL)", companyID).
		Order("(name ILIKE 'gudang utama%') DESC, (SELECT COALESCE(SUM(qty), 0) FROM stock_balances sb WHERE sb.warehouse_id = warehouses.id) DESC").
		Limit(1).Take(&w).Error != nil {
		return nil
	}
	return &w
}

type customerProduct struct {
	ID                   uuid.UUID `json:"id"`
	Code                 string    `json:"code"`
	Name                 string    `json:"name"`
	Barcode              string    `json:"barcode"`
	UnitID               uuid.UUID `json:"unit_id"`
	UnitName             string    `json:"unit_name"`
	SellingPrice         float64   `json:"selling_price"`
	Stock                float64   `json:"stock"`
	BrandName            string    `json:"brand_name"`
	CategoryName         string    `json:"category_name"`
	DrugClass            string    `json:"drug_class"`
	ImageURL             string    `json:"image_url"`
	SPType               string    `json:"sp_type" gorm:"-"`                  // REGULER atau golongan yang wajib SP tersendiri
	NeedsRx              bool      `json:"is_prescription_required" gorm:"-"` // pelanggan umum: aturan sama dengan kasir
	RequiresPrescription bool      `json:"-"`
}

// customerProducts: obat yang dijual ke pelanggan aplikasi.
// PBF: golongan khusus hanya tampil bila jenis SP-nya aktif. Pelanggan umum (retail): golongan ketat tidak dijual online.
func customerProducts(companyID, warehouseID uuid.UUID, retail bool, where string, args ...interface{}) ([]customerProduct, error) {
	special := make([]string, 0, len(specialSPClass))
	for k := range specialSPClass {
		special = append(special, k)
	}
	rule := ` AND COALESCE(p.distribution_channel, 'ALL') <> 'APOTEK_ONLY'
			AND (UPPER(COALESCE(p.drug_classification, '')) NOT IN ? OR EXISTS (SELECT 1 FROM sp_types t WHERE t.company_id = ? AND t.deleted_at IS NULL
				AND t.is_active = true AND t.for_sales = true AND UPPER(t.drug_classification) = UPPER(p.drug_classification)))`
	ruleArgs := []interface{}{special, companyID}
	if retail {
		rule = ` AND COALESCE(p.distribution_channel, 'ALL') <> 'PBF_ONLY' AND p.is_sold_in_pharmacy = true AND COALESCE(p.sales_status, 'MASIH_DIJUAL') = 'MASIH_DIJUAL'
			AND UPPER(COALESCE(p.drug_classification, '')) NOT IN ?`
		ruleArgs = []interface{}{strictRxClasses}
	}
	all := append(append([]interface{}{warehouseID, warehouseID, warehouseID, companyID}, ruleArgs...), args...)
	var rows []customerProduct
	err := database.DB.Raw(`SELECT p.id, p.code, p.name, COALESCE(p.barcode, '') AS barcode, p.base_unit_id AS unit_id, COALESCE(u.name, 'Pcs') AS unit_name, p.selling_price,
			GREATEST(0, COALESCE((SELECT SUM(sb.qty - sb.reserved_qty) FROM stock_balances sb WHERE sb.product_id = p.id AND sb.warehouse_id = ?), 0)
			- `+services.HeldStockSQL("p.id", " AND hs.warehouse_id = ?")+` - `+services.BlockedStockSQL("p.id", " AND xb.warehouse_id = ?")+`) AS stock,
			COALESCE(b.name, '') AS brand_name, COALESCE(cat.name, '') AS category_name, UPPER(COALESCE(p.drug_classification, '')) AS drug_class, p.requires_prescription,
			COALESCE((SELECT pi.image_url FROM product_images pi WHERE pi.product_id = p.id AND pi.deleted_at IS NULL ORDER BY pi.order_index LIMIT 1), '') AS image_url
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN categories cat ON cat.id = p.category_id LEFT JOIN brands b ON b.id = p.brand_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active = true AND p.base_unit_id IS NOT NULL AND p.selling_price > 0`+rule+where, all...).Scan(&rows).Error
	for i := range rows {
		rows[i].SPType = "REGULER"
		if retail {
			// sama dengan kasir (mustHaveRx)
			rows[i].NeedsRx = rows[i].RequiresPrescription || kasirBlocked(rows[i].DrugClass)
			continue
		}
		if sp, ok := specialSPClass[rows[i].DrugClass]; ok {
			rows[i].SPType = sp
		}
	}
	return rows, err
}

// GET /customer-app/products?search=&category_id=&branch_id= (branch_id wajib untuk pelanggan umum)
func (h *SalesHandler) CustomerAppProducts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	retail := isApotekCompany(database.DB, companyID)
	wh, whMsg := orderWarehouse(companyID, retail, c.Query("branch_id"))
	if wh == nil {
		utils.SendError(c, http.StatusBadRequest, whMsg, nil)
		return
	}
	where, args := "", []interface{}{}
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		where += " AND (p.name ILIKE ? OR p.code ILIKE ? OR p.barcode = ?)"
		args = append(args, "%"+s+"%", "%"+s+"%", s)
	}
	if id, err := uuid.Parse(c.Query("category_id")); err == nil {
		where += " AND p.category_id = ?"
		args = append(args, id)
	}
	rows, err := customerProducts(companyID, wh.ID, retail, where+" ORDER BY p.name LIMIT 200", args...)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat obat", err.Error())
		return
	}
	if rows == nil {
		rows = []customerProduct{}
	}
	utils.SendSuccess(c, "Katalog obat", rows)
}

type customerOrderReq struct {
	ID       uuid.UUID `json:"id"` // dibuat di HP: kirim ulang karena jaringan putus tidak membuat pesanan ganda
	SPSource string    `json:"sp_source"`
	SPNumber string    `json:"sp_number"`
	SPDate   string    `json:"sp_date"`
	BranchID string    `json:"branch_id"` // pelanggan umum: cabang apotek yang dipilih
	Address  string    `json:"address"`   // pelanggan umum: alamat pengiriman
	Notes    string    `json:"notes"`
	Items    []struct {
		ProductID uuid.UUID `json:"product_id"`
		Qty       float64   `json:"qty"`
	} `json:"items"`
}

// POST /customer-app/orders (multipart: data = JSON, files = scan SP, atau resep untuk pelanggan umum). Harga, gudang, jenis SP & pelanggan ditentukan server.
func (h *SalesHandler) CustomerAppCreateOrder(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	cust := ownCustomer(c)
	if cust == nil {
		return
	}
	bad := func(msg string) { utils.SendError(c, http.StatusBadRequest, msg, nil) }

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 40<<20)
	form, err := c.MultipartForm()
	if err != nil || len(form.Value["data"]) == 0 {
		bad("Data pesanan tidak valid atau berkas terlalu besar (maksimal 40 MB)")
		return
	}
	var req customerOrderReq
	if err := json.Unmarshal([]byte(form.Value["data"][0]), &req); err != nil || req.ID == uuid.Nil || len(req.Items) == 0 {
		bad("Data pesanan tidak valid")
		return
	}
	var existing models.SalesOrder
	if database.DB.Where("id = ? AND customer_id = ?", req.ID, cust.ID).First(&existing).Error == nil {
		utils.SendSuccess(c, "Pesanan sudah terkirim", gin.H{"id": existing.ID, "order_no": existing.OrderNo, "customer_sp_number": existing.CustomerSPNumber})
		return
	}
	if !cust.IsActive {
		bad("Akun usaha Anda sedang nonaktif. Hubungi Admin.")
		return
	}

	req.SPNumber = strings.TrimSpace(req.SPNumber)
	files := form.File["files"]
	spDate := time.Now()
	retail := isApotekCompany(database.DB, companyID)
	if retail {
		// Pelanggan umum tidak memakai SP; berkas yang dikirim adalah resep
		req.SPSource, req.SPNumber = "", ""
		if req.Address = strings.TrimSpace(req.Address); req.Address == "" {
			req.Address = strings.TrimSpace(cust.Address)
		}
		if req.Address == "" {
			bad("Isi alamat pengiriman")
			return
		}
		for _, f := range files {
			if _, ok := utils.UploadExt(f.Filename, utils.SPExts); !ok {
				bad("Berkas resep harus PDF, JPG, atau PNG")
				return
			}
		}
	}
	switch req.SPSource {
	case spUpload:
		if len(files) == 0 || req.SPNumber == "" {
			bad("Unggah Surat Pesanan dan isi nomornya, atau pilih SP otomatis")
			return
		}
		if len([]rune(req.SPNumber)) > 100 {
			bad("Nomor SP terlalu panjang (maksimal 100 karakter)")
			return
		}
		for _, f := range files {
			if _, ok := utils.UploadExt(f.Filename, utils.SPExts); !ok {
				bad("Berkas SP harus PDF, JPG, atau PNG")
				return
			}
		}
		d, err := time.ParseInLocation("2006-01-02", req.SPDate, time.Local)
		if err != nil || d.After(time.Now()) {
			bad("Tanggal SP tidak valid")
			return
		}
		spDate = d
		for _, f := range files {
			switch strings.ToLower(filepath.Ext(f.Filename)) {
			case ".pdf", ".jpg", ".jpeg", ".png":
			default:
				bad("Surat Pesanan harus berupa PDF, JPG atau PNG")
				return
			}
		}
	case spAuto:
		files = nil
	default:
		if !retail {
			bad("Pilih cara melampirkan Surat Pesanan")
			return
		}
	}

	wh, whMsg := orderWarehouse(companyID, retail, req.BranchID)
	if wh == nil {
		bad(whMsg)
		return
	}
	qty := map[uuid.UUID]float64{}
	var ids []uuid.UUID
	for _, it := range req.Items {
		if it.Qty <= 0 {
			bad("Jumlah pesanan harus lebih dari nol")
			return
		}
		if _, ok := qty[it.ProductID]; !ok {
			ids = append(ids, it.ProductID)
		}
		qty[it.ProductID] += it.Qty
	}
	prods, err := customerProducts(companyID, wh.ID, retail, " AND p.id IN ? ORDER BY p.name", ids)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memeriksa obat", err.Error())
		return
	}
	if len(prods) != len(ids) {
		bad("Ada obat yang sudah tidak dijual. Muat ulang katalog lalu perbarui keranjang.")
		return
	}
	spType := prods[0].SPType
	total := 0.0
	rx := "" // obat pertama yang wajib resep
	lines := make([]saleLine, 0, len(prods))
	for _, p := range prods {
		if p.SPType != spType {
			bad("Obat golongan khusus wajib memakai Surat Pesanan tersendiri, tidak dicampur obat lain")
			return
		}
		if qty[p.ID] > p.Stock+qtyEps {
			bad(fmt.Sprintf("Stok %s tinggal %g %s. Kurangi jumlahnya di keranjang.", p.Name, max(p.Stock, 0), p.UnitName))
			return
		}
		if p.NeedsRx && rx == "" {
			rx = p.Name
		}
		total += qty[p.ID] * p.SellingPrice
		lines = append(lines, saleLine{ProductID: p.ID, Qty: qty[p.ID], UnitPrice: p.SellingPrice})
	}
	if spType != "REGULER" && req.SPSource == spAuto {
		bad("Obat " + spType + " wajib memakai SP asli yang ditandatangani Apoteker. Unggah foto atau PDF SP tersebut.")
		return
	}

	if retail {
		if rx != "" && len(files) == 0 {
			bad("Unggah resep dokter: " + rx + " wajib resep")
			return
		}
		if rx == "" {
			files = nil
		} else {
			spType, req.SPSource = docResep, docResep
		}
	}

	var saved []string // berkas yang harus dihapus bila transaksi gagal
	var so models.SalesOrder
	msg := ""
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		soNo, err := services.GenerateDocNumber(tx, companyID, "SO")
		if err != nil {
			return err
		}
		if req.SPSource == spAuto {
			// SPM: urutan sendiri, terpisah dari nomor SP pembelian perusahaan
			if req.SPNumber, err = services.GenerateDocNumber(tx, companyID, "SPM"); err != nil {
				return err
			}
		}
		if msg = checkPBFSale(tx, companyID, cust.ID, lines, spType, req.SPNumber, total, nil); msg != "" {
			return fmt.Errorf("ditolak")
		}
		so = models.SalesOrder{
			CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: &wh.ID, CustomerID: cust.ID, OrderNo: soNo, Date: time.Now(),
			Status: "PENDING", ProcessStatus: "Order Baru", PaymentStatus: "TEMPO", DeliveryMethod: "DIKIRIM",
			Subtotal: total, TotalAmount: total, RemainingAmount: total, Notes: strings.TrimSpace(req.Notes),
			Type: "MARKETPLACE", Source: "MOBILE", MarketplaceStore: "Aplikasi Pelanggan", MarketplaceOrderNo: req.SPNumber,
			CustomerSPNumber: req.SPNumber, CustomerSPDate: &spDate, CustomerSPType: spType, CustomerSPSource: req.SPSource,
			ComputerName: "HP Pelanggan", CreatedBy: userID,
		}
		so.ID = req.ID
		if retail {
			// Eceran: tidak ada tempo, dibayar saat barang diterima
			so.PaymentStatus, so.CustomerSPDate, so.ExpectedDate = "UNPAID", nil, &spDate
			if req.Address != cust.Address {
				if err := tx.Model(&models.Customer{}).Where("id = ?", cust.ID).Update("address", req.Address).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Create(&so).Error; err != nil {
			return err
		}
		for _, p := range prods {
			if err := tx.Create(&models.SalesOrderItem{SalesOrderID: so.ID, ProductID: p.ID, UnitID: p.UnitID, Qty: qty[p.ID],
				UnitPrice: p.SellingPrice, TotalAmount: qty[p.ID] * p.SellingPrice}).Error; err != nil {
				return err
			}
		}

		dir := filepath.Join(".", "uploads", "documents")
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		docType, prefix, label := "SURAT_PESANAN", "SP_", "SP"
		if retail {
			docType, prefix, label = docResep, "RX_", "Resep"
		}
		attach := func(name, stored, mime, notes string, size int64) error {
			now := time.Now()
			return tx.Create(&models.DocumentAttachment{CompanyID: companyID, EntityType: "sales_order", EntityID: so.ID, DocumentType: docType,
				UploadMode: "SINGLE", FileName: stored, OriginalName: name, FilePath: "/uploads/documents/" + stored, FileSize: size, MimeType: mime,
				Notes: notes, UploadedBy: &userID, ApprovalStatus: "APPROVED", ApprovedBy: &userID, ApprovedAt: &now}).Error
		}
		if req.SPSource == spAuto {
			stored := "SP_" + uuid.NewString() + ".pdf"
			path := filepath.Join(dir, stored)
			saved = append(saved, path)
			var company models.Company
			if err := tx.First(&company, "id = ?", companyID).Error; err != nil {
				return err
			}
			if err := writeCustomerSP(path, &company, cust, &so, prods, qty); err != nil {
				return err
			}
			st, err := os.Stat(path)
			if err != nil {
				return err
			}
			return attach(strings.ReplaceAll(req.SPNumber, "/", "-")+".pdf", stored, "application/pdf", "SP dibuat otomatis dari aplikasi pelanggan", st.Size())
		}
		for _, f := range files {
			ext, okExt := utils.UploadExt(f.Filename, utils.SPExts)
			if !okExt {
				return fmt.Errorf("berkas %s harus PDF, JPG, atau PNG", label)
			}
			stored := prefix + uuid.NewString() + ext
			path := filepath.Join(dir, stored)
			saved = append(saved, path)
			if err := c.SaveUploadedFile(f, path); err != nil {
				return err
			}
			mime := map[string]string{".pdf": "application/pdf", ".png": "image/png"}[ext]
			if mime == "" {
				mime = "image/jpeg"
			}
			if err := attach(filepath.Base(f.Filename), stored, mime, label+" diunggah pelanggan dari aplikasi", utils.CompressImageFile(path)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		for _, p := range saved {
			os.Remove(p)
		}
		if msg != "" {
			bad(msg)
			return
		}
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pesanan", err.Error())
		return
	}

	spText := "SP otomatis"
	if req.SPSource == spUpload {
		spText = "SP diunggah"
	} else if retail {
		spText = "tanpa obat keras"
		if rx != "" {
			spText = "ada resep, mohon diperiksa"
		}
		var branch string
		database.DB.Raw("SELECT name FROM branches WHERE id = ?", wh.BranchID).Scan(&branch)
		spText += " • cabang " + branch
	}
	services.Realtime.SendToCompanyWeb(companyID, map[string]string{
		"type": "fulfillment_web", "kind": "marketplace_order", "href": "/ecommerce/orders?focus=" + so.ID.String(), "event": "marketplace_order_new", "level": "info",
		"sale_id": so.ID.String(), "invoice_no": so.OrderNo, "title": "Order Baru Marketplace: " + cust.Name,
		"body": fmt.Sprintf("%s • %d obat • %s • %s. Menunggu diproses Admin.", so.OrderNo, len(prods), formatRp(total), spText),
		"at":   time.Now().Format(time.RFC3339Nano),
	})
	utils.SendCreated(c, "Pesanan terkirim", gin.H{"id": so.ID, "order_no": so.OrderNo, "customer_sp_number": so.CustomerSPNumber})
}

// writeCustomerSP membuat PDF Surat Pesanan dari pelanggan (pemesan) kepada PBF.
func writeCustomerSP(path string, company *models.Company, cust *models.Customer, so *models.SalesOrder, prods []customerProduct, qty map[uuid.UUID]float64) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	dash := func(s string) string {
		if strings.TrimSpace(s) == "" {
			return "-"
		}
		return s
	}
	pdf.SetMargins(18, 15, 18)
	pdf.SetAutoPageBreak(true, 15)
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 14)
	pdf.MultiCell(0, 7, tr(cust.Name), "", "C", false)
	pdf.SetFont("Arial", "", 9)
	var addr []string
	for _, s := range []string{cust.Address, cust.City, cust.Province} {
		if strings.TrimSpace(s) != "" {
			addr = append(addr, s)
		}
	}
	pdf.MultiCell(0, 4.5, tr(dash(strings.Join(addr, ", "))), "", "C", false)
	pdf.MultiCell(0, 4.5, tr("Telp: "+dash(cust.Phone)+"   No. Izin: "+dash(cust.OperationalLicenseNumber)), "B", "C", false)
	pdf.Ln(5)
	pdf.SetFont("Arial", "B", 13)
	pdf.CellFormat(0, 7, "SURAT PESANAN", "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.CellFormat(0, 5, tr("No: "+so.CustomerSPNumber), "", 1, "C", false, 0, "")
	pdf.Ln(4)
	row := func(k, v string) {
		pdf.CellFormat(38, 5.5, k, "", 0, "L", false, 0, "")
		pdf.MultiCell(0, 5.5, tr(": "+dash(v)), "", "L", false)
	}
	pdf.CellFormat(0, 5.5, "Yang bertanda tangan di bawah ini:", "", 1, "L", false, 0, "")
	row("Nama Apoteker", cust.APJName)
	row("No. SIPA", cust.APJSIPANumber)
	pdf.Ln(2)
	pdf.CellFormat(0, 5.5, "Mengajukan pesanan obat kepada:", "", 1, "L", false, 0, "")
	row("Nama PBF", company.Name)
	row("Alamat", company.Address)
	row("Telepon", company.Phone)
	pdf.Ln(3)

	widths := []float64{10, 32, 92, 20, 20}
	head := func() {
		pdf.SetFont("Arial", "B", 9)
		for i, t := range []string{"No", "Kode", "Nama Obat", "Jumlah", "Satuan"} {
			pdf.CellFormat(widths[i], 7, t, "1", 0, "C", false, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Arial", "", 9)
	}
	head()
	fit := func(s string, w float64) string {
		s = tr(s) // satu byte per huruf setelah diterjemahkan
		for len(s) > 0 && pdf.GetStringWidth(s) > w-2 {
			s = s[:len(s)-1]
		}
		return s
	}
	for i, p := range prods {
		nameLines := pdf.SplitLines([]byte(tr(p.Name)), widths[2])
		hgt := 6 * float64(len(nameLines))
		if pdf.GetY()+hgt > 280 {
			pdf.AddPage()
			head()
		}
		x, y := pdf.GetXY()
		pdf.CellFormat(widths[0], hgt, fmt.Sprint(i+1), "1", 0, "C", false, 0, "")
		pdf.CellFormat(widths[1], hgt, fit(p.Code, widths[1]), "1", 0, "L", false, 0, "")
		pdf.MultiCell(widths[2], 6, tr(p.Name), "1", "L", false)
		pdf.SetXY(x+widths[0]+widths[1]+widths[2], y)
		pdf.CellFormat(widths[3], hgt, fmt.Sprintf("%g", qty[p.ID]), "1", 0, "R", false, 0, "")
		pdf.CellFormat(widths[4], hgt, fit(p.UnitName, widths[4]), "1", 1, "L", false, 0, "")
	}
	pdf.Ln(3)
	if so.Notes != "" {
		pdf.MultiCell(0, 5, tr("Catatan: "+so.Notes), "", "L", false)
	}
	if pdf.GetY() > 225 {
		pdf.AddPage()
	}
	pdf.Ln(4)
	pdf.SetFont("Arial", "", 10)
	for _, t := range []string{strings.TrimPrefix(cust.City+", ", ", ") + so.Date.Format("02-01-2006"), "Pemesan,"} {
		pdf.CellFormat(100, 5.5, "", "", 0, "", false, 0, "")
		pdf.CellFormat(0, 5.5, tr(t), "", 1, "C", false, 0, "")
	}
	pdf.Ln(20)
	for _, t := range []string{dash(cust.APJName), "SIPA: " + dash(cust.APJSIPANumber)} {
		pdf.CellFormat(100, 5.5, "", "", 0, "", false, 0, "")
		pdf.CellFormat(0, 5.5, tr(t), "", 1, "C", false, 0, "")
	}
	pdf.Ln(6)
	pdf.SetFont("Arial", "I", 8)
	pdf.MultiCell(0, 4, tr(fmt.Sprintf("Dibuat otomatis dari aplikasi pelanggan pada %s untuk pesanan %s.", so.Date.Format("02-01-2006 15:04"), so.OrderNo)), "", "L", false)
	return pdf.OutputFileAndClose(path)
}

// fillOrderStage: tahap pesanan untuk web & aplikasi pelanggan, dihitung dari SO dan fakturnya.
func fillOrderStage(so *models.SalesOrder) {
	o := salesAppOrder{Status: so.Status, ReceivedDate: so.ReceivedDate}
	if so.Sale != nil {
		o.InvoiceNo, o.FulfillmentStatus, o.SaleStatus = so.Sale.InvoiceNo, so.Sale.FulfillmentStatus, so.Sale.Status
	} else if so.Status == "DIKIRIM" || so.Status == "SELESAI" {
		o.SaleStatus = so.Status
	}
	salesAppStage(&o)
	so.Stage, so.StageLabel = o.Stage, o.StageLabel
	switch o.Stage {
	case "SO_MASUK":
		so.StageLabel = "Order Baru"
	case "DIPROSES":
		so.StageLabel = "Diproses"
	case "SELESAI":
		so.StageLabel = "Selesai"
	}
}

func customerOrderJSON(so *models.SalesOrder) gin.H {
	fillOrderStage(so)
	items := make([]gin.H, 0, len(so.Items))
	for _, it := range so.Items {
		m := gin.H{"id": it.ID, "product_id": it.ProductID, "qty": it.Qty, "unit_price": it.UnitPrice, "line_total": it.TotalAmount}
		if it.Product != nil {
			m["product_code"], m["product_name"] = it.Product.Code, it.Product.Name
		}
		if it.Unit != nil {
			m["unit_name"] = it.Unit.Name
		}
		items = append(items, m)
	}
	out := gin.H{"id": so.ID, "order_no": so.OrderNo, "date": so.Date, "customer_id": so.CustomerID, "status": so.Status,
		"stage": so.Stage, "process_status": so.StageLabel, "total_amount": so.TotalAmount, "payment_status": so.PaymentStatus,
		"source": so.Source, "customer_sp_number": so.CustomerSPNumber, "customer_sp_date": so.CustomerSPDate,
		"customer_sp_type": so.CustomerSPType, "customer_sp_source": so.CustomerSPSource, "delivery_order_no": so.DeliveryOrderNo,
		"delivery_courier": so.DeliveryCourier, "delivery_tracking_no": so.DeliveryTrackingNo, "shipping_date": so.WarehouseShippedAt,
		"received_date": so.ReceivedDate, "received_by": so.ReceivedBy, "notes": so.Notes, "reject_reason": so.RejectReason, "items": items}
	if so.Warehouse != nil && so.Warehouse.Branch != nil {
		out["branch_name"] = so.Warehouse.Branch.Name
	}
	if so.Sale != nil {
		out["invoice_no"], out["total_amount"] = so.Sale.InvoiceNo, so.Sale.TotalAmount
	}
	return out
}

// GET /customer-app/orders
func (h *SalesHandler) CustomerAppOrders(c *gin.Context) {
	cust := ownCustomer(c)
	if cust == nil {
		return
	}
	var sos []models.SalesOrder
	if err := database.DB.Where("customer_id = ?", cust.ID).Preload("Sale").Preload("Warehouse.Branch").Preload("Items.Product").Preload("Items.Unit").
		Order("created_at DESC").Limit(200).Find(&sos).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat pesanan", err.Error())
		return
	}
	out := make([]gin.H, 0, len(sos))
	for i := range sos {
		out = append(out, customerOrderJSON(&sos[i]))
	}
	utils.SendSuccess(c, "Pesanan saya", out)
}

func ownOrder(c *gin.Context) *models.SalesOrder {
	cust := ownCustomer(c)
	if cust == nil {
		return nil
	}
	var so models.SalesOrder
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || database.DB.Where("id = ? AND customer_id = ?", id, cust.ID).Preload("Sale").Preload("Warehouse.Branch").Preload("Items.Product").Preload("Items.Unit").First(&so).Error != nil {
		utils.SendError(c, http.StatusNotFound, "Pesanan tidak ditemukan", nil)
		return nil
	}
	return &so
}

// GET /customer-app/orders/:id — termasuk berkas Surat Pesanan atau resep.
func (h *SalesHandler) CustomerAppOrderDetail(c *gin.Context) {
	so := ownOrder(c)
	if so == nil {
		return
	}
	var docs []models.DocumentAttachment
	database.DB.Where("entity_type = 'sales_order' AND entity_id = ? AND document_type IN ('SURAT_PESANAN', 'RESEP')", so.ID).Order("created_at").Find(&docs)
	files := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		files = append(files, gin.H{"id": d.ID, "name": d.OriginalName, "path": d.FilePath})
	}
	out := customerOrderJSON(so)
	out["sp_files"] = files
	utils.SendSuccess(c, "Detail pesanan", out)
}

// POST /customer-app/orders/:id/receive {received_by, notes}
func (h *SalesHandler) CustomerAppReceiveOrder(c *gin.Context) {
	so := ownOrder(c)
	if so == nil {
		return
	}
	if so.Status != "DIKIRIM" {
		utils.SendError(c, http.StatusBadRequest, "Pesanan belum dikirim atau sudah selesai", nil)
		return
	}
	h.ReceiveSalesOrder(c)
}

// POST /sales/orders/:id/reject {reason} — Admin menolak Order Baru; alasannya dikirim ke pelanggan.
func (h *SalesHandler) RejectSalesOrder(c *gin.Context) {
	if isUserGudang(c) || isUserSales(c) {
		utils.SendError(c, http.StatusForbidden, "Pesanan hanya bisa ditolak Admin", nil)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	req.Reason = strings.TrimSpace(req.Reason)
	if req.Reason == "" || len([]rune(req.Reason)) > 255 {
		utils.SendError(c, http.StatusBadRequest, "Alasan penolakan wajib diisi (maksimal 255 karakter)", nil)
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID pesanan tidak valid", nil)
		return
	}
	// Syarat di WHERE: pesanan yang baru saja diproses Admin lain tidak ikut tertolak
	res := database.DB.Model(&models.SalesOrder{}).
		Where("id = ? AND company_id = ? AND type = 'MARKETPLACE' AND status = 'PENDING' AND sale_invoice_id IS NULL AND paid_amount = 0", id, c.MustGet("company_id").(uuid.UUID)).
		Updates(map[string]interface{}{"status": "CANCELLED", "process_status": "Ditolak Admin", "reject_reason": req.Reason, "remaining_amount": 0, "updated_by": c.MustGet("user_id").(uuid.UUID)})
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menolak pesanan", res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusBadRequest, "Hanya Order Baru marketplace tanpa pembayaran yang bisa ditolak", nil)
		return
	}
	pushCustomerOrder(id, "ditolak", req.Reason)
	utils.SendSuccess(c, "Pesanan ditolak, alasan dikirim ke aplikasi pelanggan", nil)
}

// pushCustomerOrder: kabar perubahan pesanan marketplace ke HP pelanggan. Pesanan dari jalur lain diabaikan.
func pushCustomerOrder(orderID uuid.UUID, what, detail string) {
	var so models.SalesOrder
	if database.DB.Preload("Customer").Where("id = ? AND type = 'MARKETPLACE'", orderID).First(&so).Error != nil || so.Customer == nil {
		return
	}
	event := "customer_order"
	if what == "ditolak" {
		event = "customer_order_rejected"
	}
	pushCustomerApp(so.Customer, event, "Pesanan "+so.OrderNo+" "+what, detail)
}
