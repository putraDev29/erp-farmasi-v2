package handlers

// Menu Pengiriman PBF: Siap Kirim → Kirim → konfirmasi diterima = Selesai. Foto bukti boleh ditambahkan, tidak wajib.
//   DIAMBIL   : pelanggan ambil sendiri, isi nama pengambil saat itu juga → langsung Selesai
//   SOPIR     : sopir scan label box di gudang (Ambil Barang) → upload foto surat jalan bertanda tangan → Selesai.
//               Bila tidak ada sopir, petugas Gudang / Picker boleh jadi pengantar (langkahnya sama).
//   SALES     : dibawa langsung oleh sales, sales tekan Sudah Diterima + nama penerima di aplikasi Sales → Selesai
//   EKSPEDISI : beberapa pelanggan dalam satu kiriman, Admin isi satu nomor resi → semua Selesai
// Setiap pelanggan tetap punya surat jalan sendiri. Stok & jurnal sudah dibukukan saat lulus cek.

import (
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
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
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	dlvPickup = "DIAMBIL"
	dlvDriver = "SOPIR"
	dlvCargo  = "EKSPEDISI"
	dlvSales  = "SALES"

	proofMaxFiles = 5
	proofMaxSize  = 10 << 20
)

const driverRoleSQL = "(UPPER(r.name) LIKE '%SOPIR%' OR UPPER(r.name) LIKE '%SUPIR%' OR UPPER(r.name) LIKE '%DRIVER%')"

// carrierRoleSQL: pengantar "Dikirim ke Pelanggan": sopir, atau petugas Gudang / Picker sebagai pengganti.
const carrierRoleSQL = "(" + driverRoleSQL + " OR UPPER(r.name) LIKE '%GUDANG%' OR UPPER(r.name) LIKE '%PICKER%')"

// salesRoleSQL: sama dengan isUserSales (role mengandung SALES, bukan Admin).
const salesRoleSQL = "(UPPER(r.name) LIKE '%SALES%' AND UPPER(r.name) NOT LIKE '%ADMIN%')"

func isDriverRole(name string) bool {
	u := strings.ToUpper(name)
	return strings.Contains(u, "SOPIR") || strings.Contains(u, "SUPIR") || strings.Contains(u, "DRIVER")
}

// isDriverOnly: akun yang seluruh role-nya sopir (hanya boleh memakai layar antar barang di HP).
func isDriverOnly(c *gin.Context) bool {
	roles := getUserRoles(c)
	for _, r := range roles {
		if !isDriverRole(r) {
			return false
		}
	}
	return len(roles) > 0
}

func ffDeliveryTypeLabel(t string) string {
	switch t {
	case dlvPickup:
		return "Diambil Pelanggan"
	case dlvDriver:
		return "Dikirim ke Pelanggan"
	case dlvSales:
		return "Dibawa Sales"
	case dlvCargo:
		return "Dikirim ke Ekspedisi"
	case "APOTEK": // jenis kirim lama
		return "Kirim ke Apotek"
	case "RS":
		return "Kirim ke RS"
	}
	return t
}

// saleNeedsProof: nota sedang dikirim lewat menu Pengiriman; selesai hanya dengan foto bukti.
func saleNeedsProof(saleID uuid.UUID) bool {
	var n int64
	database.DB.Raw(`SELECT COUNT(*) FROM sales s JOIN sales_deliveries sd ON sd.delivery_no = s.delivery_order_no AND sd.company_id = s.company_id
		WHERE s.id = ? AND s.status = 'DIKIRIM' AND sd.deleted_at IS NULL AND sd.delivery_type <> ''`, saleID).Scan(&n)
	return n > 0
}

// deliveryForm membaca JSON biasa, atau multipart (field "data" berisi JSON + "files" berisi foto).
func deliveryForm(c *gin.Context, req interface{}) ([]*multipart.FileHeader, string) {
	if !strings.HasPrefix(c.ContentType(), "multipart/") {
		if c.ShouldBindJSON(req) != nil {
			return nil, "Data tidak valid"
		}
		return nil, ""
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, proofMaxFiles*proofMaxSize+1<<20)
	form, err := c.MultipartForm()
	if err != nil {
		return nil, "Foto tidak terbaca atau terlalu besar"
	}
	if len(form.Value["data"]) == 0 || json.Unmarshal([]byte(form.Value["data"][0]), req) != nil {
		return nil, "Data tidak valid"
	}
	return form.File["files"], ""
}

// saveProofFiles menyimpan foto bukti; jenis berkas dilihat dari isinya, bukan dari namanya.
func saveProofFiles(files []*multipart.FileHeader) (urls []string, msg string) {
	if len(files) == 0 {
		return nil, "Foto bukti wajib diupload"
	}
	if len(files) > proofMaxFiles {
		return nil, fmt.Sprintf("Maksimal %d foto", proofMaxFiles)
	}
	dir := filepath.Join(".", "uploads", "documents")
	if os.MkdirAll(dir, 0o755) != nil {
		return nil, "Folder penyimpanan tidak bisa dibuat"
	}
	fail := func(m string) ([]string, string) {
		removeProofFiles(urls)
		return nil, m
	}
	for _, fh := range files {
		if fh.Size > proofMaxSize {
			return fail("Ukuran foto maksimal 10 MB")
		}
		f, err := fh.Open()
		if err != nil {
			return fail("Foto tidak terbaca")
		}
		raw, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return fail("Foto tidak terbaca")
		}
		ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "application/pdf": ".pdf"}[http.DetectContentType(raw)]
		if ext == "" {
			return fail("Berkas harus foto (JPG / PNG) atau PDF")
		}
		if ext == ".jpg" || ext == ".png" {
			// Foto HP bisa beberapa MB: kecilkan sebelum disimpan
			if small, ok := utils.CompressImageBytes(raw); ok && len(small) < len(raw) {
				raw = small
			}
		}
		name := "BUKTI_" + uuid.NewString() + ext
		if os.WriteFile(filepath.Join(dir, name), raw, 0o644) != nil {
			return fail("Foto gagal disimpan")
		}
		urls = append(urls, "/uploads/documents/"+name)
	}
	return urls, ""
}

// removeProofFiles hanya untuk foto yang baru ditulis tetapi transaksinya batal.
func removeProofFiles(urls []string) {
	for _, u := range urls {
		os.Remove(filepath.Join(".", filepath.FromSlash(u)))
	}
}

func firstURL(urls []string) string {
	if len(urls) == 0 {
		return ""
	}
	return urls[0]
}

func truncRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// carrierName: nama akun aktif yang memenuhi role pembawa; kosong = tidak boleh dipilih.
func carrierName(companyID, userID uuid.UUID, roleSQL string) string {
	var name string
	database.DB.Raw(`SELECT COALESCE(NULLIF(u.full_name, ''), u.username) FROM users u JOIN user_roles ur ON ur.user_id = u.id
		JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE u.id = ? AND u.company_id = ? AND u.is_active = true AND u.deleted_at IS NULL AND `+roleSQL+" LIMIT 1", userID, companyID).Scan(&name)
	return truncRunes(name, 100)
}

// GET /fulfillment/drivers[?type=SALES] — akun pengantar (atau sales) aktif untuk dipilih saat Kirim.
// backup = bukan sopir (petugas Gudang / Picker).
func (h *SalesHandler) GetDeliveryDrivers(c *gin.Context) {
	rows := []struct {
		ID     uuid.UUID `json:"id"`
		Name   string    `json:"name"`
		Backup bool      `json:"backup"`
	}{}
	roleSQL, backupSQL := carrierRoleSQL, "NOT BOOL_OR("+driverRoleSQL+")"
	if strings.EqualFold(c.Query("type"), dlvSales) {
		roleSQL, backupSQL = salesRoleSQL, "FALSE"
	}
	database.DB.Raw(`SELECT u.id, COALESCE(NULLIF(u.full_name, ''), u.username) AS name, `+backupSQL+` AS backup FROM users u
		JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
		WHERE u.deleted_at IS NULL AND u.is_active = true AND u.company_id = ? AND `+roleSQL+` GROUP BY u.id ORDER BY backup, name`,
		c.MustGet("company_id").(uuid.UUID)).Scan(&rows)
	utils.SendSuccess(c, "Daftar pembawa barang", rows)
}

type ffShipRow struct {
	ID                 uuid.UUID  `json:"id"`
	InvoiceNo          string     `json:"invoice_no"`
	Date               time.Time  `json:"date"`
	CustomerID         uuid.UUID  `json:"customer_id"`
	CustomerName       string     `json:"customer_name"`
	CustomerAddress    string     `json:"customer_address"`
	CustomerPhone      string     `json:"customer_phone"`
	CustomerLat        *float64   `json:"customer_lat"`
	CustomerLng        *float64   `json:"customer_lng"`
	Status             string     `json:"status"`
	TotalAmount        float64    `json:"total_amount"`
	ItemCount          int        `json:"item_count"`
	TotalWeight        float64    `json:"total_weight"` // gram
	WeightMissing      int        `json:"weight_missing"`
	ActualWeight       float64    `json:"actual_weight"` // hasil timbang satu surat jalan (gram)
	IsPrinted          bool       `json:"is_printed"`
	ShipGroupID        *uuid.UUID `json:"ship_group_id"`
	GroupNo            string     `json:"group_no"`
	GroupWaiting       int        `json:"group_waiting"` // nota gabungan lain yang belum siap kirim
	PickedUpAt         *time.Time `json:"picked_up_at"`
	DeliveryStartAt    *time.Time `json:"delivery_start_at"`
	DeliveryEndAt      *time.Time `json:"delivery_end_at"`
	SalesUserID        *uuid.UUID `json:"sales_user_id"` // akun HP sales pada nota (pilihan awal "Dibawa Sales")
	DeliveryType       string     `json:"delivery_type"`
	DeliveryMethod     string     `json:"delivery_method"`
	DeliveryCourier    string     `json:"delivery_courier"`
	DeliveryOrderNo    string     `json:"delivery_order_no"`
	ManifestNo         string     `json:"manifest_no"`
	TrackingNo         string     `json:"tracking_no"`
	ProofURLs          string     `gorm:"column:proof_urls" json:"proof_urls"` // satu alamat berkas per baris
	WarehouseShippedAt *time.Time `json:"warehouse_shipped_at"`
	ShippedByName      string     `json:"shipped_by_name"`
	ReceivedDate       *time.Time `json:"received_date"`
	ReceivedBy         string     `json:"received_by"`
}

func shipRows(companyID uuid.UUID, tab string) *gorm.DB {
	q := database.DB.Table("sales s").
		Joins("LEFT JOIN customers cu ON cu.id = s.customer_id").
		Joins("LEFT JOIN ship_groups g ON g.id = s.ship_group_id").
		Joins("LEFT JOIN users us ON us.id = s.warehouse_shipped_by").
		Joins("LEFT JOIN sales_representatives sr ON sr.id = s.sales_rep_id AND sr.deleted_at IS NULL").
		Joins("LEFT JOIN sales_deliveries sd ON sd.delivery_no = s.delivery_order_no AND sd.company_id = s.company_id AND sd.deleted_at IS NULL").
		Where("s.company_id = ? AND s.deleted_at IS NULL AND COALESCE(s.fulfillment_status, '') <> ''", companyID)
	// Pelanggan bisa menekan "Diterima" di aplikasinya lebih dulu: nota tetap tampil sampai pembawa / Admin mengonfirmasi.
	const noProof = "COALESCE(sd.delivery_type IN ('SOPIR', 'SALES', 'EKSPEDISI') AND sd.proof_at IS NULL, false)"
	switch tab {
	case "shipping":
		q = q.Where("(s.status = 'DIKIRIM' OR (s.status = 'SELESAI' AND " + noProof + "))")
	case "done":
		q = q.Where("s.status IN ('SELESAI', 'DITERIMA') AND NOT " + noProof + " AND COALESCE(s.received_date, s.updated_at) > NOW() - INTERVAL '30 days'")
	case "today": // HP sopir: yang masih berjalan + yang selesai hari ini
		q = q.Where("((s.status = 'DIKIRIM' OR (s.status = 'SELESAI' AND " + noProof + ")) OR (s.status IN ('SELESAI', 'DITERIMA') AND sd.proof_at >= CURRENT_DATE))")
	default:
		q = q.Where("s.fulfillment_status = 'SIAP_KIRIM' AND s.status NOT IN ('DIKIRIM', 'SELESAI', 'DITERIMA', 'CANCELLED')")
	}
	return q.Select(`s.id, s.invoice_no, s.date, s.customer_id, COALESCE(cu.name, '') AS customer_name, COALESCE(cu.address, '') AS customer_address,
			COALESCE(cu.phone, '') AS customer_phone, cu.latitude AS customer_lat, cu.longitude AS customer_lng, s.status, s.total_amount, s.is_printed, COALESCE(sd.actual_weight, 0) AS actual_weight, ` + saleWeightSQL + `,
			(SELECT COUNT(*) FROM sale_items si WHERE si.sale_id = s.id AND si.deleted_at IS NULL) AS item_count,
			(SELECT COUNT(*) FROM sales o WHERE s.ship_group_id IS NOT NULL AND o.ship_group_id = s.ship_group_id AND o.deleted_at IS NULL
				AND COALESCE(o.fulfillment_status, '') <> 'SIAP_KIRIM' AND o.status NOT IN ` + saleSentOrCancelled + `) AS group_waiting,
			s.ship_group_id, COALESCE(g.group_no, '') AS group_no, COALESCE(s.delivery_type, '') AS delivery_type, sr.user_id AS sales_user_id,
			COALESCE(s.delivery_method, '') AS delivery_method, COALESCE(s.delivery_courier, '') AS delivery_courier,
			COALESCE(s.delivery_order_no, '') AS delivery_order_no, COALESCE(sd.manifest_no, '') AS manifest_no, COALESCE(sd.tracking_no, '') AS tracking_no,
			COALESCE(sd.proof_urls, '') AS proof_urls, sd.picked_up_at, s.warehouse_shipped_at, ` + deliveryTimeSQL + `,
			COALESCE(NULLIF(us.full_name, ''), us.username, '') AS shipped_by_name, s.received_date, COALESCE(s.received_by, '') AS received_by`)
}

// deliveryTimeSQL: waktu pengiriman, mulai beda per cara kirim (alias s = sales, sd = sales_deliveries).
//   SOPIR     : mulai saat sopir scan Ambil Barang, selesai saat foto bukti diupload
//   SALES     : mulai saat diserahkan ke sales (Kirim), selesai saat sales konfirmasi diterima
//   EKSPEDISI : mulai saat diserahkan ke ekspedisi (Kirim), selesai saat resi diisi
//   DIAMBIL   : mulai = selesai, saat diserahkan ke pengambil
//   nota lama : mulai saat ditandai Dikirim, selesai saat dikonfirmasi diterima
//
// SOPIR yang diselesaikan Admin tanpa scan Ambil Barang memakai jam Kirim. Konfirmasi pelanggan dari aplikasinya
// belum mengakhiri waktu: tiap cara kirim selesai pada langkahnya sendiri (proof_at).
const deliveryTimeSQL = `CASE WHEN s.delivery_type = 'SOPIR' AND sd.proof_at IS NULL THEN sd.picked_up_at
		WHEN s.delivery_type = 'SOPIR' THEN COALESCE(sd.picked_up_at, s.warehouse_shipped_at) ELSE s.warehouse_shipped_at END AS delivery_start_at,
	CASE WHEN s.delivery_type = 'DIAMBIL' THEN s.warehouse_shipped_at WHEN s.delivery_type IN ('SOPIR', 'SALES', 'EKSPEDISI') THEN sd.proof_at
		ELSE s.received_date END AS delivery_end_at`

// fillSaleTimes mengisi waktu kirim (per cara kirim) dan jam checker menyerahkan nota ke Pengiriman.
func fillSaleTimes(sales []models.Sale) {
	byID := map[uuid.UUID]int{}
	ids := make([]uuid.UUID, 0, len(sales))
	for i := range sales {
		if sales[i].DeliveryOrderNo != "" || sales[i].FulfillmentStatus == ffReady {
			byID[sales[i].ID] = i
			ids = append(ids, sales[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	var times []struct {
		ID              uuid.UUID
		DeliveryStartAt *time.Time
		DeliveryEndAt   *time.Time
		CheckerSentAt   *time.Time
	}
	// Nota sebelum ada scan serah (HANDOVER): masuk Pengiriman saat faktur tercetak, atau saat lulus cek
	database.DB.Raw("SELECT s.id, "+deliveryTimeSQL+`,
			CASE WHEN s.fulfillment_status = 'SIAP_KIRIM' THEN COALESCE(l.handover_at, l.printed_at, s.checked_at) END AS checker_sent_at
		FROM sales s
		LEFT JOIN sales_deliveries sd ON sd.company_id = s.company_id AND sd.delivery_no = s.delivery_order_no AND s.delivery_order_no <> '' AND sd.deleted_at IS NULL
		LEFT JOIN LATERAL (SELECT MAX(created_at) FILTER (WHERE action = 'HANDOVER') AS handover_at,
				MAX(created_at) FILTER (WHERE action = 'PRINTED') AS printed_at
			FROM fulfillment_logs WHERE sale_id = s.id AND deleted_at IS NULL) l ON true
		WHERE s.id IN ?`, ids).Scan(&times)
	for _, t := range times {
		s := &sales[byID[t.ID]]
		s.CheckerSentAt = t.CheckerSentAt
		if s.DeliveryOrderNo != "" {
			s.DeliveryStartAt, s.DeliveryEndAt = t.DeliveryStartAt, t.DeliveryEndAt
		}
	}
}

func sendShipRows(c *gin.Context, q *gorm.DB, tab string) {
	rows := []ffShipRow{}
	order := "COALESCE(g.group_no, s.invoice_no), s.created_at"
	switch tab {
	case "done":
		order = "s.received_date DESC NULLS LAST, s.invoice_no"
	case "shipping", "today":
		order = "sd.proof_at IS NOT NULL, s.warehouse_shipped_at, s.delivery_order_no, s.invoice_no"
	}
	if err := q.Order(order).Scan(&rows).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil daftar pengiriman", err.Error())
		return
	}
	utils.SendSuccess(c, "Daftar pengiriman", rows)
}

// GET /fulfillment/shipping?tab=ready|shipping|done — daftar menu Pengiriman.
func (h *SalesHandler) GetShippingList(c *gin.Context) {
	tab := c.DefaultQuery("tab", "ready")
	q := shipRows(c.MustGet("company_id").(uuid.UUID), tab).Scopes(branchScope(c, "s.branch_id"))
	if sc := salesScopeOf(c); sc != nil {
		q = q.Where(sc.sale("s"))
	}
	sendShipRows(c, q, tab)
}

// GET /fulfillment/my-deliveries?tab=shipping|done — antaran milik sopir yang login.
func (h *SalesHandler) GetMyDeliveries(c *gin.Context) {
	tab := "shipping"
	if t := c.Query("tab"); t == "done" || t == "today" {
		tab = t
	}
	sendShipRows(c, shipRows(c.MustGet("company_id").(uuid.UUID), tab).Where("sd.driver_id = ?", c.MustGet("user_id").(uuid.UUID)), tab)
}

// finishDeliveredSale: foto bukti sudah ada → nota & SO Selesai.
func finishDeliveredSale(tx *gorm.DB, s *models.Sale, receivedBy, proofURL string, at time.Time) error {
	upd := map[string]interface{}{"status": "SELESAI", "received_proof_url": proofURL}
	if s.ReceivedDate == nil { // bisa sudah dikonfirmasi pelanggan dari aplikasinya
		upd["received_date"], upd["received_by"] = at, receivedBy
	}
	if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Updates(upd).Error; err != nil {
		return err
	}
	if s.SalesOrderID == nil {
		return nil
	}
	so := map[string]interface{}{"process_status": "Selesai (Surat Jalan " + s.DeliveryOrderNo + ")"}
	for k, v := range upd {
		so[k] = v
	}
	return tx.Model(&models.SalesOrder{}).Where("id = ?", *s.SalesOrderID).Updates(so).Error
}

func deliveryAudit(c *gin.Context, tx *gorm.DB, s *models.Sale, action, desc string) error {
	return tx.Create(&models.AuditLog{
		CompanyID: s.CompanyID, UserID: c.MustGet("user_id").(uuid.UUID), Category: "TRANSAKSI", Action: action, Entity: "PENJUALAN",
		EntityID: s.ID.String(), DocNo: s.InvoiceNo, Status: "Sukses", IPAddress: c.ClientIP(), CreatedAt: time.Now(), Description: desc,
	}).Error
}

// POST /fulfillment/ship {sale_ids, delivery_type, driver_id, courier, received_by, notes, scanned_invoices}
// Satu surat jalan per pelanggan. EKSPEDISI: semua pelanggan jadi satu kiriman gabungan. DIAMBIL: multipart + foto bukti.
func (h *SalesHandler) ShipFulfillment(c *gin.Context) {
	bad := func(msg string) { utils.SendError(c, http.StatusBadRequest, msg, nil) }
	if !isFulfillmentAdmin(c) && !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Pengiriman ditandai oleh Admin / Gudang", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		SaleIDs         []uuid.UUID `json:"sale_ids"`
		DeliveryType    string      `json:"delivery_type"`
		DriverID        *uuid.UUID  `json:"driver_id"`
		Courier         string      `json:"courier"`     // nama ekspedisi, atau nama sopir / sales yang tidak punya akun
		ReceivedBy      string      `json:"received_by"` // nama pengambil (DIAMBIL)
		Notes           string      `json:"notes"`
		ScannedInvoices []string    `json:"scanned_invoices"` // barcode faktur fisik, wajib semua
		Weights         []struct {  // hasil timbang per pelanggan (satu surat jalan), boleh kosong
			CustomerID uuid.UUID `json:"customer_id"`
			Kg         *float64  `json:"kg"`
		} `json:"weights"`
	}
	files, msg := deliveryForm(c, &req)
	if msg != "" {
		bad(msg)
		return
	}
	var ids []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for _, id := range req.SaleIDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		bad("Pilih nota yang dikirim")
		return
	}
	dt := strings.ToUpper(strings.TrimSpace(req.DeliveryType))
	courier, receivedBy, notes := strings.TrimSpace(req.Courier), strings.TrimSpace(req.ReceivedBy), strings.TrimSpace(req.Notes)
	switch dt {
	case dlvPickup:
		if receivedBy == "" {
			bad("Isi nama pengambil barang")
			return
		}
		courier, req.DriverID = "Diambil langsung", nil
	case dlvDriver, dlvSales:
		roleSQL, who := carrierRoleSQL, "pengantar"
		if dt == dlvSales {
			roleSQL, who = salesRoleSQL, "sales"
		}
		if req.DriverID != nil {
			courier = carrierName(companyID, *req.DriverID, roleSQL)
		}
		if courier == "" {
			bad("Pilih " + who)
			return
		}
	case dlvCargo:
		if courier == "" {
			bad("Isi nama ekspedisi")
			return
		}
		req.DriverID = nil
	default:
		bad("Pilih cara kirim: Ekspedisi / Kirim ke Pelanggan / Dibawa Sales / Diambil Pelanggan. Muat ulang halaman bila pilihannya berbeda.")
		return
	}
	if len([]rune(courier)) > 100 || len([]rune(receivedBy)) > 100 {
		bad("Nama maksimal 100 karakter")
		return
	}

	weighed := map[uuid.UUID]float64{}
	for _, w := range req.Weights {
		g, msg := actualWeightGram(w.Kg)
		if msg != "" {
			bad(msg)
			return
		}
		weighed[w.CustomerID] = g
	}

	tx := database.DB.Begin()
	defer tx.Rollback() // tidak berpengaruh setelah Commit
	fail := func(err error) {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pengiriman", err.Error())
	}
	var sales []models.Sale
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("company_id = ? AND id IN ?", companyID, ids).Order("invoice_no").Find(&sales).Error; err != nil {
		fail(err)
		return
	}
	if len(sales) != len(ids) {
		utils.SendError(c, http.StatusNotFound, "Ada nota yang tidak ditemukan", nil)
		return
	}
	scanned := map[string]bool{}
	for _, b := range req.ScannedInvoices {
		scanned[normalizeInvoiceBarcode(b)] = true
	}
	groups := map[uuid.UUID]bool{}
	byCustomer := map[uuid.UUID][]*models.Sale{}
	var custIDs []uuid.UUID // urutan surat jalan mengikuti nomor nota
	for i := range sales {
		s := &sales[i]
		switch {
		case s.Status == "DIKIRIM" || s.Status == "SELESAI" || s.Status == "DITERIMA":
			bad("Nota " + s.InvoiceNo + " sudah dikirim")
			return
		case s.Status == "CANCELLED" || s.FulfillmentStatus != ffReady:
			bad("Nota " + s.InvoiceNo + " belum siap kirim")
			return
		case !s.IsPrinted:
			bad("Faktur " + s.InvoiceNo + " belum dicetak checker")
			return
		case !scanned[normalizeInvoiceBarcode(s.InvoiceNo)]:
			bad("Scan barcode faktur " + s.InvoiceNo + " dulu")
			return
		}
		if s.ShipGroupID != nil {
			groups[*s.ShipGroupID] = true
		}
		if byCustomer[s.CustomerID] == nil {
			custIDs = append(custIDs, s.CustomerID)
		}
		byCustomer[s.CustomerID] = append(byCustomer[s.CustomerID], s)
	}
	if dt == dlvPickup && len(custIDs) > 1 {
		bad("Diambil langsung hanya untuk satu pelanggan")
		return
	}
	for gid := range groups {
		var left []string
		tx.Raw("SELECT invoice_no FROM sales WHERE ship_group_id = ? AND deleted_at IS NULL AND id NOT IN ? AND status NOT IN "+saleSentOrCancelled, gid, ids).Scan(&left)
		if len(left) > 0 {
			bad("Nota gabungan harus dikirim bersama. Belum ikut: " + strings.Join(left, ", "))
			return
		}
	}

	var proofs []string
	committed := false
	if dt == dlvPickup && len(files) > 0 {
		if proofs, msg = saveProofFiles(files); msg != "" {
			bad(msg)
			return
		}
		defer func() {
			if !committed {
				removeProofFiles(proofs)
			}
		}()
	}
	manifest := ""
	if dt == dlvCargo {
		no, err := services.GenerateDocNumber(tx, companyID, "KE")
		if err != nil {
			fail(err)
			return
		}
		manifest = no
	}
	names := map[uuid.UUID]string{}
	var custs []models.Customer
	tx.Unscoped().Select("id", "name").Where("id IN ?", custIDs).Find(&custs)
	for _, cu := range custs {
		names[cu.ID] = cu.Name
	}
	var sender string
	tx.Raw("SELECT name FROM companies WHERE id = ?", companyID).Scan(&sender)
	now, who, label := time.Now(), ffUserName(userID), ffDeliveryTypeLabel(dt)
	for _, cid := range custIDs {
		delNo, err := services.GenerateDocNumber(tx, companyID, "SJ")
		if err != nil {
			fail(err)
			return
		}
		var total float64
		var invNos []string
		for _, s := range byCustomer[cid] {
			total += s.TotalAmount
			invNos = append(invNos, s.InvoiceNo)
		}
		d := models.SalesDelivery{
			CompanyID: companyID, BranchID: branchID, DeliveryNo: delNo, Courier: courier, Sender: truncRunes(sender, 100), Recipient: truncRunes(names[cid], 100),
			TotalOrder: total, ActualWeight: weighed[cid], Status: "DIKIRIM", DeliveryDate: now, CreatedBy: userID, DeliveryType: dt, ManifestNo: manifest, DriverID: req.DriverID,
			Notes: strings.TrimSpace(fmt.Sprintf("%s (%s): %s. %s", label, courier, strings.Join(invNos, ", "), notes)),
		}
		if dt == dlvPickup {
			d.Status, d.ProofURLs, d.ProofBy, d.ProofAt = "DITERIMA", strings.Join(proofs, "\n"), &userID, &now
		}
		if err := tx.Create(&d).Error; err != nil {
			fail(err)
			return
		}
		for _, s := range byCustomer[cid] {
			s.DeliveryOrderNo = delNo
			upd := map[string]interface{}{"status": "DIKIRIM", "delivery_order_no": delNo, "delivery_courier": courier, "delivery_date": now,
				"delivery_type": dt, "warehouse_shipped_at": now, "warehouse_shipped_by": userID}
			if notes != "" {
				upd["warehouse_notes"] = notes
			}
			err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Updates(upd).Error
			if err == nil && s.SalesOrderID != nil {
				err = tx.Model(&models.SalesOrder{}).Where("id = ?", *s.SalesOrderID).Updates(map[string]interface{}{
					"status": "DIKIRIM", "process_status": "Dalam Pengiriman (Surat Jalan: " + delNo + ")", "delivery_order_no": delNo,
					"delivery_courier": courier, "delivery_date": now, "warehouse_shipped_at": now, "warehouse_shipped_by": userID,
				}).Error
			}
			desc := fmt.Sprintf("Faktur %s dikirim: %s (%s), Surat Jalan %s, oleh %s", s.InvoiceNo, label, courier, delNo, who)
			if dt == dlvPickup {
				desc = fmt.Sprintf("Faktur %s diambil langsung oleh %s, Surat Jalan %s, diserahkan %s", s.InvoiceNo, receivedBy, delNo, who)
				if err == nil {
					err = finishDeliveredSale(tx, s, receivedBy, firstURL(proofs), now)
				}
			}
			ffLog(tx, companyID, s.ID, nil, "", "SHIP", "", "", 0, desc, userID)
			if err == nil {
				err = deliveryAudit(c, tx, s, "KIRIM", desc)
			}
			if err != nil {
				fail(err)
				return
			}
		}
	}
	for gid := range groups {
		if err := tx.Model(&models.ShipGroup{}).Where("id = ?", gid).Update("status", "DIKIRIM").Error; err != nil {
			fail(err)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		fail(err)
		return
	}
	committed = true
	for _, s := range sales {
		if s.SalesOrderID == nil {
			continue
		}
		if dt == dlvPickup {
			pushCustomerOrder(*s.SalesOrderID, "selesai", "Barang sudah diambil oleh "+receivedBy+".")
		} else if dt != dlvDriver { // SOPIR: kabar "dikirim" saat sopir scan Ambil Barang
			pushCustomerOrder(*s.SalesOrderID, "dikirim", "Dikirim via "+courier+", Surat Jalan "+s.DeliveryOrderNo+".")
		}
	}
	if req.DriverID != nil {
		to := names[custIDs[0]]
		if len(custIDs) > 1 {
			to += fmt.Sprintf(" dan %d tujuan lain", len(custIDs)-1)
		}
		pushFulfillment(sales[0].ID, "delivery", userID, "Antaran baru untuk Anda\n"+to, *req.DriverID)
	}
	res := fmt.Sprintf("%d nota dikirim dengan %s", len(sales), courier)
	if dt == dlvPickup {
		res = fmt.Sprintf("%d nota sudah diambil %s. Selesai.", len(sales), receivedBy)
	}
	utils.SendSuccess(c, res, gin.H{"manifest_no": manifest, "sale_ids": ids})
}

// lockDelivery mengunci satu kiriman: satu surat jalan, atau seluruh surat jalan dalam kiriman ekspedisi gabungan.
// Nota dikunci lebih dulu (urutan sama dengan Kirim).
func lockDelivery(tx *gorm.DB, companyID uuid.UUID, deliveryNo string) ([]models.SalesDelivery, []models.Sale) {
	var first models.SalesDelivery
	if deliveryNo == "" || tx.Where("company_id = ? AND delivery_no = ? AND delivery_type <> ''", companyID, deliveryNo).First(&first).Error != nil {
		return nil, nil
	}
	same := func() *gorm.DB {
		q := tx.Where("company_id = ?", companyID)
		if first.ManifestNo != "" {
			return q.Where("manifest_no = ?", first.ManifestNo)
		}
		return q.Where("id = ?", first.ID)
	}
	var nos []string
	same().Model(&models.SalesDelivery{}).Pluck("delivery_no", &nos)
	var sales []models.Sale
	tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND delivery_order_no IN ? AND COALESCE(fulfillment_status, '') <> ''", companyID, nos).Order("invoice_no").Find(&sales)
	var dels []models.SalesDelivery
	same().Clauses(clause.Locking{Strength: "UPDATE"}).Order("delivery_no").Find(&dels)
	return dels, sales
}

// POST /fulfillment/ship/proof (JSON, atau multipart: data + files) — barang sampai = Selesai. Foto tidak wajib.
//
//	SOPIR / SALES: pembawa yang ditugaskan (atau Admin) mengisi nama penerima.
//	EKSPEDISI: hanya Admin, satu nomor resi untuk seluruh kiriman gabungan.
//
// Sesudah Selesai, Admin masih bisa menambah / mengganti foto (data penerimaan tidak berubah).
func (h *SalesHandler) UploadDeliveryProof(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		DeliveryNo string `json:"delivery_no"`
		TrackingNo string `json:"tracking_no"`
		ReceivedBy string `json:"received_by"` // nama penerima di apotek (SOPIR / SALES)
	}
	files, msg := deliveryForm(c, &req)
	if msg != "" {
		utils.SendError(c, http.StatusBadRequest, msg, nil)
		return
	}
	req.TrackingNo, req.ReceivedBy = strings.TrimSpace(req.TrackingNo), strings.TrimSpace(req.ReceivedBy)
	tx := database.DB.Begin()
	defer tx.Rollback()
	dels, sales := lockDelivery(tx, companyID, strings.TrimSpace(req.DeliveryNo))
	if len(dels) == 0 || len(sales) == 0 {
		utils.SendError(c, http.StatusNotFound, "Pengiriman tidak ditemukan atau sudah dibatalkan", nil)
		return
	}
	d := dels[0]
	admin := isFulfillmentAdmin(c)
	mine := d.DriverID != nil && *d.DriverID == userID
	cargo := d.DeliveryType == dlvCargo
	done := d.ProofAt != nil
	bad := func(m string) { utils.SendError(c, http.StatusBadRequest, m, nil) }
	switch {
	case cargo && !admin:
		utils.SendError(c, http.StatusForbidden, "Resi ekspedisi diisi oleh Admin", nil)
		return
	case !admin && !mine:
		utils.SendError(c, http.StatusForbidden, "Antaran ini bukan tugas Anda", nil)
		return
	case done && !admin:
		bad("Antaran ini sudah Selesai.")
		return
	case done && len(files) == 0:
		bad("Pilih foto yang mau disimpan")
		return
	case done:
	case cargo && req.TrackingNo == "":
		bad("Isi nomor resi")
		return
	case d.DeliveryType == dlvDriver && len(files) == 0:
		bad("Foto surat jalan yang sudah ditandatangani apotek")
		return
	case d.DeliveryType == dlvDriver && !admin && d.PickedUpAt == nil:
		bad("Scan Ambil Barang dulu di gudang")
		return
	case !cargo && d.DeliveryType != dlvDriver && req.ReceivedBy == "":
		bad("Isi nama penerima")
		return
	case len([]rune(req.TrackingNo)) > 100 || len([]rune(req.ReceivedBy)) > 100:
		bad("Maksimal 100 karakter")
		return
	}
	var urls []string
	if len(files) > 0 {
		if urls, msg = saveProofFiles(files); msg != "" {
			bad(msg)
			return
		}
	}
	committed := false
	defer func() {
		if !committed {
			removeProofFiles(urls)
		}
	}()
	now, who, proof := time.Now(), ffUserName(userID), strings.Join(urls, "\n")
	err := func() error {
		if done { // Admin menambah / mengganti foto
			for i := range dels {
				if err := tx.Model(&dels[i]).Update("proof_urls", proof).Error; err != nil {
					return err
				}
			}
			for i := range sales {
				s := &sales[i]
				desc := fmt.Sprintf("Foto bukti %s diganti %s (%d foto).", s.DeliveryOrderNo, who, len(urls))
				if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Update("received_proof_url", urls[0]).Error; err != nil {
					return err
				}
				ffLog(tx, companyID, s.ID, nil, "", "DONE", "", "", 0, desc, userID)
				if err := deliveryAudit(c, tx, s, "BUKTI KIRIM", desc); err != nil {
					return err
				}
			}
			return tx.Commit().Error
		}
		names := map[string]string{}
		for i := range dels {
			x := &dels[i]
			names[x.DeliveryNo] = x.Recipient
			x.ProofURLs, x.ProofBy, x.ProofAt, x.Status = proof, &userID, &now, "DITERIMA"
			if cargo {
				x.TrackingNo, x.Status = req.TrackingNo, "SELESAI" // diserahkan ke ekspedisi
			}
			if err := tx.Save(x).Error; err != nil {
				return err
			}
		}
		for i := range sales {
			s := &sales[i]
			by := req.ReceivedBy
			if by == "" { // SOPIR: nama penerima tidak wajib, bukti = foto surat jalan
				by = names[s.DeliveryOrderNo]
			}
			desc := fmt.Sprintf("%s diterima %s (dicatat %s). Pengiriman selesai.", s.InvoiceNo, by, who)
			if cargo {
				by = "Ekspedisi " + d.Courier
				desc = fmt.Sprintf("Resi %s %s diisi %s. Pengiriman %s selesai.", d.Courier, req.TrackingNo, who, s.InvoiceNo)
				if s.SalesOrderID != nil {
					if err := tx.Model(&models.SalesOrder{}).Where("id = ?", *s.SalesOrderID).Update("delivery_tracking_no", req.TrackingNo).Error; err != nil {
						return err
					}
				}
			}
			if len(urls) > 0 {
				desc += fmt.Sprintf(" %d foto bukti.", len(urls))
			}
			if err := finishDeliveredSale(tx, s, truncRunes(by, 100), firstURL(urls), now); err != nil {
				return err
			}
			ffLog(tx, companyID, s.ID, nil, "", "DONE", "", "", 0, desc, userID)
			if err := deliveryAudit(c, tx, s, "BUKTI KIRIM", desc); err != nil {
				return err
			}
		}
		return tx.Commit().Error
	}()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	committed = true
	if done {
		utils.SendSuccess(c, "Foto tersimpan", nil)
		return
	}
	for _, s := range sales {
		if s.SalesOrderID == nil {
			continue
		}
		if cargo {
			pushCustomerOrder(*s.SalesOrderID, "dikirim", "Sudah diserahkan ke "+d.Courier+", resi "+req.TrackingNo+".")
		} else {
			pushCustomerOrder(*s.SalesOrderID, "selesai", "Barang sudah diterima. Terima kasih.")
		}
	}
	if mine {
		pushFulfillmentWeb(sales[0].ID, "delivery_done", "diantar "+who)
	}
	utils.SendSuccess(c, fmt.Sprintf("%d nota Selesai.", len(sales)), nil)
}

// POST /fulfillment/ship/pickup {barcode} — sopir scan label box di gudang → Dalam Pengiriman (jam ambil dicatat).
// Label box berisi nomor surat jalan; nomor faktur di dalamnya juga diterima.
func (h *SalesHandler) PickupDelivery(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Barcode string `json:"barcode"`
	}
	_ = c.ShouldBindJSON(&req)
	code := normalizeInvoiceBarcode(req.Barcode)
	if code == "" {
		utils.SendError(c, http.StatusBadRequest, "Scan barcode invoice atau ketik nomor invoice", nil)
		return
	}
	var no string
	database.DB.Raw(`SELECT sd.delivery_no FROM sales_deliveries sd
		WHERE sd.company_id = ? AND sd.deleted_at IS NULL AND sd.status = 'DIKIRIM'
			AND (UPPER(REPLACE(sd.delivery_no, ' ', '')) = ? OR EXISTS (SELECT 1 FROM sales s WHERE s.company_id = sd.company_id
				AND s.deleted_at IS NULL AND s.delivery_order_no = sd.delivery_no AND UPPER(REPLACE(s.invoice_no, ' ', '')) = ?))
		ORDER BY sd.created_at DESC LIMIT 1`, companyID, code, code).Scan(&no)
	// Ketik manual cukup angka belakang nomor invoice (mis. 44 untuk INV/2026/12/00044), dicari di antaran sopir ini saja
	if digits := strings.TrimLeft(code, "0"); no == "" && digits != "" && strings.Trim(code, "0123456789") == "" {
		var found []string
		database.DB.Raw(`SELECT DISTINCT sd.delivery_no FROM sales_deliveries sd
			JOIN sales s ON s.company_id = sd.company_id AND s.delivery_order_no = sd.delivery_no AND s.deleted_at IS NULL
			WHERE sd.company_id = ? AND sd.deleted_at IS NULL AND sd.status = 'DIKIRIM' AND sd.driver_id = ?
				AND LTRIM(SUBSTRING(s.invoice_no FROM '([0-9]+)\s*$'), '0') = ?`, companyID, userID, digits).Scan(&found)
		if len(found) > 1 {
			utils.SendError(c, http.StatusBadRequest, "Nomor "+code+" ada di beberapa kiriman. Ketik nomor invoice lengkap.", nil)
			return
		}
		if len(found) == 1 {
			no = found[0]
		}
	}
	if no == "" {
		utils.SendError(c, http.StatusNotFound, "Barcode "+strings.TrimSpace(req.Barcode)+" bukan invoice kiriman yang sedang berjalan", nil)
		return
	}
	tx := database.DB.Begin()
	defer tx.Rollback()
	dels, sales := lockDelivery(tx, companyID, no)
	if len(dels) == 0 || len(sales) == 0 {
		utils.SendError(c, http.StatusNotFound, "Kiriman tidak ditemukan", nil)
		return
	}
	d := dels[0]
	switch {
	case d.DeliveryType != dlvDriver:
		utils.SendError(c, http.StatusBadRequest, "Kiriman "+d.Recipient+" bukan antaran perusahaan", nil)
		return
	case d.DriverID == nil || *d.DriverID != userID:
		utils.SendError(c, http.StatusForbidden, "Kiriman "+d.Recipient+" tugas "+d.Courier, nil)
		return
	case d.PickedUpAt != nil:
		utils.SendSuccess(c, fmt.Sprintf("%s sudah diambil jam %s", d.Recipient, d.PickedUpAt.Format("15:04")), gin.H{"delivery_no": no})
		return
	}
	now, who := time.Now(), ffUserName(userID)
	if err := tx.Model(&dels[0]).Update("picked_up_at", now).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	for i := range sales {
		s := &sales[i]
		desc := fmt.Sprintf("Barang %s (Surat Jalan %s) diambil pengantar %s jam %s. Dalam Pengiriman.", s.InvoiceNo, no, who, now.Format("15:04"))
		ffLog(tx, companyID, s.ID, nil, "", "PICKUP", "", "", 0, desc, userID)
		if err := deliveryAudit(c, tx, s, "AMBIL BARANG", desc); err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	for _, s := range sales {
		if s.SalesOrderID != nil {
			pushCustomerOrder(*s.SalesOrderID, "dikirim", "Diantar "+who+", Surat Jalan "+no+".")
		}
	}
	pushFulfillmentWeb(sales[0].ID, "delivery_pickup", "diambil "+who+" • "+no)
	utils.SendSuccess(c, d.Recipient+": barang diambil, Dalam Pengiriman", gin.H{"delivery_no": no})
}

// POST /fulfillment/ship/cancel {delivery_no, reason} — Batal Kirim / gagal antar: nota kembali ke Siap Kirim.
func (h *SalesHandler) CancelDelivery(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		DeliveryNo string `json:"delivery_no"`
		Reason     string `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Reason) == "" {
		utils.SendError(c, http.StatusBadRequest, "Isi alasan batal kirim", nil)
		return
	}
	reason := truncRunes(strings.TrimSpace(req.Reason), 255)
	tx := database.DB.Begin()
	defer tx.Rollback()
	dels, sales := lockDelivery(tx, companyID, strings.TrimSpace(req.DeliveryNo))
	if len(dels) == 0 || len(sales) == 0 {
		utils.SendError(c, http.StatusNotFound, "Pengiriman tidak ditemukan atau sudah dibatalkan", nil)
		return
	}
	d := dels[0]
	mine := d.DriverID != nil && *d.DriverID == userID
	if !isFulfillmentAdmin(c) && !isUserGudang(c) && !mine {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak", nil)
		return
	}
	for _, s := range sales {
		if s.Status != "DIKIRIM" || d.ProofAt != nil {
			utils.SendError(c, http.StatusBadRequest, "Pengiriman sudah selesai. Barang kembali dicatat lewat Retur Penjualan.", nil)
			return
		}
	}
	who := ffUserName(userID)
	err := func() error {
		for i := range dels {
			dels[i].Status = "BATAL"
			dels[i].Notes += " | Batal kirim: " + reason
			if err := tx.Save(&dels[i]).Error; err != nil {
				return err
			}
		}
		for i := range sales {
			s := &sales[i]
			if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Updates(map[string]interface{}{
				"status": "POSTED", "delivery_order_no": "", "delivery_courier": "", "delivery_type": "", "delivery_date": nil,
				"warehouse_shipped_at": nil, "warehouse_shipped_by": nil,
			}).Error; err != nil {
				return err
			}
			if s.SalesOrderID != nil {
				process := "Disetujui Admin (Siap Disiapkan Gudang)"
				if ffIsBackingSO(tx, s.SalesOrderID) {
					process = "Diproses dari Faktur Penjualan (" + s.InvoiceNo + ")"
				}
				if err := tx.Model(&models.SalesOrder{}).Where("id = ?", *s.SalesOrderID).Updates(map[string]interface{}{
					"status": "APPROVED", "process_status": process, "delivery_order_no": "", "delivery_courier": "", "delivery_date": nil,
					"warehouse_shipped_at": nil, "warehouse_shipped_by": nil,
				}).Error; err != nil {
					return err
				}
			}
			if s.ShipGroupID != nil {
				if err := tx.Model(&models.ShipGroup{}).Where("id = ?", *s.ShipGroupID).Update("status", "AKTIF").Error; err != nil {
					return err
				}
			}
			desc := fmt.Sprintf("Batal kirim %s (Surat Jalan %s) oleh %s: %s. Kembali ke Siap Kirim.", s.InvoiceNo, s.DeliveryOrderNo, who, reason)
			ffLog(tx, companyID, s.ID, nil, "", "SHIP_CANCEL", "", "", 0, desc, userID)
			if err := deliveryAudit(c, tx, s, "BATAL KIRIM", desc); err != nil {
				return err
			}
		}
		return tx.Commit().Error
	}()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membatalkan pengiriman", err.Error())
		return
	}
	for _, s := range sales {
		if s.SalesOrderID != nil {
			pushCustomerOrder(*s.SalesOrderID, "belum terkirim", "Pengiriman akan dijadwalkan ulang.")
		}
	}
	if mine {
		pushFulfillmentWeb(sales[0].ID, "delivery_failed", who+": "+reason)
	} else if d.DriverID != nil {
		pushFulfillment(sales[0].ID, "delivery", userID, "Antaran dibatalkan\n"+d.Recipient+" • "+reason, *d.DriverID)
	}
	utils.SendSuccess(c, fmt.Sprintf("%d nota kembali ke Siap Kirim", len(sales)), nil)
}

// POST /fulfillment/ship/reassign {delivery_no, driver_id, reason} — ganti pengantar antaran yang belum selesai.
// Surat jalan tetap; pengantar baru harus scan Ambil Barang sendiri.
func (h *SalesHandler) ReassignDelivery(c *gin.Context) {
	if !isFulfillmentAdmin(c) && !isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Pengantar diganti oleh Admin / Gudang", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		DeliveryNo string    `json:"delivery_no"`
		DriverID   uuid.UUID `json:"driver_id"`
		Reason     string    `json:"reason"`
	}
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Reason) == "" {
		utils.SendError(c, http.StatusBadRequest, "Pilih pengantar baru dan isi alasannya", nil)
		return
	}
	name := carrierName(companyID, req.DriverID, carrierRoleSQL)
	if name == "" {
		utils.SendError(c, http.StatusBadRequest, "Pilih pengantar baru", nil)
		return
	}
	reason := truncRunes(strings.TrimSpace(req.Reason), 255)
	tx := database.DB.Begin()
	defer tx.Rollback()
	dels, sales := lockDelivery(tx, companyID, strings.TrimSpace(req.DeliveryNo))
	if len(dels) == 0 || len(sales) == 0 {
		utils.SendError(c, http.StatusNotFound, "Pengiriman tidak ditemukan atau sudah dibatalkan", nil)
		return
	}
	d := dels[0]
	if d.DeliveryType != dlvDriver {
		utils.SendError(c, http.StatusBadRequest, "Hanya antaran \"Dikirim ke Pelanggan\" yang pengantarnya bisa diganti", nil)
		return
	}
	for _, s := range sales {
		if s.Status != "DIKIRIM" || d.ProofAt != nil {
			utils.SendError(c, http.StatusBadRequest, "Pengiriman sudah selesai", nil)
			return
		}
	}
	if d.DriverID != nil && *d.DriverID == req.DriverID {
		utils.SendError(c, http.StatusBadRequest, name+" sudah menjadi pengantarnya", nil)
		return
	}
	who, old := ffUserName(userID), d.Courier
	err := func() error {
		if err := tx.Model(&dels[0]).Updates(map[string]interface{}{
			"driver_id": req.DriverID, "courier": name, "picked_up_at": nil,
			"notes": d.Notes + " | Pengantar " + old + " diganti " + name + ": " + reason,
		}).Error; err != nil {
			return err
		}
		for i := range sales {
			s := &sales[i]
			if err := tx.Model(&models.Sale{}).Where("id = ?", s.ID).Update("delivery_courier", name).Error; err != nil {
				return err
			}
			if s.SalesOrderID != nil {
				if err := tx.Model(&models.SalesOrder{}).Where("id = ?", *s.SalesOrderID).Update("delivery_courier", name).Error; err != nil {
					return err
				}
			}
			desc := fmt.Sprintf("Pengantar %s (Surat Jalan %s) diganti dari %s ke %s oleh %s: %s", s.InvoiceNo, s.DeliveryOrderNo, old, name, who, reason)
			ffLog(tx, companyID, s.ID, nil, "", "REASSIGN", "", "", 0, desc, userID)
			if err := deliveryAudit(c, tx, s, "GANTI PENGANTAR", desc); err != nil {
				return err
			}
		}
		return tx.Commit().Error
	}()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengganti pengantar", err.Error())
		return
	}
	pushFulfillment(sales[0].ID, "delivery", userID, "Antaran baru untuk Anda\n"+d.Recipient, req.DriverID)
	if d.DriverID != nil {
		pushFulfillment(sales[0].ID, "delivery", userID, "Antaran dipindahkan\n"+d.Recipient+" sekarang diantar "+name, *d.DriverID)
	}
	utils.SendSuccess(c, "Pengantar "+d.Recipient+" diganti ke "+name, nil)
}

// receivedAt: form lama hanya mengirim tanggal (jam 00.00 UTC). Untuk hari ini dipakai jam sekarang supaya waktu kirim benar.
func receivedAt(d, now time.Time) time.Time {
	u := d.UTC()
	if u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 && u.Format("2006-01-02") == now.Format("2006-01-02") {
		return now
	}
	return d
}
