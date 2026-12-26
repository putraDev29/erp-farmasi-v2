package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// =====================================================================
// KONTROL PENJUALAN PBF (CDOB): izin pelanggan, golongan obat, SP khusus, plafon kredit
// =====================================================================

// npp: golongan yang wajib Surat Pesanan khusus.
var specialSPClass = map[string]string{"NARKOTIKA": "NARKOTIKA", "PSIKOTROPIKA": "PSIKOTROPIKA", "PREKURSOR": "PREKURSOR", "OOT": "OOT"}

// Sarana yang boleh menerima obat keras / NPP dari PBF.
var nppFacilities = map[string]bool{"APOTEK": true, "RUMAH_SAKIT": true, "PUSKESMAS": true, "KLINIK": true, "PBF": true}

type saleLine struct {
	ProductID uuid.UUID
	Qty       float64
	UnitPrice float64
	Discount  float64
}

// checkPBFSale memvalidasi penjualan dari unit PBF. Mengembalikan pesan error (kosong = boleh).
// newCredit: nilai yang akan menjadi piutang baru dari transaksi ini.
func checkPBFSale(tx *gorm.DB, companyID, customerID uuid.UUID, lines []saleLine, spType, spNumber string, newCredit float64, excludeSaleID *uuid.UUID) string {
	var bt string
	tx.Model(&models.Company{}).Where("id = ?", companyID).Pluck("business_type", &bt)
	if strings.ToUpper(bt) == "APOTEK" {
		return ""
	}
	var cust models.Customer
	if err := tx.Where("id = ?", customerID).First(&cust).Error; err != nil {
		return ""
	}
	// Pelanggan umum kasir tidak diperiksa
	if strings.EqualFold(cust.Code, "KASIR") || strings.EqualFold(cust.Name, "KASIR") {
		return ""
	}
	today := time.Now().Truncate(24 * time.Hour)
	facility := strings.ToUpper(strings.TrimSpace(cust.PharmacyType))

	// 1. Izin sarana
	if cust.SIAExpiryDate != nil && cust.SIAExpiryDate.Before(today) {
		return fmt.Sprintf("Izin sarana (SIA) pelanggan %s sudah habis berlaku sejak %s. Perbarui data izin di master pelanggan sebelum menyalurkan obat.", cust.Name, cust.SIAExpiryDate.Format("02-01-2006"))
	}
	if cust.APJSIPAExpiryDate != nil && cust.APJSIPAExpiryDate.Before(today) {
		return fmt.Sprintf("SIPA Apoteker penanggung jawab pelanggan %s sudah habis berlaku sejak %s.", cust.Name, cust.APJSIPAExpiryDate.Format("02-01-2006"))
	}

	// 2. Golongan obat vs jenis sarana, dan SP khusus
	needSP := map[string]bool{}
	for _, l := range lines {
		var p models.Product
		if err := tx.Select("id, name, drug_classification").First(&p, l.ProductID).Error; err != nil {
			continue
		}
		cls := strings.ToUpper(p.DrugClassification)
		if sp, ok := specialSPClass[cls]; ok {
			if !nppFacilities[facility] {
				return fmt.Sprintf("Obat '%s' (%s) hanya boleh disalurkan ke Apotek, Rumah Sakit, Puskesmas, Klinik atau PBF. Jenis sarana pelanggan %s: %s.", p.Name, cls, cust.Name, displayFacility(facility))
			}
			if !cust.IsVerified {
				return fmt.Sprintf("Pelanggan %s belum diverifikasi (CDOB). Obat %s '%s' hanya boleh disalurkan ke pelanggan terverifikasi.", cust.Name, cls, p.Name)
			}
			needSP[sp] = true
		} else if cls == "OBAT_KERAS" && facility == "TOKO_OBAT" {
			return fmt.Sprintf("Obat keras '%s' tidak boleh disalurkan ke Toko Obat (%s).", p.Name, cust.Name)
		}
	}
	if len(needSP) > 0 {
		pids := make([]uuid.UUID, 0, len(lines))
		for _, l := range lines {
			pids = append(pids, l.ProductID)
		}
		if msg := checkSpecialSP(tx, pids, spType); msg != "" {
			return msg + " No. SP dari pelanggan juga wajib diisi."
		}
		if strings.TrimSpace(spNumber) == "" {
			return "No. Surat Pesanan khusus dari pelanggan wajib diisi untuk obat NPP / OOT."
		}
	}

	// 3. Plafon kredit (bila diisi). Tunggakan jatuh tempo TIDAK menahan transaksi: pelanggan tetap boleh belanja.
	if cust.CreditLimit > 0 && newCredit > 0 {
		var outstanding float64
		q := `SELECT COALESCE(SUM(remaining_amount),0)
			FROM sales WHERE company_id = ? AND customer_id = ? AND deleted_at IS NULL AND status <> 'CANCELLED' AND remaining_amount > 0.009`
		args := []interface{}{companyID, customerID}
		if excludeSaleID != nil {
			q += " AND id <> ?"
			args = append(args, *excludeSaleID)
		}
		tx.Raw(q, args...).Scan(&outstanding)
		if outstanding+newCredit > cust.CreditLimit+0.009 {
			return fmt.Sprintf("Melebihi plafon kredit pelanggan %s. Plafon Rp %s, piutang berjalan Rp %s, transaksi ini Rp %s.", cust.Name, formatRupiahPlain(cust.CreditLimit), formatRupiahPlain(outstanding), formatRupiahPlain(newCredit))
		}
	}
	return ""
}

// checkSpecialSP: obat NPP / OOT harus dipesan dengan jenis SP yang sesuai dan tidak dicampur golongan lain.
func checkSpecialSP(db *gorm.DB, productIDs []uuid.UUID, spType string) string {
	if len(productIDs) == 0 {
		return ""
	}
	var classes []string
	db.Model(&models.Product{}).Where("id IN ?", productIDs).Distinct().Pluck("UPPER(drug_classification)", &classes)
	special := map[string]bool{}
	regular := false
	for _, cl := range classes {
		if sp, ok := specialSPClass[cl]; ok {
			special[sp] = true
		} else {
			regular = true
		}
	}
	if len(special) == 0 {
		return ""
	}
	kinds := make([]string, 0, len(special))
	for k := range special {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	if len(special) > 1 || regular {
		return fmt.Sprintf("Obat golongan %s wajib dipesan dengan Surat Pesanan tersendiri (tidak dicampur golongan lain).", strings.Join(kinds, ", "))
	}
	if strings.ToUpper(strings.TrimSpace(spType)) != kinds[0] {
		return fmt.Sprintf("Pesanan berisi obat %s: pilih Jenis SP \"%s\".", kinds[0], kinds[0])
	}
	return ""
}

func displayFacility(f string) string {
	if f == "" {
		return "UMUM (belum diisi)"
	}
	return f
}

// GET /customers/:id/credit-status — info plafon untuk ditampilkan di form penjualan
func (h *ControlHandler) GetCustomerCreditStatus(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var cust models.Customer
	if err := database.DB.Where("company_id = ? AND id = ?", companyID, c.Param("id")).First(&cust).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", nil)
		return
	}
	today := time.Now().Truncate(24 * time.Hour)
	var o struct {
		Outstanding float64 `json:"outstanding"`
		Overdue     float64 `json:"overdue"`
		OverdueCnt  int     `json:"overdue_count"`
	}
	database.DB.Raw(`SELECT COALESCE(SUM(remaining_amount),0) AS outstanding,
			COALESCE(SUM(CASE WHEN due_date < ? THEN remaining_amount ELSE 0 END),0) AS overdue,
			COUNT(CASE WHEN due_date < ? THEN 1 END) AS overdue_cnt
		FROM sales WHERE company_id = ? AND customer_id = ? AND deleted_at IS NULL AND status <> 'CANCELLED' AND remaining_amount > 0.009`,
		today, today, companyID, cust.ID).Scan(&o)
	avail := 0.0
	if cust.CreditLimit > 0 {
		avail = cust.CreditLimit - o.Outstanding
	}
	warnings := []string{}
	if cust.SIAExpiryDate != nil && cust.SIAExpiryDate.Before(today) {
		warnings = append(warnings, "SIA sudah habis berlaku")
	} else if cust.SIAExpiryDate != nil && cust.SIAExpiryDate.Before(today.AddDate(0, 0, 30)) {
		warnings = append(warnings, "SIA habis dalam 30 hari")
	}
	if cust.APJSIPAExpiryDate != nil && cust.APJSIPAExpiryDate.Before(today) {
		warnings = append(warnings, "SIPA APJ sudah habis berlaku")
	}
	utils.SendSuccess(c, "Status kredit pelanggan", gin.H{
		"credit_limit": cust.CreditLimit, "outstanding": o.Outstanding, "overdue": o.Overdue, "overdue_count": o.OverdueCnt,
		"available": avail, "is_verified": cust.IsVerified, "pharmacy_type": cust.PharmacyType, "warnings": warnings,
	})
}

// =====================================================================
// HANDLER LAPORAN & KONTROL
// =====================================================================

type ControlHandler struct{}

func NewControlHandler() *ControlHandler { return &ControlHandler{} }

// GET /inventory/batch-trace?product_id=&batch= — Recall: kemana saja batch tersalur, dari mana diterima, sisa stok.
func (h *ControlHandler) BatchTrace(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	pid, err := uuid.Parse(c.Query("product_id"))
	batch := strings.TrimSpace(c.Query("batch"))
	if err != nil || batch == "" {
		utils.SendError(c, http.StatusBadRequest, "Pilih obat dan isi nomor batch", nil)
		return
	}
	var product models.Product
	if database.DB.Where("company_id = ? AND id = ?", companyID, pid).First(&product).Error != nil {
		utils.SendError(c, http.StatusNotFound, "Obat tidak ditemukan", nil)
		return
	}
	type dist struct {
		SaleID       uuid.UUID  `json:"sale_id"`
		InvoiceNo    string     `json:"invoice_no"`
		Date         time.Time  `json:"date"`
		CustomerID   uuid.UUID  `json:"customer_id"`
		CustomerCode string     `json:"customer_code"`
		CustomerName string     `json:"customer_name"`
		PharmacyType string     `json:"pharmacy_type"`
		Address      string     `json:"address"`
		Phone        string     `json:"phone"`
		Qty          float64    `json:"qty"`
		ExpiredDate  *time.Time `json:"expired_date"`
		BranchName   string     `json:"branch_name"`
	}
	var dists []dist
	database.DB.Raw(`SELECT s.id AS sale_id, s.invoice_no, s.date, cu.id AS customer_id, cu.code AS customer_code, cu.name AS customer_name,
			cu.pharmacy_type, cu.address, cu.phone, SUM(si.qty) AS qty, MAX(si.expired_date) AS expired_date, b.name AS branch_name
		FROM sale_items si JOIN sales s ON s.id = si.sale_id JOIN customers cu ON cu.id = s.customer_id
		LEFT JOIN branches b ON b.id = s.branch_id
		WHERE s.company_id = ? AND si.product_id = ? AND si.batch_number = ? AND s.deleted_at IS NULL AND si.deleted_at IS NULL AND s.status <> 'CANCELLED'
		GROUP BY s.id, s.invoice_no, s.date, cu.id, cu.code, cu.name, cu.pharmacy_type, cu.address, cu.phone, b.name
		ORDER BY s.date`, companyID, pid, batch).Scan(&dists)

	type src struct {
		DocNo      string    `json:"doc_no"`
		Date       time.Time `json:"date"`
		DocType    string    `json:"doc_type"`
		Qty        float64   `json:"qty"`
		Warehouse  string    `json:"warehouse"`
		SupplierNm string    `json:"supplier_name"`
	}
	var sources []src
	database.DB.Raw(`SELECT sm.doc_no, sm.created_at AS date, sm.doc_type, sm.qty, w.name AS warehouse,
			COALESCE((SELECT su.name FROM purchases p JOIN suppliers su ON su.id = p.supplier_id WHERE p.company_id = sm.company_id AND p.invoice_no = sm.doc_no LIMIT 1),'') AS supplier_nm
		FROM stock_movements sm LEFT JOIN warehouses w ON w.id = sm.warehouse_id
		WHERE sm.company_id = ? AND sm.product_id = ? AND sm.batch_number = ? AND sm.movement_type = 'IN' AND sm.deleted_at IS NULL
		ORDER BY sm.created_at`, companyID, pid, batch).Scan(&sources)

	type stock struct {
		ID            uuid.UUID `json:"id"`
		QuarantineQty float64   `json:"quarantine_qty"`
		Warehouse     string    `json:"warehouse"`
		CurrentQty    float64   `json:"current_qty"`
		ExpiredDate   time.Time `json:"expired_date"`
	}
	var stocks []stock
	database.DB.Raw(`SELECT pb.id, pb.quarantine_qty, w.name AS warehouse, pb.current_qty, pb.expired_date FROM product_batches pb JOIN warehouses w ON w.id = pb.warehouse_id
		WHERE pb.company_id = ? AND pb.product_id = ? AND pb.batch_number = ? AND pb.deleted_at IS NULL`, companyID, pid, batch).Scan(&stocks)

	var totalOut, totalStock float64
	for _, d := range dists {
		totalOut += d.Qty
	}
	for _, s := range stocks {
		totalStock += s.CurrentQty
	}
	utils.SendSuccess(c, "Penelusuran batch", gin.H{
		"product": product, "batch": batch, "distributions": dists, "sources": sources, "stocks": stocks,
		"total_distributed": totalOut, "total_stock": totalStock, "customer_count": func() int {
			seen := map[uuid.UUID]bool{}
			for _, d := range dists {
				seen[d.CustomerID] = true
			}
			return len(seen)
		}(),
	})
}

// GET /reports/aging?type=AR|AP&as_of=YYYY-MM-DD — umur piutang / hutang
func (h *ControlHandler) Aging(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	kind := strings.ToUpper(c.DefaultQuery("type", "AR"))
	asOf := time.Now()
	if s := c.Query("as_of"); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
			asOf = t
		}
	}
	type row struct {
		PartyID   uuid.UUID `json:"party_id"`
		PartyCode string    `json:"party_code"`
		PartyName string    `json:"party_name"`
		DocNo     string    `json:"doc_no"`
		Date      time.Time `json:"date"`
		DueDate   time.Time `json:"due_date"`
		Total     float64   `json:"total"`
		Remaining float64   `json:"remaining"`
		DaysLate  int       `json:"days_late"`
		Bucket    string    `json:"bucket"`
	}
	var rows []row
	ids := viewBranchIDs(c)
	if kind == "AP" {
		database.DB.Raw(`SELECT su.id AS party_id, su.code AS party_code, su.name AS party_name,
				COALESCE(NULLIF(p.pbf_invoice_no,''), p.invoice_no) AS doc_no, p.date, p.due_date, p.total_amount AS total, p.remaining_amount AS remaining
			FROM purchases p JOIN suppliers su ON su.id = p.supplier_id
			WHERE p.company_id = ? AND p.branch_id IN ? AND p.deleted_at IS NULL AND p.status <> 'CANCELLED' AND p.remaining_amount > 0.009
			ORDER BY su.name, p.due_date`, companyID, ids).Scan(&rows)
	} else {
		database.DB.Raw(`SELECT cu.id AS party_id, cu.code AS party_code, cu.name AS party_name, s.invoice_no AS doc_no, s.date, s.due_date,
				s.total_amount AS total, s.remaining_amount AS remaining
			FROM sales s JOIN customers cu ON cu.id = s.customer_id
			WHERE s.company_id = ? AND s.branch_id IN ? AND s.deleted_at IS NULL AND s.status <> 'CANCELLED' AND s.remaining_amount > 0.009
			ORDER BY cu.name, s.due_date`, companyID, ids).Scan(&rows)
	}
	type summary struct {
		PartyID   uuid.UUID `json:"party_id"`
		PartyCode string    `json:"party_code"`
		PartyName string    `json:"party_name"`
		Current   float64   `json:"current"`
		D1_30     float64   `json:"d1_30"`
		D31_60    float64   `json:"d31_60"`
		D61_90    float64   `json:"d61_90"`
		D90       float64   `json:"d90"`
		Total     float64   `json:"total"`
		Docs      int       `json:"docs"`
	}
	sums := map[uuid.UUID]*summary{}
	order := []uuid.UUID{}
	var grand summary
	for i := range rows {
		r := &rows[i]
		r.DaysLate = int(asOf.Sub(r.DueDate).Hours() / 24)
		s, ok := sums[r.PartyID]
		if !ok {
			s = &summary{PartyID: r.PartyID, PartyCode: r.PartyCode, PartyName: r.PartyName}
			sums[r.PartyID] = s
			order = append(order, r.PartyID)
		}
		switch {
		case r.DaysLate <= 0:
			r.Bucket, s.Current, grand.Current = "BELUM JATUH TEMPO", s.Current+r.Remaining, grand.Current+r.Remaining
		case r.DaysLate <= 30:
			r.Bucket, s.D1_30, grand.D1_30 = "1-30", s.D1_30+r.Remaining, grand.D1_30+r.Remaining
		case r.DaysLate <= 60:
			r.Bucket, s.D31_60, grand.D31_60 = "31-60", s.D31_60+r.Remaining, grand.D31_60+r.Remaining
		case r.DaysLate <= 90:
			r.Bucket, s.D61_90, grand.D61_90 = "61-90", s.D61_90+r.Remaining, grand.D61_90+r.Remaining
		default:
			r.Bucket, s.D90, grand.D90 = ">90", s.D90+r.Remaining, grand.D90+r.Remaining
		}
		s.Total += r.Remaining
		s.Docs++
		grand.Total += r.Remaining
		grand.Docs++
	}
	list := make([]summary, 0, len(order))
	for _, id := range order {
		list = append(list, *sums[id])
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Total > list[j].Total })
	utils.SendSuccess(c, "Umur "+map[bool]string{true: "hutang", false: "piutang"}[kind == "AP"], gin.H{
		"type": kind, "as_of": asOf.Format("2006-01-02"), "summary": list, "details": rows, "total": grand,
	})
}

// GET /dashboard/alerts — peringatan: stok minimum, ED dekat, izin pelanggan, suhu menyimpang, shift belum ditutup
func (h *ControlHandler) Alerts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	ids := viewBranchIDs(c)
	edDays, _ := strconv.Atoi(c.DefaultQuery("ed_days", "90"))
	if edDays <= 0 {
		edDays = 90
	}
	type alert struct {
		Kind    string   `json:"kind"`
		Level   string   `json:"level"` // danger, warning, info
		Title   string   `json:"title"`
		Detail  string   `json:"detail"`
		Link    string   `json:"link"`
		Count   int      `json:"count"`
		Samples []string `json:"samples"`
	}
	alerts := []alert{}

	// Pesanan dari HP Sales yang belum diproses (tetap terlihat walau web sedang tertutup saat pesanan masuk)
	if !isUserSales(c) {
		var waiting []string
		database.DB.Raw(`SELECT so.order_no || ' • ' || COALESCE(cu.name, '-') || ' (' || COALESCE(r.name, u.full_name, 'Sales') || ')'
			FROM sales_orders so LEFT JOIN customers cu ON cu.id = so.customer_id LEFT JOIN sales_representatives r ON r.id = so.sales_rep_id
			LEFT JOIN users u ON u.id = so.created_by
			WHERE so.company_id = ? AND so.branch_id IN ? AND so.deleted_at IS NULL AND so.source = 'SALES_APP' AND so.status = 'PENDING'
			ORDER BY so.created_at DESC`, companyID, ids).Scan(&waiting)
		if n := len(waiting); n > 0 {
			if n > 5 {
				waiting = waiting[:5]
			}
			alerts = append(alerts, alert{Kind: "SALES_ORDER", Level: "warning", Title: fmt.Sprintf("%d pesanan Sales Mobile menunggu diproses", n), Link: "/sales/orders", Count: n, Samples: waiting})
		}
	}

	// Order Baru marketplace yang belum diproses
	if !isUserSales(c) && !isUserGudang(c) {
		var waiting []string
		database.DB.Raw(`SELECT so.order_no || ' • ' || COALESCE(cu.name, '-') FROM sales_orders so LEFT JOIN customers cu ON cu.id = so.customer_id
			WHERE so.company_id = ? AND so.branch_id IN ? AND so.deleted_at IS NULL AND so.type = 'MARKETPLACE' AND so.status = 'PENDING'
			ORDER BY so.created_at DESC`, companyID, ids).Scan(&waiting)
		if n := len(waiting); n > 0 {
			if n > 5 {
				waiting = waiting[:5]
			}
			alerts = append(alerts, alert{Kind: "MARKETPLACE_ORDER", Level: "warning", Title: fmt.Sprintf("%d Order Baru marketplace menunggu diproses", n), Link: "/ecommerce/orders", Count: n, Samples: waiting})
		}
	}

	// Rak eceran menipis dan tidak ada dus untuk dibuka → perlu dipesan (Purchasing & Admin)
	if isUserPurchasingAdmin(c) {
		var low []string
		database.DB.Raw(`SELECT p.name || ' • ' || w.name || ' (sisa ' || trim(trailing '.' from trim(trailing '0' from a.rack_qty::numeric(15,4)::text)) || ' ' || COALESCE(u.name, '') || ')'
			FROM rack_stock_alerts a JOIN products p ON p.id = a.product_id JOIN warehouses w ON w.id = a.warehouse_id LEFT JOIN units u ON u.id = a.unit_id
			WHERE a.company_id = ? AND a.status = 'BUKA' AND a.deleted_at IS NULL AND a.warehouse_id IN (?) ORDER BY a.created_at ASC`, companyID, viewWarehouseIDs(c)).Scan(&low)
		if n := len(low); n > 0 {
			if n > 5 {
				low = low[:5]
			}
			alerts = append(alerts, alert{Kind: "RACK_STOCK_LOW", Level: "warning", Title: fmt.Sprintf("%d obat rak eceran menipis, tidak ada dus untuk dibuka", n), Detail: "Perlu dipesan", Link: "/inventory/rack-tasks?tab=alerts", Count: n, Samples: low})
		}
	}

	// Pelanggan aplikasi yang data / dokumennya menunggu diperiksa
	if !isUserSales(c) && !isUserPelanggan(c) {
		var waiting []string
		database.DB.Raw(`SELECT cu.name || CASE WHEN cu.is_verified THEN ' (dokumen baru)' ELSE '' END FROM customers cu
			WHERE cu.company_id = ? AND cu.deleted_at IS NULL AND cu.is_active = true AND cu.user_id IS NOT NULL AND cu.is_pharmacy_facility = true
			AND ((cu.is_verified = false AND cu.customer_status <> ?) OR EXISTS (SELECT 1 FROM document_attachments d
				WHERE d.entity_type = 'customer' AND d.entity_id = cu.id AND d.deleted_at IS NULL AND d.approval_status = 'PENDING'))
			ORDER BY cu.updated_at DESC`, companyID, custRejected).Scan(&waiting)
		if n := len(waiting); n > 0 {
			if n > 5 {
				waiting = waiting[:5]
			}
			alerts = append(alerts, alert{Kind: "CUSTOMER_VERIFY", Level: "warning", Title: fmt.Sprintf("%d pelanggan aplikasi menunggu verifikasi", n), Link: "/master/customers?status=PENDING_VERIFY", Count: n, Samples: waiting})
		}
	}

	// Akun sales: hanya peringatan pelanggan & piutang miliknya atau timnya
	if s := salesScopeOf(c); s != nil {
		var names []string
		limit := time.Now().AddDate(0, 0, 30)
		database.DB.Raw(`SELECT x.name FROM customers x WHERE x.company_id = ? AND x.deleted_at IS NULL AND (x.sia_expiry_date <= ? OR x.apjs_ip_a_expiry_date <= ?) AND ?
			ORDER BY LEAST(COALESCE(x.sia_expiry_date, '9999-12-31'), COALESCE(x.apjs_ip_a_expiry_date, '9999-12-31'))`, companyID, limit, limit, s.customer("x")).Scan(&names)
		if n := len(names); n > 0 {
			if n > 5 {
				names = names[:5]
			}
			alerts = append(alerts, alert{Kind: "LICENSE", Level: "warning", Title: fmt.Sprintf("%d pelanggan izinnya habis / segera habis (30 hari)", n), Link: "/master/customers", Count: n, Samples: names})
		}
		var od struct {
			N   int
			Amt float64
		}
		database.DB.Raw(`SELECT COUNT(*) AS n, COALESCE(SUM(x.remaining_amount),0) AS amt FROM sales x WHERE x.company_id = ? AND x.branch_id IN ? AND x.deleted_at IS NULL
			AND x.status NOT IN ('CANCELLED', 'DRAFT') AND x.remaining_amount > 0.009 AND x.due_date < ? AND ?`, companyID, ids, time.Now().Truncate(24*time.Hour), s.sale("x")).Scan(&od)
		if od.N > 0 {
			alerts = append(alerts, alert{Kind: "AR_OVERDUE", Level: "warning", Title: fmt.Sprintf("%d faktur piutang lewat jatuh tempo (Rp %s)", od.N, formatRupiahPlain(od.Amt)), Link: "/dashboard?tab=tagihan", Count: od.N})
		}
		utils.SendSuccess(c, "Peringatan", alerts)
		return
	}

	// Stok minimum
	type ms struct {
		Name  string
		Stock float64
		Min   float64
	}
	var mins []ms
	database.DB.Raw(`SELECT p.name, COALESCE(SUM(sb.qty),0) AS stock, p.min_stock AS min
		FROM products p LEFT JOIN stock_balances sb ON sb.product_id = p.id AND sb.warehouse_id IN (SELECT id FROM warehouses WHERE branch_id IN ? AND deleted_at IS NULL)
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active = true AND p.min_stock > 0
		GROUP BY p.id, p.name, p.min_stock HAVING COALESCE(SUM(sb.qty),0) <= p.min_stock ORDER BY p.name`, ids, companyID).Scan(&mins)
	if len(mins) > 0 {
		a := alert{Kind: "MIN_STOCK", Level: "warning", Title: fmt.Sprintf("%d item di bawah stok minimum", len(mins)), Link: "/purchasing/suggestions", Count: len(mins)}
		for i, m := range mins {
			if i >= 5 {
				break
			}
			a.Samples = append(a.Samples, fmt.Sprintf("%s (stok %.0f / min %.0f)", m.Name, m.Stock, m.Min))
		}
		alerts = append(alerts, a)
	}

	// ED dekat & sudah lewat ED
	type ed struct {
		Name        string
		BatchNumber string
		ExpiredDate time.Time
		Qty         float64
	}
	var eds []ed
	database.DB.Raw(`SELECT p.name, pb.batch_number, pb.expired_date, pb.current_qty AS qty FROM product_batches pb JOIN products p ON p.id = pb.product_id
		WHERE pb.company_id = ? AND pb.deleted_at IS NULL AND pb.current_qty > 0 AND pb.expired_date <= ?
		  AND pb.warehouse_id IN (SELECT id FROM warehouses WHERE branch_id IN ? AND deleted_at IS NULL)
		ORDER BY pb.expired_date`, companyID, time.Now().AddDate(0, 0, edDays), ids).Scan(&eds)
	var expired, near []ed
	now := time.Now()
	for _, e := range eds {
		if e.ExpiredDate.Before(now) {
			expired = append(expired, e)
		} else {
			near = append(near, e)
		}
	}
	mk := func(list []ed, kind, level, title string) {
		if len(list) == 0 {
			return
		}
		a := alert{Kind: kind, Level: level, Title: fmt.Sprintf(title, len(list)), Link: "/inventory/expired", Count: len(list)}
		for i, e := range list {
			if i >= 5 {
				break
			}
			a.Samples = append(a.Samples, fmt.Sprintf("%s · batch %s · ED %s · %.0f", e.Name, e.BatchNumber, e.ExpiredDate.Format("02-01-2006"), e.Qty))
		}
		alerts = append(alerts, a)
	}
	mk(expired, "EXPIRED", "danger", "%d batch sudah kedaluwarsa masih ada stok (segera pisahkan / musnahkan)")
	mk(near, "NEAR_ED", "warning", fmt.Sprintf("%%d batch akan kedaluwarsa dalam %d hari", edDays))

	// Izin pelanggan (PBF)
	type lic struct {
		Name string
		SIA  *time.Time `gorm:"column:sia"`
		SIPA *time.Time `gorm:"column:sipa"`
	}
	var lics []lic
	limit := now.AddDate(0, 0, 30)
	database.DB.Raw(`SELECT name, sia_expiry_date AS sia, apjs_ip_a_expiry_date AS sipa FROM customers
		WHERE company_id = ? AND deleted_at IS NULL AND ((sia_expiry_date IS NOT NULL AND sia_expiry_date <= ?) OR (apjs_ip_a_expiry_date IS NOT NULL AND apjs_ip_a_expiry_date <= ?))
		ORDER BY LEAST(COALESCE(sia_expiry_date, '9999-12-31'), COALESCE(apjs_ip_a_expiry_date, '9999-12-31'))`, companyID, limit, limit).Scan(&lics)
	if len(lics) > 0 {
		a := alert{Kind: "LICENSE", Level: "warning", Title: fmt.Sprintf("%d pelanggan izinnya habis / segera habis (30 hari)", len(lics)), Link: "/master/customers", Count: len(lics)}
		for i, l := range lics {
			if i >= 5 {
				break
			}
			d := l.SIA
			what := "SIA"
			if d == nil || (l.SIPA != nil && l.SIPA.Before(*d)) {
				d, what = l.SIPA, "SIPA"
			}
			a.Samples = append(a.Samples, fmt.Sprintf("%s · %s %s", l.Name, what, d.Format("02-01-2006")))
		}
		alerts = append(alerts, a)
	}

	names5 := func(list []string) []string { return list[:min(5, len(list))] }
	if !isApotekCompany(database.DB, companyID) {
		var blank []string
		database.DB.Raw(`SELECT name FROM customers WHERE company_id = ? AND deleted_at IS NULL AND is_active = true AND is_pharmacy_facility = true
			AND (sia_expiry_date IS NULL OR apjs_ip_a_expiry_date IS NULL) ORDER BY name`, companyID).Scan(&blank)
		if n := len(blank); n > 0 {
			alerts = append(alerts, alert{Kind: "LICENSE_EMPTY", Level: "warning", Title: fmt.Sprintf("%d pelanggan belum diisi masa berlaku SIA / SIPA", n), Link: "/master/customers", Count: n, Samples: names5(blank)})
		}
	}
	// Izin supplier: tanggal terdekat dari Izin PBF, CDOB, dan SIPA
	var supLic []string
	database.DB.Raw(`SELECT name || ' · ' || to_char(LEAST(pbf_license_expiry_date, cdob_license_expiry_date, apjs_ip_a_expiry_date), 'DD-MM-YYYY') FROM suppliers
		WHERE company_id = ? AND deleted_at IS NULL AND is_active = true AND LEAST(pbf_license_expiry_date, cdob_license_expiry_date, apjs_ip_a_expiry_date) <= ?
		ORDER BY LEAST(pbf_license_expiry_date, cdob_license_expiry_date, apjs_ip_a_expiry_date)`, companyID, limit).Scan(&supLic)
	if n := len(supLic); n > 0 {
		alerts = append(alerts, alert{Kind: "SUPPLIER_LICENSE", Level: "warning", Title: fmt.Sprintf("%d supplier izinnya habis / segera habis (30 hari)", n), Link: "/master/suppliers", Count: n, Samples: names5(supLic)})
	}

	// Pajak Masukan Coretax yang belum cocok dengan pembelian
	if n, samples, link := coretaxAlert(c, companyID); n > 0 {
		alerts = append(alerts, alert{Kind: "CORETAX_INPUT", Level: "warning", Title: fmt.Sprintf("%d Pajak Masukan perlu dicek dengan Coretax", n), Link: link, Count: n, Samples: samples})
	}

	// Suhu menyimpang 7 hari terakhir
	var tempOut int64
	database.DB.Model(&models.TemperatureLog{}).Where("company_id = ? AND branch_id IN ? AND out_of_range = true AND recorded_at >= ?", companyID, ids, now.AddDate(0, 0, -7)).Count(&tempOut)
	if tempOut > 0 {
		alerts = append(alerts, alert{Kind: "TEMPERATURE", Level: "danger", Title: fmt.Sprintf("%d catatan suhu di luar batas dalam 7 hari terakhir", tempOut), Link: "/inventory/temperature", Count: int(tempOut)})
	}
	// Belum ada pencatatan suhu hari ini
	var tempToday int64
	database.DB.Model(&models.TemperatureLog{}).Where("company_id = ? AND branch_id IN ? AND recorded_at >= ?", companyID, ids, now.Truncate(24*time.Hour)).Count(&tempToday)
	if tempToday == 0 {
		alerts = append(alerts, alert{Kind: "TEMPERATURE_TODAY", Level: "info", Title: "Suhu gudang hari ini belum dicatat", Link: "/inventory/temperature"})
	}

	// Shift kasir terbuka lebih dari 1 hari
	var oldShift int64
	database.DB.Model(&models.CashierShift{}).Where("company_id = ? AND branch_id IN ? AND status = 'OPEN' AND opened_at < ?", companyID, ids, now.Add(-20*time.Hour)).Count(&oldShift)
	if oldShift > 0 {
		alerts = append(alerts, alert{Kind: "SHIFT", Level: "warning", Title: fmt.Sprintf("%d shift kasir belum ditutup lebih dari 20 jam", oldShift), Link: "/sales/shifts", Count: int(oldShift)})
	}

	// Piutang jatuh tempo
	var od struct {
		N   int
		Amt float64
	}
	database.DB.Raw(`SELECT COUNT(*) AS n, COALESCE(SUM(remaining_amount),0) AS amt FROM sales WHERE company_id = ? AND branch_id IN ? AND deleted_at IS NULL
		AND status <> 'CANCELLED' AND remaining_amount > 0.009 AND due_date < ?`, companyID, ids, now.Truncate(24*time.Hour)).Scan(&od)
	if od.N > 0 {
		alerts = append(alerts, alert{Kind: "AR_OVERDUE", Level: "warning", Title: fmt.Sprintf("%d faktur piutang lewat jatuh tempo (Rp %s)", od.N, formatRupiahPlain(od.Amt)), Link: "/reports/aging", Count: od.N})
	}
	var ap struct {
		N   int
		Amt float64
	}
	database.DB.Raw(`SELECT COUNT(*) AS n, COALESCE(SUM(remaining_amount),0) AS amt FROM purchases WHERE company_id = ? AND branch_id IN ? AND deleted_at IS NULL
		AND status <> 'CANCELLED' AND remaining_amount > 0.009 AND due_date < ?`, companyID, ids, now.AddDate(0, 0, 7)).Scan(&ap)
	if ap.N > 0 {
		alerts = append(alerts, alert{Kind: "AP_DUE", Level: "info", Title: fmt.Sprintf("%d faktur hutang jatuh tempo ≤ 7 hari (Rp %s)", ap.N, formatRupiahPlain(ap.Amt)), Link: "/reports/aging?type=AP", Count: ap.N})
	}

	utils.SendSuccess(c, "Peringatan", alerts)
}

// GET /purchases/suggestions?days=30&cover_days=14 — usulan pembelian dari stok minimum & rata-rata penjualan
func (h *ControlHandler) PurchaseSuggestions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	ids := viewBranchIDs(c)
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	cover, _ := strconv.Atoi(c.DefaultQuery("cover_days", "14"))
	if days <= 0 {
		days = 30
	}
	if cover <= 0 {
		cover = 14
	}
	type row struct {
		ProductID     uuid.UUID `json:"product_id"`
		Code          string    `json:"code"`
		Name          string    `json:"name"`
		UnitName      string    `json:"unit_name"`
		UnitID        *string   `json:"unit_id"`
		Stock         float64   `json:"stock"`
		MinStock      float64   `json:"min_stock"`
		SoldQty       float64   `json:"sold_qty"`
		AvgDaily      float64   `json:"avg_daily"`
		Suggested     float64   `json:"suggested"`
		LastPrice     float64   `json:"last_price"`
		SupplierID    *string   `json:"supplier_id"`
		SupplierName  string    `json:"supplier_name"`
		EstimatedCost float64   `json:"estimated_cost"`
	}
	var rows []row
	since := time.Now().AddDate(0, 0, -days)
	database.DB.Raw(`WITH wh AS (SELECT id FROM warehouses WHERE branch_id IN ? AND deleted_at IS NULL),
		st AS (SELECT product_id, SUM(qty) AS qty FROM stock_balances WHERE warehouse_id IN (SELECT id FROM wh) GROUP BY product_id),
		so AS (SELECT si.product_id, SUM(si.qty * COALESCE(NULLIF(CASE WHEN si.unit_id IS NULL OR si.unit_id = pr.base_unit_id THEN 1 ELSE (SELECT uc.multiplier FROM unit_conversions uc WHERE uc.product_id = si.product_id AND uc.from_unit_id = si.unit_id AND uc.deleted_at IS NULL LIMIT 1) END, 0), 1)) AS qty
			FROM sale_items si JOIN sales s ON s.id = si.sale_id JOIN products pr ON pr.id = si.product_id
			WHERE s.company_id = ? AND s.branch_id IN ? AND s.deleted_at IS NULL AND si.deleted_at IS NULL AND NOT s.is_opening AND s.status NOT IN ('CANCELLED', 'DRAFT') AND s.date >= ?
			GROUP BY si.product_id),
		lp AS (SELECT DISTINCT ON (pi.product_id) pi.product_id,
			/* harga per satuan dasar (harga beli bisa dalam Box/Strip); hanya pembelian yang sah dan sudah diverifikasi */
			pi.unit_price / COALESCE(NULLIF(CASE WHEN pi.unit_id IS NULL OR pi.unit_id = pr.base_unit_id THEN 1 ELSE (SELECT uc.multiplier FROM unit_conversions uc WHERE uc.product_id = pi.product_id AND uc.from_unit_id = pi.unit_id AND uc.deleted_at IS NULL LIMIT 1) END, 0), 1) AS unit_price,
			p.supplier_id::text AS supplier_id, su.name AS supplier_name
			FROM purchase_items pi JOIN purchases p ON p.id = pi.purchase_id JOIN products pr ON pr.id = pi.product_id LEFT JOIN suppliers su ON su.id = p.supplier_id
			WHERE p.company_id = ? AND p.deleted_at IS NULL AND pi.deleted_at IS NULL AND NOT p.is_opening AND COALESCE(p.status, '') <> 'CANCELLED'
			  AND (p.is_verified = true OR p.verification_status IN ('APPROVED', 'SELESAI')) AND pi.qty > 0
			ORDER BY pi.product_id, p.date DESC, pi.created_at DESC)
		SELECT p.id AS product_id, p.code, p.name, COALESCE(u.name,'') AS unit_name, p.base_unit_id::text AS unit_id, COALESCE(st.qty,0) AS stock, p.min_stock,
			COALESCE(so.qty,0) AS sold_qty, COALESCE(lp.unit_price, p.purchase_price, 0) AS last_price, lp.supplier_id, COALESCE(lp.supplier_name,'') AS supplier_name
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN st ON st.product_id = p.id
		LEFT JOIN so ON so.product_id = p.id LEFT JOIN lp ON lp.product_id = p.id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.is_active = true AND (p.min_stock > 0 OR COALESCE(so.qty,0) > 0)`,
		ids, companyID, ids, since, companyID, companyID).Scan(&rows)
	out := make([]row, 0, len(rows))
	for _, r := range rows {
		r.AvgDaily = r.SoldQty / float64(days)
		target := r.AvgDaily * float64(cover)
		if r.MinStock > target {
			target = r.MinStock
		}
		need := target - r.Stock
		if need <= 0.0001 {
			continue
		}
		r.Suggested = float64(int(need + 0.9999))
		r.AvgDaily = round2(r.AvgDaily)
		r.EstimatedCost = round2(r.Suggested * r.LastPrice)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SupplierName != out[j].SupplierName {
			return out[i].SupplierName < out[j].SupplierName
		}
		return out[i].Name < out[j].Name
	})
	utils.SendSuccess(c, "Usulan pembelian", gin.H{"days": days, "cover_days": cover, "items": out})
}

// GET /reports/consolidated?start_date=&end_date= — Owner: ringkasan semua unit usaha (PBF + Apotek) & cabang
func (h *ControlHandler) Consolidated(c *gin.Context) {
	if !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Laporan konsolidasi hanya untuk Owner", nil)
		return
	}
	start := c.DefaultQuery("start_date", time.Now().Format("2006-01")+"-01")
	end := inclusiveEndDate(c.DefaultQuery("end_date", time.Now().Format("2006-01-02")))
	type row struct {
		CompanyID    uuid.UUID `json:"company_id"`
		CompanyName  string    `json:"company_name"`
		BusinessType string    `json:"business_type"`
		BranchID     uuid.UUID `json:"branch_id"`
		BranchName   string    `json:"branch_name"`
		SalesCount   int       `json:"sales_count"`
		Revenue      float64   `json:"revenue"` // pendapatan bersih (akun 4, sudah dikurangi retur & potongan)
		COGS         float64   `json:"cogs"`    // HPP (akun 5)
		GrossProfit  float64   `json:"gross_profit"`
		Expense      float64   `json:"expense"`   // beban operasional (akun 6)
		OtherNet     float64   `json:"other_net"` // pendapatan lain - beban lain (akun 7 & 8)
		NetProfit    float64   `json:"net_profit"`
		Purchases    float64   `json:"purchases"`
		Receivable   float64   `json:"receivable"`
		Payable      float64   `json:"payable"`
		StockValue   float64   `json:"stock_value"`
	}
	var rows []row
	// Angka laba rugi diambil dari jurnal dengan pengelompokan yang sama seperti laporan Laba Rugi.
	database.DB.Raw(`WITH mv AS (
			SELECT j.branch_id,
				SUM(CASE WHEN a.type = 'REVENUE' AND NOT (a.subtype = 'OTHER_INCOME' OR a.code LIKE '7-%') THEN je.credit - je.debit ELSE 0 END) AS revenue,
				SUM(CASE WHEN a.type = 'EXPENSE' AND NOT (a.subtype = 'OTHER_EXPENSE' OR a.code LIKE '8-%') AND (a.subtype = 'COGS' OR a.code LIKE '5-%') THEN je.debit - je.credit ELSE 0 END) AS cogs,
				SUM(CASE WHEN a.type = 'EXPENSE' AND NOT (a.subtype = 'OTHER_EXPENSE' OR a.code LIKE '8-%') AND NOT (a.subtype = 'COGS' OR a.code LIKE '5-%') THEN je.debit - je.credit ELSE 0 END) AS expense,
				SUM(CASE WHEN a.type = 'REVENUE' AND (a.subtype = 'OTHER_INCOME' OR a.code LIKE '7-%') THEN je.credit - je.debit
				         WHEN a.type = 'EXPENSE' AND (a.subtype = 'OTHER_EXPENSE' OR a.code LIKE '8-%') THEN je.credit - je.debit ELSE 0 END) AS other_net
			FROM journal_entries je JOIN journals j ON j.id = je.journal_id JOIN accounts a ON a.id = je.account_id
			WHERE j.status = 'POSTED' AND j.deleted_at IS NULL AND je.deleted_at IS NULL
			  AND `+notClosingJournal("j")+` AND a.type IN ('REVENUE','EXPENSE') AND j.date >= ? AND j.date < ?
			GROUP BY j.branch_id)
		SELECT co.id AS company_id, co.name AS company_name, co.business_type, b.id AS branch_id, b.name AS branch_name,
		COALESCE((SELECT COUNT(*) FROM sales s WHERE s.branch_id = b.id AND s.deleted_at IS NULL AND NOT s.is_opening AND s.status <> 'CANCELLED' AND s.date >= ? AND s.date < ?),0) AS sales_count,
		COALESCE(mv.revenue,0) AS revenue, COALESCE(mv.cogs,0) AS cogs, COALESCE(mv.expense,0) AS expense, COALESCE(mv.other_net,0) AS other_net,
		COALESCE((SELECT SUM(p.total_amount) FROM purchases p WHERE p.branch_id = b.id AND p.deleted_at IS NULL AND NOT p.is_opening AND p.status <> 'CANCELLED' AND p.date >= ? AND p.date < ?),0) AS purchases,
		COALESCE((SELECT SUM(s.remaining_amount) FROM sales s WHERE s.branch_id = b.id AND s.deleted_at IS NULL AND s.status <> 'CANCELLED'),0) AS receivable,
		COALESCE((SELECT SUM(p.remaining_amount) FROM purchases p WHERE p.branch_id = b.id AND p.deleted_at IS NULL AND p.status <> 'CANCELLED'),0) AS payable,
		COALESCE((SELECT SUM(sb.qty * sb.avg_cost) FROM stock_balances sb JOIN warehouses w ON w.id = sb.warehouse_id WHERE w.branch_id = b.id AND w.deleted_at IS NULL),0) AS stock_value
		FROM branches b JOIN companies co ON co.id = b.company_id LEFT JOIN mv ON mv.branch_id = b.id
		WHERE b.deleted_at IS NULL AND co.deleted_at IS NULL
		ORDER BY co.business_type DESC, co.name, b.is_head_office DESC, b.name`,
		start, end, start, end, start, end).Scan(&rows)
	for i := range rows {
		r := &rows[i]
		r.GrossProfit = round2(r.Revenue - r.COGS)
		r.NetProfit = round2(r.GrossProfit - r.Expense + r.OtherNet)
	}
	utils.SendSuccess(c, "Laporan konsolidasi", gin.H{"start_date": start, "end_date": c.DefaultQuery("end_date", time.Now().Format("2006-01-02")), "rows": rows})
}
