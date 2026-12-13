package handlers

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/google/uuid"
)

// Pencocokan Faktur Pajak Masukan Coretax dengan faktur pembelian ERP.
// Dihitung setiap kali dibuka, jadi perbaikan di pembelian langsung terlihat hasilnya.

const coretaxTolerance = 100 // selisih pembulatan (Rp) yang masih dianggap sesuai

const (
	ctMatch    = "SESUAI"
	ctDiff     = "BEDA"
	ctConfirm  = "PERLU_KONFIRMASI"
	ctFillNo   = "ISI_NOMOR" // semua sama, hanya No. Faktur Pajak belum diisi di pembelian
	ctNoERP    = "BELUM_DI_ERP"
	ctNoTax    = "BELUM_DI_CORETAX"
	ctInactive = "TIDAK_BERLAKU"
)

type ctPurchase struct {
	ID                 uuid.UUID `json:"id"`
	BranchID           uuid.UUID `json:"branch_id"`
	BranchName         string    `json:"branch_name"`
	InvoiceNo          string    `json:"invoice_no"`
	Date               time.Time `json:"date"`
	Status             string    `json:"status"`
	VerificationStatus string    `json:"verification_status"`
	PBFInvoiceNo       string    `gorm:"column:pbf_invoice_no" json:"pbf_invoice_no"`
	TaxInvoiceNo       string    `json:"tax_invoice_no"`
	Subtotal           float64   `json:"subtotal"`
	Discount           float64   `json:"discount"`
	ShippingFee        float64   `json:"shipping_fee"`
	TaxPercent         float64   `json:"tax_percent"`
	TaxAmount          float64   `json:"tax_amount"`
	TotalAmount        float64   `json:"total_amount"`
	SupplierID         uuid.UUID `json:"supplier_id"`
	SupplierName       string    `json:"supplier_name"`
	SupplierNPWP       string    `gorm:"column:supplier_npwp" json:"supplier_npwp"`
	CanOpen            bool      `gorm:"-" json:"can_open"` // milik cabang yang sedang dilihat user
}

func (p *ctPurchase) dpp() float64 { return math.Max(0, p.Subtotal-p.Discount) }

type ctCheck struct {
	Field   string  `json:"field"`
	ERP     any     `json:"erp"`
	Coretax any     `json:"coretax"`
	Result  string  `json:"result"` // ok, beda, info
	Diff    float64 `json:"diff"`
	Note    string  `json:"note"`
}

type ctRow struct {
	Key      string                      `json:"key"`
	Status   string                      `json:"status"`
	Issues   []string                    `json:"issues"`
	MatchBy  string                      `json:"match_by"`
	Reviewed bool                        `json:"reviewed"`
	Doc      *models.CoretaxInputInvoice `json:"doc"`
	Purchase *ctPurchase                 `json:"purchase"`
	Checks   []ctCheck                   `json:"checks"`
}

// taxNoKey: No. Faktur Pajak hanya angka. Format lama 16 digit disamakan menjadi 17 digit (nol di depan) seperti saat impor.
func taxNoKey(s string) string {
	d := onlyDigits(s)
	if len(d) == 16 {
		return "0" + d
	}
	return d
}

const ctNoteNoTax = "No. Faktur Pajak belum diisi di pembelian"

// needsAction: baris yang masih harus ditindaklanjuti user.
func (r *ctRow) needsAction() bool {
	return r.Status != ctMatch && r.Status != ctInactive && !r.Reviewed
}

// ctSign mengikat tanda "sudah dicek" pada angka yang dilihat user saat itu.
func ctSign(d *models.CoretaxInputInvoice, p *ctPurchase) string {
	s := fmt.Sprintf("%s|%.0f|%.0f", d.Status, d.SalePrice, d.VAT)
	if p != nil {
		s += fmt.Sprintf("|%s|%.0f|%.0f|%s", p.ID, p.dpp(), p.TaxAmount, onlyDigits(p.TaxInvoiceNo))
	}
	return cutRunes(s, 255)
}

var companyWords = map[string]bool{"PT": true, "CV": true, "UD": true, "TBK": true, "PERSERO": true}

func companyNameKey(s string) string {
	words := strings.FieldsFunc(strings.ToUpper(s), func(r rune) bool { return !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) })
	var b strings.Builder
	for _, w := range words {
		if !companyWords[w] {
			b.WriteString(w)
		}
	}
	return b.String()
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// sameCompanyName: nama sama, dengan toleransi PT/CV/Tbk dan salah ketik kecil (ANUGRAH / ANUGERAH).
func sameCompanyName(a, b string) bool {
	x, y := companyNameKey(a), companyNameKey(b)
	if x == "" || y == "" {
		return false
	}
	if x == y {
		return true
	}
	if len(x) < 8 || len(y) < 8 {
		return false
	}
	return strings.HasPrefix(x, y) || strings.HasPrefix(y, x) || editDistance(x, y) <= 2
}

func sameSeller(d *models.CoretaxInputInvoice, p *ctPurchase) bool {
	n := npwp16(p.SupplierNPWP)
	return (n != "" && n == d.SellerNPWP) || sameCompanyName(d.SellerName, p.SupplierName)
}

// refKeys: No. Invoice penjual dari kolom Referensi, mis. "SE006 | FKPTK/202611/00540".
func refKeys(ref string) []string {
	var out []string
	add := func(s string) {
		if k := strings.ToUpper(alnum(s)); len(k) >= 4 {
			out = append(out, k)
		}
	}
	add(ref)
	if parts := strings.FieldsFunc(ref, func(r rune) bool { return strings.ContainsRune("|;, ", r) }); len(parts) > 1 {
		for _, p := range parts {
			add(p)
		}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) <= coretaxTolerance }

// matchCoretax memasangkan faktur Coretax dengan pembelian. Fungsi murni (tanpa database) agar mudah diuji.
// Urutan: No. Faktur Pajak → dipasangkan manual → No. Invoice supplier (Referensi) → usulan dari nilai yang sama.
func matchCoretax(docs []*models.CoretaxInputInvoice, purchases []*ctPurchase) (rows []*ctRow, used map[uuid.UUID]bool) {
	used = map[uuid.UUID]bool{}
	byID := map[uuid.UUID]*ctPurchase{}
	byTax := map[string]*ctPurchase{}
	byInv := map[string][]*ctPurchase{}
	for _, p := range purchases {
		byID[p.ID] = p
		if t := taxNoKey(p.TaxInvoiceNo); t != "" {
			byTax[t] = p
		}
		if k := strings.ToUpper(alnum(p.PBFInvoiceNo)); len(k) >= 4 {
			byInv[k] = append(byInv[k], p)
		}
	}
	got := make([]*ctPurchase, len(docs))
	how := make([]string, len(docs))
	claim := func(i int, p *ctPurchase, by string) {
		got[i], how[i] = p, by
		used[p.ID] = true
	}
	pass := func(active bool, f func(i int, d *models.CoretaxInputInvoice)) {
		for i, d := range docs {
			if got[i] == nil && coretaxActive(d.Status) == active {
				f(i, d)
			}
		}
	}
	byNumber := func(i int, d *models.CoretaxInputInvoice) {
		if p := byTax[d.TaxInvoiceNo]; p != nil && !used[p.ID] {
			claim(i, p, "NO_FAKTUR_PAJAK")
		}
	}
	pass(true, byNumber)
	pass(true, func(i int, d *models.CoretaxInputInvoice) {
		if d.PurchaseID != nil {
			if p := byID[*d.PurchaseID]; p != nil && !used[p.ID] {
				claim(i, p, "MANUAL")
			}
		}
	})
	pass(true, func(i int, d *models.CoretaxInputInvoice) {
		for _, k := range refKeys(d.Reference) {
			for _, p := range byInv[k] {
				if !used[p.ID] && sameSeller(d, p) {
					claim(i, p, "NO_INVOICE")
					return
				}
			}
		}
	})
	pass(false, byNumber) // faktur batal / sudah diganti yang nomornya masih dipakai di pembelian
	// Usulan: penjual sama, nilai sama, tanggal berdekatan. Tidak dianggap cocok sebelum dikonfirmasi.
	pass(true, func(i int, d *models.CoretaxInputInvoice) {
		var best *ctPurchase
		bestDays := 32.0
		for _, p := range purchases {
			if used[p.ID] || p.TaxAmount <= 0 || !near(p.dpp(), d.SalePrice) || !near(p.TaxAmount, d.VAT) || !sameSeller(d, p) {
				continue
			}
			if days := math.Abs(p.Date.Sub(d.TaxDate).Hours() / 24); days < bestDays {
				best, bestDays = p, days
			}
		}
		if best != nil {
			claim(i, best, "USULAN")
		}
	})

	// Satu invoice penjual dengan lebih dari satu faktur pajak aktif
	dup := map[string][]string{}
	dupKey := func(d *models.CoretaxInputInvoice) string {
		k := strings.ToUpper(alnum(d.Reference))
		if k == "" || !coretaxActive(d.Status) {
			return ""
		}
		return d.SellerNPWP + "|" + k
	}
	for _, d := range docs {
		if k := dupKey(d); k != "" {
			dup[k] = append(dup[k], d.TaxInvoiceNo)
		}
	}

	for i, d := range docs {
		r := &ctRow{Key: d.ID.String(), Doc: d, Purchase: got[i], MatchBy: how[i], Issues: []string{}}
		flag := func(msg string) {
			r.Issues = append(r.Issues, msg)
			if r.Status == ctMatch || r.Status == ctFillNo {
				r.Status = ctDiff
			}
		}
		switch {
		case got[i] == nil && !coretaxActive(d.Status):
			r.Status = ctInactive
		case got[i] == nil:
			r.Status = ctNoERP
			r.Issues = append(r.Issues, "Tidak ada di Daftar Faktur Pajak Masukan: pembelian belum diinput atau belum diverifikasi")
		default:
			r.Checks, r.Issues = compareCoretaxDoc(d, got[i])
			r.Status = ctMatch
			if how[i] == "USULAN" {
				r.Status = ctConfirm
				r.Issues = append([]string{"Penjual & nilainya sama, tetapi nomornya belum cocok. Pastikan pembeliannya benar"}, r.Issues...)
			} else if len(r.Issues) == 1 && r.Issues[0] == ctNoteNoTax {
				r.Status = ctFillNo
			} else if len(r.Issues) > 0 {
				r.Status = ctDiff
			}
		}
		if k := dupKey(d); k != "" && len(dup[k]) > 1 {
			for _, no := range dup[k] {
				if no != d.TaxInvoiceNo {
					flag("Faktur ganda: invoice " + d.Reference + " juga punya faktur pajak aktif " + no)
				}
			}
		}
		if !d.IsValid && coretaxActive(d.Status) {
			flag("Coretax menandai faktur ini tidak valid")
		}
		r.Reviewed = d.ReviewedAt != nil && d.ReviewSign == ctSign(d, got[i])
		rows = append(rows, r)
	}
	return rows, used
}

// compareCoretaxDoc membandingkan satu faktur per kolom. issues = hal yang benar-benar tidak sesuai.
func compareCoretaxDoc(d *models.CoretaxInputInvoice, p *ctPurchase) ([]ctCheck, []string) {
	var checks []ctCheck
	issues := []string{}
	add := func(field string, erp, ct any, result, note string) {
		checks = append(checks, ctCheck{Field: field, ERP: erp, Coretax: ct, Result: result, Note: note})
		if result == "beda" {
			issues = append(issues, note)
		}
	}

	if coretaxActive(d.Status) {
		add("Status Faktur", "", d.Status, "ok", "")
	} else {
		add("Status Faktur", "", d.Status, "beda", "Faktur pajak ini sudah dibatalkan/diganti di Coretax, tetapi masih dipakai di pembelian")
	}

	switch {
	case taxNoKey(p.TaxInvoiceNo) == d.TaxInvoiceNo:
		add("No. Faktur Pajak", p.TaxInvoiceNo, d.TaxInvoiceNo, "ok", "")
	case strings.TrimSpace(p.TaxInvoiceNo) == "":
		add("No. Faktur Pajak", "", d.TaxInvoiceNo, "beda", ctNoteNoTax)
	default:
		add("No. Faktur Pajak", p.TaxInvoiceNo, d.TaxInvoiceNo, "beda", "No. Faktur Pajak di pembelian berbeda")
	}

	refOK := false
	inv := strings.ToUpper(alnum(p.PBFInvoiceNo))
	for _, k := range refKeys(d.Reference) {
		refOK = refOK || k == inv
	}
	if refOK {
		add("No. Invoice Supplier", p.PBFInvoiceNo, d.Reference, "ok", "")
	} else {
		add("No. Invoice Supplier", p.PBFInvoiceNo, d.Reference, "info", "Nomornya berbeda, hanya untuk informasi")
	}

	nameOK := sameCompanyName(d.SellerName, p.SupplierName)
	switch n := npwp16(p.SupplierNPWP); {
	case n == "":
		add("NPWP Penjual", "", d.SellerNPWP, "info", "NPWP belum diisi di Daftar Supplier")
	case n == d.SellerNPWP:
		add("NPWP Penjual", n, d.SellerNPWP, "ok", "")
		nameOK = true // NPWP sama sudah cukup, ejaan nama boleh berbeda
	default:
		add("NPWP Penjual", n, d.SellerNPWP, "beda", "NPWP supplier berbeda")
	}
	if nameOK {
		add("Nama Penjual", p.SupplierName, d.SellerName, "ok", "")
	} else {
		add("Nama Penjual", p.SupplierName, d.SellerName, "beda", "Nama supplier berbeda")
	}

	if pd, td := p.Date.Format("2006-01-02"), d.TaxDate.Format("2006-01-02"); pd == td {
		add("Tanggal", pd, td, "ok", "")
	} else {
		add("Tanggal", pd, td, "info", "Tanggal pembelian boleh berbeda dari tanggal faktur pajak")
	}

	money := func(field, label string, erp, ct float64) bool {
		c := ctCheck{Field: field, ERP: erp, Coretax: ct, Result: "ok", Diff: math.Round((erp-ct)*100) / 100}
		if !near(erp, ct) {
			dir := "lebih besar"
			if c.Diff < 0 {
				dir = "lebih kecil"
			}
			c.Result = "beda"
			c.Note = fmt.Sprintf("%s di ERP %s Rp %s", label, dir, idThousand(math.Abs(c.Diff)))
		} else if c.Diff != 0 {
			c.Note = "Selisih pembulatan"
		}
		checks = append(checks, c)
		if c.Result == "beda" && label != "Total" { // total hanya mengulang selisih DPP/PPN
			issues = append(issues, c.Note)
		}
		return c.Result == "ok"
	}
	money("DPP (Harga Jual)", "DPP", p.dpp(), d.SalePrice)
	if d.OtherTaxBase > 0 && !near(d.OtherTaxBase, d.SalePrice) {
		checks = append(checks, ctCheck{Field: "DPP Nilai Lain (11/12)", ERP: math.Round(p.dpp() * 11 / 12), Coretax: d.OtherTaxBase, Result: "info", Note: "Dasar PPN 12% di Coretax, dihitung dari DPP"})
	}
	money("PPN", "PPN", p.TaxAmount, d.VAT)
	money("DPP + PPN", "Total", p.dpp()+p.TaxAmount, d.SalePrice+d.VAT)
	return checks, issues
}

func idThousand(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return s
}

// shouldBeInCoretax: pembelian di Daftar Pajak Masukan (terverifikasi, ber-PPN) yang No. Faktur Pajaknya sudah diinput
// tetapi tidak ada di data Coretax. Yang nomornya belum diinput tidak ikut dicek.
func (p *ctPurchase) shouldBeInCoretax() bool {
	return p.Status == "POSTED" && p.TaxAmount > 0 && strings.TrimSpace(p.TaxInvoiceNo) != ""
}

// ctListed: hanya pembelian yang tampil di Daftar Faktur Pajak Masukan (terverifikasi, ber-PPN atau No. Faktur Pajaknya terisi) yang dicek.
const ctListed = `(purchases.is_verified = true OR purchases.verification_status IN ('APPROVED', 'SELESAI')) AND (purchases.tax_amount > 0 OR COALESCE(purchases.tax_invoice_no,'') <> '')`

// matchCoretaxRange memuat & mencocokkan data dari awal bulan start sampai sebelum end.
func matchCoretaxRange(companyID uuid.UUID, branches []uuid.UUID, start, end time.Time) (rows []*ctRow, ps []*ctPurchase, used map[uuid.UUID]bool, err error) {
	last := end.AddDate(0, -1, 0)

	// Faktur dari bulan di sekitarnya ikut dimuat, agar pembelian yang pasangannya ada di masa lain tidak dianggap kurang
	var docs []*models.CoretaxInputInvoice
	if err = database.DB.Where("company_id = ? AND (period_year*12 + period_month) BETWEEN ? AND ?", companyID, start.Year()*12+int(start.Month())-4, last.Year()*12+int(last.Month())+4).
		Order("tax_date, tax_invoice_no").Find(&docs).Error; err != nil {
		return
	}
	nos := []string{"-"}
	links := []uuid.UUID{uuid.Nil}
	for _, d := range docs {
		nos = append(nos, d.TaxInvoiceNo, strings.TrimPrefix(d.TaxInvoiceNo, "0"))
		if d.PurchaseID != nil {
			links = append(links, *d.PurchaseID)
		}
	}
	if err = database.DB.Raw(`SELECT p.id, p.branch_id, b.name AS branch_name, p.invoice_no, p.date, p.status, p.verification_status, p.pbf_invoice_no, p.tax_invoice_no,
			p.subtotal, p.discount, p.shipping_fee, p.tax_percent, p.tax_amount, p.total_amount, p.supplier_id, s.name AS supplier_name, s.npwp AS supplier_npwp
		FROM purchases p LEFT JOIN suppliers s ON s.id = p.supplier_id LEFT JOIN branches b ON b.id = p.branch_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND p.status <> 'CANCELLED' AND COALESCE(p.verification_status,'') <> 'REJECTED' AND `+strings.ReplaceAll(ctListed, "purchases.", "p.")+`
			AND ((p.date >= ? AND p.date < ?) OR p.id IN ? OR regexp_replace(COALESCE(p.tax_invoice_no,''), '[^0-9]', '', 'g') IN ?)
		ORDER BY p.date, p.invoice_no`, companyID, start.AddDate(0, -4, 0), end.AddDate(0, 4, 0), links, nos).Scan(&ps).Error; err != nil {
		return
	}
	view := map[uuid.UUID]bool{}
	for _, b := range branches {
		view[b] = true
	}
	for _, p := range ps {
		p.CanOpen = view[p.BranchID]
	}

	rows, used = matchCoretax(docs, ps)
	return
}

// loadCoretaxRows menghitung hasil pencocokan satu masa pajak.
func loadCoretaxRows(companyID uuid.UUID, branches []uuid.UUID, year, month int) ([]*ctRow, error) {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, 0)
	all, ps, used, err := matchCoretaxRange(companyID, branches, start, end)
	if err != nil {
		return nil, err
	}
	rows := []*ctRow{}
	for _, r := range all {
		if r.Doc.PeriodYear == year && r.Doc.PeriodMonth == month {
			rows = append(rows, r)
		}
	}
	for _, p := range ps {
		if used[p.ID] || !p.CanOpen || !p.shouldBeInCoretax() || p.Date.Before(start) || !p.Date.Before(end) {
			continue
		}
		rows = append(rows, &ctRow{Key: p.ID.String(), Status: ctNoTax, Purchase: p, Issues: []string{"No. Faktur Pajak sudah diinput, tetapi tidak ada di data Coretax"}})
	}
	rank := map[string]int{ctDiff: 0, ctConfirm: 1, ctFillNo: 2, ctNoTax: 3, ctNoERP: 4, ctMatch: 5, ctInactive: 6}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.needsAction() != b.needsAction() {
			return a.needsAction()
		}
		return rank[a.Status] < rank[b.Status]
	})
	return rows, nil
}

type ctPeriod struct {
	Year       int       `json:"year"`
	Month      int       `json:"month"`
	Count      int       `json:"count"`
	ImportedAt time.Time `json:"imported_at"`
}

func coretaxPeriods(companyID uuid.UUID) []ctPeriod {
	out := []ctPeriod{}
	database.DB.Raw(`SELECT period_year AS year, period_month AS month, COUNT(*) AS count, MAX(imported_at) AS imported_at
		FROM coretax_input_invoices WHERE company_id = ? AND deleted_at IS NULL GROUP BY 1, 2 ORDER BY 1 DESC, 2 DESC`, companyID).Scan(&out)
	return out
}
