package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

// Laporan regulasi farmasi, dihitung dari kartu stok (stock_movements) unit & cabang yang sedang dibuka.
//
//   PBF    : e-Report PBF Kemenkes (triwulan), e-WAS BPOM pemasukan & penyaluran (bulanan),
//            laporan NPP (narkotika, psikotropika, prekursor) & OOT.
//   Apotek : SIPNAP (narkotika & psikotropika, bulanan), prekursor & OOT.
//   Umum   : mutasi persediaan per item, rekap per golongan obat, rekap per cabang.
//
// Kolom mengikuti panduan pelaporan yang beredar. Templat resmi portal (pbf.kemkes.go.id /
// e-was.pom.go.id) bisa berubah; sesuaikan urutan kolom di sini bila templat resmi berbeda.

type RegulatoryReportHandler struct{}

func NewRegulatoryReportHandler() *RegulatoryReportHandler { return &RegulatoryReportHandler{} }

type regReport struct {
	Kind     string          `json:"kind"`
	Title    string          `json:"title"`
	Period   string          `json:"period"`
	Unit     string          `json:"unit"`
	Branches string          `json:"branches"`
	Headers  []string        `json:"headers"`
	Rows     [][]interface{} `json:"rows"`
	Notes    []string        `json:"notes"`
}

var regDrugClassLabel = map[string]string{
	"OBAT_BEBAS": "Obat Bebas", "OBAT_BEBAS_TERBATAS": "Obat Bebas Terbatas", "OBAT_KERAS": "Obat Keras",
	"PSIKOTROPIKA": "Psikotropika", "NARKOTIKA": "Narkotika", "PREKURSOR": "Prekursor", "OOT": "Obat-Obat Tertentu",
	"OBAT_KHUSUS_RS": "Obat Khusus RS", "ALKES": "Alat Kesehatan", "LAINNYA": "Lainnya",
}

func normDrugClass(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	switch s {
	case "KERAS":
		return "OBAT_KERAS"
	case "BEBAS":
		return "OBAT_BEBAS"
	case "BEBAS_TERBATAS":
		return "OBAT_BEBAS_TERBATAS"
	case "":
		return "LAINNYA"
	}
	return s
}

// Jenis sarana penerima (penyaluran) untuk e-Report.
var regFacilityOrder = []string{"APOTEK", "RUMAH_SAKIT", "PUSKESMAS", "KLINIK", "PBF", "TOKO_OBAT", "UMUM"}
var regFacilityLabel = map[string]string{
	"APOTEK": "Apotek", "RUMAH_SAKIT": "Rumah Sakit", "PUSKESMAS": "Puskesmas", "KLINIK": "Klinik",
	"PBF": "PBF Lain", "TOKO_OBAT": "Toko Obat", "UMUM": "Lainnya / Pasien",
}

func normFacility(s string) string {
	s = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", "_"))
	switch s {
	case "APOTEK", "RUMAH_SAKIT", "PUSKESMAS", "KLINIK", "PBF", "TOKO_OBAT":
		return s
	case "RS", "INSTALASI_FARMASI_RS":
		return "RUMAH_SAKIT"
	}
	return "UMUM"
}

// ---------- pengumpulan data ----------

type regMove struct {
	ProductID    uuid.UUID
	WarehouseID  uuid.UUID
	BranchID     uuid.UUID
	DocType      string
	DocNo        string
	MovementType string
	Qty          float64
	CostPerUnit  float64
	BatchNumber  string
	ExpiredDate  *time.Time
	CreatedAt    time.Time
	Notes        string
}

type regProduct struct {
	ID       uuid.UUID
	Code     string
	Name     string
	NIE      string
	Class    string
	UnitName string
}

type regParty struct {
	Name, Address, Type, License, NIB, InvoiceNo string
	IsPBF                                        bool
	Date                                         *time.Time
}

type regCtx struct {
	c         *gin.Context
	companyID uuid.UUID
	start     time.Time
	end       time.Time // eksklusif
	classes   map[string]bool
	products  map[uuid.UUID]*regProduct
}

func parseRegPeriod(c *gin.Context) (time.Time, time.Time, error) {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	if loc == nil {
		loc = time.Local
	}
	s, e := c.Query("start_date"), c.Query("end_date")
	if s == "" || e == "" {
		now := time.Now().In(loc)
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		return first, first.AddDate(0, 1, 0), nil
	}
	st, err := time.ParseInLocation("2006-01-02", s[:min(10, len(s))], loc)
	if err != nil {
		return st, st, fmt.Errorf("tanggal awal tidak valid")
	}
	en, err := time.ParseInLocation("2006-01-02", e[:min(10, len(e))], loc)
	if err != nil {
		return st, en, fmt.Errorf("tanggal akhir tidak valid")
	}
	if en.Before(st) {
		return st, en, fmt.Errorf("tanggal akhir lebih kecil dari tanggal awal")
	}
	return st, en.AddDate(0, 0, 1), nil
}

func newRegCtx(c *gin.Context, defaultClasses []string) (*regCtx, error) {
	st, en, err := parseRegPeriod(c)
	if err != nil {
		return nil, err
	}
	rc := &regCtx{c: c, companyID: c.MustGet("company_id").(uuid.UUID), start: st, end: en, classes: map[string]bool{}}
	list := defaultClasses
	if q := strings.TrimSpace(c.Query("classification")); q != "" && q != "ALL" {
		list = strings.Split(q, ",")
	}
	for _, k := range list {
		rc.classes[normDrugClass(k)] = true
	}
	rc.loadProducts()
	return rc, nil
}

func (rc *regCtx) loadProducts() {
	var rows []struct {
		ID                 uuid.UUID
		Code, Name         string
		BpomNumber         string
		DrugClassification string
		UnitName           string
	}
	database.DB.Table("products p").
		Select("p.id, p.code, p.name, p.bpom_number, p.drug_classification, COALESCE(u.name, '') AS unit_name").
		Joins("LEFT JOIN units u ON u.id = p.base_unit_id").
		Where("p.company_id = ? AND p.deleted_at IS NULL AND p.type = 'BARANG'", rc.companyID).
		Scan(&rows)
	rc.products = map[uuid.UUID]*regProduct{}
	for _, r := range rows {
		cls := normDrugClass(r.DrugClassification)
		if len(rc.classes) > 0 && !rc.classes[cls] {
			continue
		}
		rc.products[r.ID] = &regProduct{ID: r.ID, Code: r.Code, Name: r.Name, NIE: strings.TrimSpace(r.BpomNumber), Class: cls, UnitName: r.UnitName}
	}
}

func (rc *regCtx) productIDs() []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(rc.products))
	for id := range rc.products {
		ids = append(ids, id)
	}
	return ids
}

// movements: mutasi stok pada periode (atau sebelum periode bila before=true) di gudang cabang yang dilihat.
func (rc *regCtx) movements(before bool) []regMove {
	var out []regMove
	ids := rc.productIDs()
	if len(ids) == 0 {
		return out
	}
	q := database.DB.Table("stock_movements").
		Select("product_id, warehouse_id, branch_id, doc_type, doc_no, movement_type, qty, cost_per_unit, batch_number, expired_date, created_at, notes").
		Where("company_id = ? AND deleted_at IS NULL AND product_id IN ?", rc.companyID, ids).
		Scopes(warehouseScope(rc.c, "stock_movements.warehouse_id"))
	if before {
		q = q.Where("created_at < ?", rc.start)
	} else {
		q = q.Where("created_at >= ? AND created_at < ?", rc.start, rc.end).Order("created_at ASC")
	}
	q.Scan(&out)
	return out
}

// parties: pihak lawan transaksi (pelanggan / supplier) per nomor dokumen.
func (rc *regCtx) parties(moves []regMove) map[string]regParty {
	docs := map[string]bool{}
	for _, m := range moves {
		docs[m.DocNo] = true
	}
	list := make([]string, 0, len(docs))
	for d := range docs {
		list = append(list, d)
	}
	out := map[string]regParty{}
	if len(list) == 0 {
		return out
	}
	type custRow struct {
		DocNo, InvoiceNo, Name, Address, City, PharmacyType, SIANumber, OperationalLicenseNumber, NIB string
		Date                                                                                          *time.Time
	}
	custSQL := `SELECT d.doc_no, d.invoice_no, d.date, c.name, c.address, c.city, c.pharmacy_type, c.sia_number, c.operational_license_number, c.nib
		FROM (%s) d JOIN customers c ON c.id = d.customer_id`
	sources := []string{
		"SELECT invoice_no AS doc_no, invoice_no, date, customer_id FROM sales WHERE company_id = @cid AND invoice_no IN @docs",
		"SELECT delivery_order_no AS doc_no, invoice_no, date, customer_id FROM sales WHERE company_id = @cid AND delivery_order_no IN @docs",
		"SELECT order_no AS doc_no, order_no AS invoice_no, date, customer_id FROM sales_orders WHERE company_id = @cid AND order_no IN @docs",
		"SELECT delivery_order_no AS doc_no, order_no AS invoice_no, date, customer_id FROM sales_orders WHERE company_id = @cid AND delivery_order_no IN @docs",
		"SELECT return_no AS doc_no, return_no AS invoice_no, date, customer_id FROM sales_returns WHERE company_id = @cid AND return_no IN @docs",
	}
	args := map[string]interface{}{"cid": rc.companyID, "docs": list}
	for _, src := range sources {
		var rows []custRow
		database.DB.Raw(fmt.Sprintf(custSQL, src), args).Scan(&rows)
		for _, r := range rows {
			if _, ok := out[r.DocNo]; ok {
				continue
			}
			addr := oneLine(r.Address)
			if r.City != "" && !strings.Contains(strings.ToLower(addr), strings.ToLower(r.City)) {
				addr = strings.TrimSpace(addr + ", " + r.City)
			}
			lic := r.SIANumber
			if lic == "" {
				lic = r.OperationalLicenseNumber
			}
			out[r.DocNo] = regParty{Name: r.Name, Address: addr, Type: normFacility(r.PharmacyType), License: lic, NIB: r.NIB, InvoiceNo: r.InvoiceNo, Date: r.Date}
		}
	}
	type supRow struct {
		DocNo, InvoiceNo, Name, Address, PBFLicenseNo string
		IsPBF                                         bool
		Date                                          *time.Time
	}
	supSQL := `SELECT d.doc_no, d.invoice_no, d.date, s.name, s.address, s.is_pbf, s.pbf_license_no
		FROM (%s) d JOIN suppliers s ON s.id = d.supplier_id`
	for _, src := range []string{
		"SELECT invoice_no AS doc_no, COALESCE(NULLIF(pbf_invoice_no, ''), invoice_no) AS invoice_no, date, supplier_id FROM purchases WHERE company_id = @cid AND invoice_no IN @docs",
		"SELECT return_no AS doc_no, return_no AS invoice_no, date, supplier_id FROM purchase_returns WHERE company_id = @cid AND return_no IN @docs",
	} {
		var rows []supRow
		database.DB.Raw(fmt.Sprintf(supSQL, src), args).Scan(&rows)
		for _, r := range rows {
			if _, ok := out[r.DocNo]; ok {
				continue
			}
			t := "INDUSTRI"
			if r.IsPBF {
				t = "PBF"
			}
			out[r.DocNo] = regParty{Name: r.Name, Address: oneLine(r.Address), Type: t, License: r.PBFLicenseNo, InvoiceNo: r.InvoiceNo, IsPBF: r.IsPBF, Date: r.Date}
		}
	}
	return out
}

// ---------- mutasi per item ----------

type regMutation struct {
	Product        *regProduct
	Opening        float64
	InIndustri     float64 // penerimaan dari industri / non-PBF
	InPBF          float64 // penerimaan dari PBF
	InReturn       float64 // retur dari pelanggan
	InOther        float64 // stok awal, barang masuk, transfer masuk, koreksi
	OutBy          map[string]float64
	OutReturn      float64 // retur ke supplier
	OutDestroy     float64 // barang keluar / pemusnahan / rusak
	OutOther       float64 // transfer keluar, koreksi opname
	Closing        float64
	ClosingValue   float64
	lastCostPerQty float64
}

func (m *regMutation) totalIn() float64 { return m.InIndustri + m.InPBF + m.InReturn + m.InOther }
func (m *regMutation) totalOutSales() float64 {
	t := 0.0
	for _, v := range m.OutBy {
		t += v
	}
	return t
}
func (m *regMutation) totalOut() float64 {
	return m.totalOutSales() + m.OutReturn + m.OutDestroy + m.OutOther
}

func signed(m regMove) float64 {
	if m.MovementType == "OUT" {
		return -m.Qty
	}
	return m.Qty
}

func (rc *regCtx) mutations() ([]*regMutation, map[string]regParty) {
	res := map[uuid.UUID]*regMutation{}
	get := func(id uuid.UUID) *regMutation {
		if r, ok := res[id]; ok {
			return r
		}
		r := &regMutation{Product: rc.products[id], OutBy: map[string]float64{}}
		res[id] = r
		return r
	}
	for _, m := range rc.movements(true) {
		get(m.ProductID).Opening += signed(m)
	}
	moves := rc.movements(false)
	parties := rc.parties(moves)
	for _, m := range moves {
		r := get(m.ProductID)
		p, hasParty := parties[m.DocNo]
		switch m.DocType {
		case "PURCHASE":
			if hasParty && p.IsPBF {
				r.InPBF += m.Qty
			} else {
				r.InIndustri += m.Qty
			}
		case "PURCHASE_CANCEL": // pembatalan penerimaan
			if hasParty && p.IsPBF {
				r.InPBF -= m.Qty
			} else {
				r.InIndustri -= m.Qty
			}
		case "SALES_RETURN":
			r.InReturn += m.Qty
		case "SALES_RETURN_VOID":
			r.InReturn -= m.Qty
		case "SALE", "SALE_INVOICE", "SALES_DELIVERY", "SALES_ORDER":
			t := "UMUM"
			if hasParty {
				t = p.Type
			}
			r.OutBy[t] += signed(m) * -1
		case "SALE_VOID": // pembatalan penjualan
			t := "UMUM"
			if hasParty {
				t = p.Type
			}
			r.OutBy[t] -= m.Qty
		case "PURCHASE_RETURN":
			r.OutReturn += m.Qty
		case "PURCHASE_RETURN_REJECT":
			r.OutReturn -= m.Qty
		case "ITEM_OUT":
			r.OutDestroy += m.Qty
		case "ITEM_OUT_VOID": // pembatalan barang keluar
			r.OutDestroy -= m.Qty
		default: // OPENING, ITEM_IN, TRANSFER_IN/OUT, OPNAME, ADJUSTMENT, ASSEMBLY_*
			if m.MovementType == "OUT" {
				r.OutOther += m.Qty
			} else {
				r.InOther += m.Qty
			}
		}
		if m.CostPerUnit > 0 {
			r.lastCostPerQty = m.CostPerUnit
		}
	}
	// Nilai persediaan akhir: harga rata-rata gudang saat ini.
	var costs []struct {
		ProductID uuid.UUID
		AvgCost   float64
	}
	if ids := rc.productIDs(); len(ids) > 0 {
		database.DB.Table("stock_balances").
			Select("product_id, CASE WHEN SUM(qty) <> 0 THEN SUM(qty * avg_cost) / SUM(qty) ELSE MAX(avg_cost) END AS avg_cost").
			Where("product_id IN ?", ids).Scopes(warehouseScope(rc.c, "stock_balances.warehouse_id")).
			Group("product_id").Scan(&costs)
	}
	costMap := map[uuid.UUID]float64{}
	for _, c := range costs {
		costMap[c.ProductID] = c.AvgCost
	}
	list := make([]*regMutation, 0, len(res))
	for id, r := range res {
		if r.Product == nil {
			continue
		}
		r.Closing = r.Opening + r.totalIn() - r.totalOut()
		cost := costMap[id]
		if cost == 0 {
			cost = r.lastCostPerQty
		}
		r.ClosingValue = r.Closing * cost
		list = append(list, r)
	}
	// Item tanpa mutasi tetap ikut (laporan wajib mencantumkan semua item golongan terkait).
	if rc.c.Query("include_idle") != "false" {
		for id, p := range rc.products {
			if _, ok := res[id]; !ok {
				list = append(list, &regMutation{Product: p, OutBy: map[string]float64{}})
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Product.Class != list[j].Product.Class {
			return list[i].Product.Class < list[j].Product.Class
		}
		return list[i].Product.Name < list[j].Product.Name
	})
	return list, parties
}

func nieOrCode(p *regProduct) string {
	if p.NIE != "" {
		return p.NIE
	}
	return p.Code
}

func round4(v float64) float64 {
	return float64(int64(v*10000+0.5*sign(v))) / 10000
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// ---------- pembentuk laporan ----------

func (rc *regCtx) periodLabel() string {
	end := rc.end.AddDate(0, 0, -1)
	return rc.start.Format("02-01-2006") + " s/d " + end.Format("02-01-2006")
}

func buildMutationReport(rc *regCtx, kind string) regReport {
	list, _ := rc.mutations()
	r := regReport{Kind: kind}
	switch kind {
	case "ereport":
		r.Title = "e-Report PBF Kemenkes — Laporan Pengelolaan Obat"
		r.Headers = []string{"No", "Kode Obat (NIE)", "Nama Obat", "Kemasan / Satuan", "Golongan", "Stok Awal",
			"Penerimaan dari Industri", "Penerimaan dari PBF", "Retur dari Sarana"}
		for _, f := range regFacilityOrder {
			r.Headers = append(r.Headers, "Penyaluran ke "+regFacilityLabel[f])
		}
		r.Headers = append(r.Headers, "Retur ke Pemasok", "Pemusnahan / Rusak", "Penyesuaian Lain", "Stok Akhir")
		for i, m := range list {
			row := []interface{}{i + 1, nieOrCode(m.Product), m.Product.Name, m.Product.UnitName, regDrugClassLabel[m.Product.Class],
				round4(m.Opening), round4(m.InIndustri), round4(m.InPBF), round4(m.InReturn)}
			for _, f := range regFacilityOrder {
				row = append(row, round4(m.OutBy[f]))
			}
			row = append(row, round4(m.OutReturn), round4(m.OutDestroy), round4(m.InOther-m.OutOther), round4(m.Closing))
			r.Rows = append(r.Rows, row)
		}
		r.Notes = []string{
			"Periode triwulan: Jan–Mar, Apr–Jun, Jul–Sep, Okt–Des. Batas lapor umumnya tanggal 10 bulan berikutnya.",
			"Kode Obat memakai NIE (Nomor Izin Edar) di master item; item tanpa NIE memakai kode item, lengkapi NIE sebelum upload.",
			"Jenis sarana penerima diambil dari 'Jenis Sarana' di master pelanggan; penerimaan dari PBF/industri dari tanda 'PBF' di master supplier.",
			"Sesuaikan urutan kolom dengan templat terbaru yang diunduh dari pbf.kemkes.go.id bila berbeda.",
		}
	case "sipnap":
		r.Title = "SIPNAP — Laporan Narkotika & Psikotropika Apotek"
		r.Headers = []string{"No", "Kode Obat", "Nama Obat", "Satuan", "Golongan", "Stok Awal", "Pemasukan dari PBF",
			"Pemasukan Lain", "Pengeluaran untuk Resep / Pasien", "Pengeluaran ke Sarana Lain", "Pemusnahan", "Pengeluaran Lain", "Stok Akhir"}
		for i, m := range list {
			toFacility := m.totalOutSales() - m.OutBy["UMUM"]
			r.Rows = append(r.Rows, []interface{}{i + 1, nieOrCode(m.Product), m.Product.Name, m.Product.UnitName, regDrugClassLabel[m.Product.Class],
				round4(m.Opening), round4(m.InPBF + m.InIndustri), round4(m.InReturn + m.InOther), round4(m.OutBy["UMUM"]),
				round4(toFacility), round4(m.OutDestroy), round4(m.OutReturn + m.OutOther), round4(m.Closing)})
		}
		r.Notes = []string{
			"Dilaporkan setiap bulan melalui sipnap.kemkes.go.id paling lambat tanggal 10 bulan berikutnya.",
			"Pengeluaran untuk resep = penjualan ke pasien / pelanggan umum; ke sarana lain = penjualan ke pelanggan berjenis sarana.",
		}
	case "per_golongan":
		r.Title = "Rekap Persediaan per Golongan Obat"
		r.Headers = []string{"Golongan", "Jumlah Item", "Stok Awal", "Total Masuk", "Total Keluar", "Stok Akhir", "Nilai Persediaan Akhir"}
		type agg struct {
			n                              int
			open, in, out, close, closeVal float64
		}
		groups := map[string]*agg{}
		var order []string
		for _, m := range list {
			g, ok := groups[m.Product.Class]
			if !ok {
				g = &agg{}
				groups[m.Product.Class] = g
				order = append(order, m.Product.Class)
			}
			g.n++
			g.open += m.Opening
			g.in += m.totalIn()
			g.out += m.totalOut()
			g.close += m.Closing
			g.closeVal += m.ClosingValue
		}
		var tot agg
		for _, k := range order {
			g := groups[k]
			label := regDrugClassLabel[k]
			if label == "" {
				label = k
			}
			r.Rows = append(r.Rows, []interface{}{label, g.n, round4(g.open), round4(g.in), round4(g.out), round4(g.close), round4(g.closeVal)})
			tot.n += g.n
			tot.open += g.open
			tot.in += g.in
			tot.out += g.out
			tot.close += g.close
			tot.closeVal += g.closeVal
		}
		r.Rows = append(r.Rows, []interface{}{"TOTAL", tot.n, round4(tot.open), round4(tot.in), round4(tot.out), round4(tot.close), round4(tot.closeVal)})
		r.Notes = []string{"Nilai persediaan memakai harga pokok rata-rata gudang saat ini."}
	default: // mutasi
		r.Kind = "mutasi"
		r.Title = "Laporan Mutasi Persediaan per Item"
		r.Headers = []string{"No", "Kode Item", "NIE", "Nama Item", "Golongan", "Satuan", "Stok Awal", "Pembelian",
			"Retur Jual", "Masuk Lain", "Penjualan", "Retur Beli", "Keluar / Musnah", "Keluar Lain", "Stok Akhir", "Nilai Akhir"}
		for i, m := range list {
			r.Rows = append(r.Rows, []interface{}{i + 1, m.Product.Code, m.Product.NIE, m.Product.Name, regDrugClassLabel[m.Product.Class],
				m.Product.UnitName, round4(m.Opening), round4(m.InIndustri + m.InPBF), round4(m.InReturn), round4(m.InOther),
				round4(m.totalOutSales()), round4(m.OutReturn), round4(m.OutDestroy), round4(m.OutOther), round4(m.Closing), round4(m.ClosingValue)})
		}
	}
	return r
}

// e-WAS BPOM: baris per transaksi per batch.
var ewasInType = map[string]string{
	"OPENING": "Stok Awal", "PURCHASE": "Penerimaan", "SALES_RETURN": "Retur", "PURCHASE_RETURN_REJECT": "Retur",
	"ITEM_IN": "Koreksi Stok", "OPNAME": "Koreksi Stok", "TRANSFER_IN": "Koreksi Stok", "SALE_VOID": "Koreksi Stok",
}
var ewasOutType = map[string]string{
	"SALE": "Dalam Negeri", "SALE_INVOICE": "Dalam Negeri", "SALES_DELIVERY": "Dalam Negeri", "SALES_ORDER": "Dalam Negeri",
	"PURCHASE_RETURN": "Retur", "PURCHASE_CANCEL": "Koreksi Stok", "OPNAME": "Koreksi Stok", "TRANSFER_OUT": "Koreksi Stok",
	"ITEM_OUT": "Lainnya", "SALES_RETURN_VOID": "Koreksi Stok", "CARD_FIX": "Koreksi Stok",
}

func buildEwasReport(rc *regCtx, direction string) regReport {
	moves := rc.movements(false)
	parties := rc.parties(moves)
	r := regReport{}
	dateOf := func(m regMove, p regParty, ok bool) string {
		if ok && p.Date != nil {
			return p.Date.Format("2006-01-02")
		}
		return m.CreatedAt.Format("2006-01-02")
	}
	exp := func(m regMove) string {
		if m.ExpiredDate == nil {
			return ""
		}
		return m.ExpiredDate.Format("2006-01-02")
	}
	n := 0
	if direction == "IN" {
		r.Kind, r.Title = "ewas_in", "e-WAS BPOM — Laporan Pemasukan Obat"
		r.Headers = []string{"No", "Jenis Transaksi", "Tanggal Transaksi", "Kode Obat (NIE)", "Nama Obat", "Jumlah", "Satuan",
			"Batch", "Tanggal Expired", "Nomor Faktur", "Sumber", "Alamat Sumber", "Keterangan"}
		for _, m := range moves {
			if m.MovementType != "IN" {
				continue
			}
			p, ok := parties[m.DocNo]
			t := ewasInType[m.DocType]
			if t == "" {
				t = "Koreksi Stok"
			}
			invoice, src, addr := m.DocNo, "", ""
			if ok {
				invoice, src, addr = p.InvoiceNo, p.Name, p.Address
			}
			n++
			prod := rc.products[m.ProductID]
			r.Rows = append(r.Rows, []interface{}{n, t, dateOf(m, p, ok), nieOrCode(prod), prod.Name, round4(m.Qty), prod.UnitName,
				strings.TrimSpace(m.BatchNumber), exp(m), invoice, src, addr, m.DocNo})
		}
	} else {
		r.Kind, r.Title = "ewas_out", "e-WAS BPOM — Laporan Penyaluran Obat"
		r.Headers = []string{"No", "Jenis Distribusi", "Tanggal Distribusi", "Kode Obat (NIE)", "Nama Obat", "Jumlah", "Satuan",
			"Batch", "Tanggal Expired", "Nomor Faktur", "Tujuan", "Jenis Sarana Tujuan", "No. Izin Sarana", "Alamat Tujuan", "Keterangan"}
		for _, m := range moves {
			if m.MovementType != "OUT" {
				continue
			}
			p, ok := parties[m.DocNo]
			t := ewasOutType[m.DocType]
			if t == "" {
				t = "Lainnya"
			}
			invoice, dest, kind, lic, addr := m.DocNo, "", "", "", ""
			if ok {
				invoice, dest, lic, addr = p.InvoiceNo, p.Name, p.License, p.Address
				kind = regFacilityLabel[p.Type]
				if kind == "" {
					kind = p.Type
				}
			}
			n++
			prod := rc.products[m.ProductID]
			r.Rows = append(r.Rows, []interface{}{n, t, dateOf(m, p, ok), nieOrCode(prod), prod.Name, round4(m.Qty), prod.UnitName,
				strings.TrimSpace(m.BatchNumber), exp(m), invoice, dest, kind, lic, addr, m.DocNo})
		}
	}
	r.Notes = []string{
		"e-WAS dilaporkan per bulan (umumnya paling lambat tanggal 10 bulan berikutnya); bulan tanpa transaksi tetap wajib dilaporkan nihil.",
		"Format tanggal YYYY-MM-DD; batch tanpa spasi di awal/akhir; Kode Obat harus NIE aktif yang terdaftar di master data e-WAS.",
		"Pilihan Jenis Transaksi/Distribusi mengikuti dropdown templat BPOM (Stok Awal, Penerimaan, Koreksi Stok, Retur, Recall / Dalam Negeri, Ekspor, Retur, Lainnya).",
		"Salin isi kolom ke templat Excel resmi yang diunduh dari e-was.pom.go.id bila urutan kolom berbeda.",
	}
	if len(r.Rows) == 0 {
		r.Notes = append([]string{"Tidak ada transaksi pada periode ini: kirim sebagai LAPORAN NIHIL di portal e-WAS."}, r.Notes...)
	}
	return r
}

// Rekap per cabang (khusus Owner dengan "Semua Cabang", atau cabang aktif).
func buildBranchReport(rc *regCtx) regReport {
	r := regReport{Kind: "per_cabang", Title: "Rekap Penjualan & Pembelian per Cabang"}
	r.Headers = []string{"Kode Cabang", "Nama Cabang", "Jumlah Faktur Jual", "Total Penjualan", "Retur Penjualan",
		"Penjualan Bersih", "Total Pembelian", "Piutang Berjalan", "Hutang Berjalan", "Nilai Persediaan"}
	ids := viewBranchIDs(rc.c)
	var branches []models.Branch
	database.DB.Where("id IN ?", ids).Order("is_head_office DESC, name ASC").Find(&branches)
	var tot [8]float64
	for _, b := range branches {
		var s struct {
			N         int64
			Total     float64
			Remaining float64
		}
		database.DB.Table("sales").Select("COUNT(*) FILTER (WHERE NOT is_opening) AS n, COALESCE(SUM(total_amount) FILTER (WHERE NOT is_opening),0) AS total, COALESCE(SUM(remaining_amount),0) AS remaining").
			Where("company_id = ? AND branch_id = ? AND deleted_at IS NULL AND status NOT IN ('DRAFT','CANCELLED') AND date >= ? AND date < ?", rc.companyID, b.ID, rc.start, rc.end).
			Scan(&s)
		var ret float64
		database.DB.Table("sales_returns").Select("COALESCE(SUM(total_amount),0)").
			Where("company_id = ? AND branch_id = ? AND deleted_at IS NULL AND status NOT IN ('DRAFT','DITOLAK') AND date >= ? AND date < ?", rc.companyID, b.ID, rc.start, rc.end).
			Scan(&ret)
		var p struct {
			Total     float64
			Remaining float64
		}
		database.DB.Table("purchases").Select("COALESCE(SUM(total_amount) FILTER (WHERE NOT is_opening),0) AS total, COALESCE(SUM(remaining_amount),0) AS remaining").
			Where("company_id = ? AND branch_id = ? AND deleted_at IS NULL AND status NOT IN ('DRAFT','CANCELLED') AND date >= ? AND date < ?", rc.companyID, b.ID, rc.start, rc.end).
			Scan(&p)
		var stock float64
		database.DB.Table("stock_balances sb").Select("COALESCE(SUM(sb.qty * sb.avg_cost),0)").
			Joins("JOIN warehouses w ON w.id = sb.warehouse_id").Where("w.branch_id = ?", b.ID).Scan(&stock)
		vals := []float64{float64(s.N), s.Total, ret, s.Total - ret, p.Total, s.Remaining, p.Remaining, stock}
		for i, v := range vals {
			tot[i] += v
		}
		r.Rows = append(r.Rows, []interface{}{b.Code, b.Name, s.N, s.Total, ret, s.Total - ret, p.Total, s.Remaining, p.Remaining, round4(stock)})
	}
	r.Rows = append(r.Rows, []interface{}{"", "TOTAL", tot[0], tot[1], tot[2], tot[3], tot[4], tot[5], tot[6], round4(tot[7])})
	r.Notes = []string{"Piutang/hutang berjalan = sisa tagihan faktur pada periode ini. Nilai persediaan = saldo stok saat ini."}
	if len(ids) == 1 && isOwnerCtx(rc.c) {
		r.Notes = append(r.Notes, "Pilih \"Semua Cabang\" di tombol unit (kanan atas) untuk melihat seluruh cabang.")
	}
	return r
}

func (h *RegulatoryReportHandler) build(c *gin.Context) (regReport, bool) {
	kind := c.DefaultQuery("kind", "mutasi")
	var defaults []string
	switch kind {
	case "sipnap":
		defaults = []string{"NARKOTIKA", "PSIKOTROPIKA"}
	case "npp":
		defaults = []string{"NARKOTIKA", "PSIKOTROPIKA", "PREKURSOR"}
	case "oot":
		defaults = []string{"OOT", "PREKURSOR"}
	case "ereport", "ewas_in", "ewas_out":
		defaults = []string{"OBAT_BEBAS", "OBAT_BEBAS_TERBATAS", "OBAT_KERAS", "PSIKOTROPIKA", "NARKOTIKA", "PREKURSOR", "OOT", "OBAT_KHUSUS_RS"}
	}
	rc, err := newRegCtx(c, defaults)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return regReport{}, false
	}
	var rep regReport
	switch kind {
	case "ewas_in":
		rep = buildEwasReport(rc, "IN")
	case "ewas_out":
		rep = buildEwasReport(rc, "OUT")
	case "per_cabang":
		rep = buildBranchReport(rc)
	case "npp":
		rep = buildMutationReport(rc, "ereport")
		rep.Kind, rep.Title = "npp", "Laporan Narkotika, Psikotropika & Prekursor (NPP) — Bulanan"
		rep.Notes = append([]string{"Laporan NPP PBF disampaikan setiap bulan, paling lambat tanggal 10 bulan berikutnya."}, rep.Notes[1:]...)
	case "oot":
		rep = buildMutationReport(rc, "mutasi")
		rep.Kind, rep.Title = "oot", "Laporan Obat-Obat Tertentu (OOT) & Prekursor"
	default:
		rep = buildMutationReport(rc, kind)
	}
	var company models.Company
	database.DB.Select("name").First(&company, "id = ?", rc.companyID)
	rep.Unit = company.Name
	rep.Period = rc.periodLabel()
	var names []string
	database.DB.Model(&models.Branch{}).Where("id IN ?", viewBranchIDs(c)).Order("name").Pluck("name", &names)
	rep.Branches = strings.Join(names, ", ")
	if rep.Rows == nil {
		rep.Rows = [][]interface{}{}
	}
	return rep, true
}

// GetRegulatoryReport: GET /reports/regulatory?kind=...&start_date=YYYY-MM-DD&end_date=YYYY-MM-DD&classification=A,B
func (h *RegulatoryReportHandler) GetRegulatoryReport(c *gin.Context) {
	rep, ok := h.build(c)
	if !ok {
		return
	}
	utils.SendSuccess(c, rep.Title, rep)
}

// ExportRegulatoryXLSX: file .xlsx siap salin / upload. Baris pertama = header kolom (tanpa judul) agar mudah
// ditempel ke templat portal; informasi periode ada di sheet "Info".
func (h *RegulatoryReportHandler) ExportRegulatoryXLSX(c *gin.Context) {
	rep, ok := h.build(c)
	if !ok {
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Laporan"
	f.SetSheetName("Sheet1", sheet)
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E2EFDA"}, Pattern: 1},
		Border: []excelize.Border{{Type: "bottom", Color: "#999999", Style: 1}}})
	for i, hdr := range rep.Headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, hdr)
		f.SetCellStyle(sheet, cell, cell, head)
		col, _ := excelize.ColumnNumberToName(i + 1)
		width := float64(len(hdr)) + 4
		if width < 12 {
			width = 12
		}
		f.SetColWidth(sheet, col, col, width)
	}
	for r, row := range rep.Rows {
		for i, v := range row {
			cell, _ := excelize.CoordinatesToCellName(i+1, r+2)
			f.SetCellValue(sheet, cell, v)
		}
	}
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})

	info := "Info"
	f.NewSheet(info)
	lines := [][]string{{"Laporan", rep.Title}, {"Unit Usaha", rep.Unit}, {"Cabang", rep.Branches}, {"Periode", rep.Period},
		{"Dicetak", time.Now().Format("2006-01-02 15:04")}}
	for _, n := range rep.Notes {
		lines = append(lines, []string{"Catatan", n})
	}
	for i, l := range lines {
		f.SetCellValue(info, fmt.Sprintf("A%d", i+1), l[0])
		f.SetCellValue(info, fmt.Sprintf("B%d", i+1), l[1])
	}
	f.SetColWidth(info, "A", "A", 14)
	f.SetColWidth(info, "B", "B", 110)

	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat file Excel", err.Error())
		return
	}
	name := fmt.Sprintf("%s_%s_%s.xlsx", rep.Kind, rc2file(rep.Unit), strings.ReplaceAll(c.Query("start_date"), "-", ""))
	c.Header("Content-Disposition", "attachment; filename=\""+name+"\"")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// oneLine: alamat multi-baris jadi satu baris (sel Excel / CSV portal).
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func rc2file(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
