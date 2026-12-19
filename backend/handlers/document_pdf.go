package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"github.com/jung-kurt/gofpdf"
)

// PDF dokumen yang dikirim lewat WhatsApp. Selalu dibuat server dari data tersimpan (bukan dari browser),
// supaya isinya sama dengan transaksi di ERP.

const (
	docSale     = "FAKTUR_JUAL"
	docPurchase = "FAKTUR_BELI"
	docSP       = "SP"
)

type outDoc struct {
	No, Title, FileName string
	Party, Phone        string
	Caption             string
	Warnings            []string
	PDF                 []byte
}

// Data resmi PT Berkat Jaya Pharma yang belum punya kolom di Pengaturan Perusahaan.
const bjpLicense = "81201151705760001"

func isBJP(co *models.Company) bool {
	return strings.Contains(strings.ToUpper(co.Name), "BERKAT JAYA PHARMA")
}

// unitAtBranch: identitas unit untuk dokumen + nomor izinnya (SIA / Izin PBF, sudah berlabel).
// Apotek memakai data cabang (alamat, telepon, apoteker) bila diisi; PBF memakai Pengaturan Perusahaan.
func unitAtBranch(db *gorm.DB, co *models.Company, branchID uuid.UUID) (models.Company, string) {
	u := *co
	var br models.Branch
	db.Where("id = ? AND company_id = ?", branchID, co.ID).Limit(1).Find(&br)
	if u.BusinessType == "PBF" {
		switch {
		case br.LicenseNo != "":
			return u, "Izin PBF: " + br.LicenseNo
		case isBJP(co):
			return u, "Izin PBF: " + bjpLicense
		}
		return u, ""
	}
	if br.Address != "" {
		u.Address = br.Address
	}
	if br.Phone != "" {
		u.Phone = br.Phone
	}
	if br.PharmacistName != "" {
		u.APJName, u.APJSIPA = br.PharmacistName, br.PharmacistSIPA
	}
	if br.LicenseNo != "" {
		return u, "SIA: " + br.LicenseNo
	}
	return u, ""
}

// unitPrintInfo: kop faktur sesuai unit usaha. Rekening bank & sertifikat CDOB hanya milik PT Berkat Jaya Pharma.
func unitPrintInfo(db *gorm.DB, co *models.Company, branchID uuid.UUID) gin.H {
	u, license := unitAtBranch(db, co, branchID)
	info := gin.H{"name": u.Name, "address": u.Address, "phone": "Telp: " + dashIf(u.Phone), "npwp": "NPWP: " + dashIf(u.TaxNumber),
		"pharmacist": gin.H{"name": u.APJName, "sipa": "SIPA: " + dashIf(u.APJSIPA)}}
	if license != "" {
		info["pbf_license"] = license
	}
	if isBJP(co) {
		info["cdob_cert"] = "Sertifikat CDOB: CDOB2352/R/4-59333/01/2025"
		info["bank_accounts"] = []string{
			"Rekening Bank MANDIRI PT. BERKAT JAYA PHARMA no.rek 146-00-1236866-3",
			"Rekening Bank BRI PT. BERKAT JAYA PHARMA no.rek 0071-01-002042-56-2",
			"Rekening Bank BCA PT. BERKAT JAYA PHARMA no.rek 6465337900",
		}
	}
	return info
}

type pdfDoc struct {
	*gofpdf.Fpdf
	tr func(string) string
}

func newPDF() *pdfDoc {
	p := gofpdf.New("P", "mm", "A4", "")
	d := &pdfDoc{p, p.UnicodeTranslatorFromDescriptor("")}
	p.SetMargins(12, 12, 12)
	p.SetAutoPageBreak(true, 12)
	p.AliasNbPages("")
	p.SetFooterFunc(func() {
		p.SetY(-9)
		p.SetFont("Arial", "I", 7)
		p.CellFormat(0, 4, fmt.Sprintf("Halaman %d dari {nb}", p.PageNo()), "", 0, "R", false, 0, "")
	})
	p.AddPage()
	return d
}

func (d *pdfDoc) bytes() ([]byte, error) {
	var b bytes.Buffer
	err := d.Output(&b)
	return b.Bytes(), err
}

func (d *pdfDoc) line(h float64, s, align string) { d.MultiCell(0, h, d.tr(s), "", align, false) }

func (d *pdfDoc) pair(x, lw, w float64, k, v string) {
	d.SetX(x)
	d.CellFormat(lw, 4.6, d.tr(k), "", 0, "L", false, 0, "")
	d.MultiCell(w-lw, 4.6, d.tr(": "+dashIf(strings.TrimSpace(v))), "", "L", false)
}

type pdfCol struct {
	title string
	w     float64
	align string
}

var invoiceCols = []pdfCol{{"No", 8, "C"}, {"Nama Item", 54, "L"}, {"Batch / ED", 32, "L"}, {"Jml", 13, "R"}, {"Satuan", 17, "C"}, {"Harga", 21, "R"}, {"Pot", 18, "R"}, {"Total", 23, "R"}}

// table: baris dengan teks yang otomatis turun baris; judul kolom diulang di halaman baru.
func (d *pdfDoc) table(cols []pdfCol, rows [][]string) {
	const lh = 4.4
	head := func() {
		d.SetFont("Arial", "B", 8)
		d.SetFillColor(238, 242, 246)
		for _, c := range cols {
			d.CellFormat(c.w, 6.5, d.tr(c.title), "1", 0, "C", true, 0, "")
		}
		d.Ln(-1)
		d.SetFont("Arial", "", 8)
	}
	head()
	_, pageH := d.GetPageSize()
	left, _, _, bottom := d.GetMargins()
	for _, r := range rows {
		n := 1
		cells := make([][]string, len(cols))
		for i, c := range cols {
			for _, b := range d.SplitLines([]byte(d.tr(r[i])), c.w-1) {
				cells[i] = append(cells[i], string(b))
			}
			n = max(n, len(cells[i]))
		}
		h := float64(n)*lh + 1
		if d.GetY()+h > pageH-bottom-2 {
			d.AddPage()
			head()
		}
		y, x := d.GetY(), left
		for i, c := range cols {
			d.Rect(x, y, c.w, h, "D")
			for j, t := range cells[i] {
				d.SetXY(x, y+0.5+float64(j)*lh)
				d.CellFormat(c.w, lh, t, "", 0, c.align, false, 0, "")
			}
			x += c.w
		}
		d.SetXY(left, y+h)
	}
}

// room: pindah halaman bila sisa tempat kurang dari h mm (blok tanda tangan / total tidak terpotong).
func (d *pdfDoc) room(h float64) {
	_, pageH := d.GetPageSize()
	if d.GetY()+h > pageH-14 {
		d.AddPage()
	}
}

func (d *pdfDoc) totals(rows [][2]string) {
	d.Ln(2)
	d.room(float64(len(rows))*5 + 4)
	for i, r := range rows {
		b, border := "", ""
		if i == len(rows)-1 {
			b, border = "B", "T"
		}
		d.SetFont("Arial", b, 9)
		d.SetX(112)
		d.CellFormat(48, 5, d.tr(r[0]), border, 0, "L", false, 0, "")
		d.CellFormat(38, 5, r[1], border, 1, "R", false, 0, "")
	}
}

func num2(v float64) string {
	s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64)
	w, f := s[:len(s)-3], s[len(s)-2:]
	var b strings.Builder
	if v < 0 {
		b.WriteByte('-')
	}
	for i, ch := range w {
		if i > 0 && (len(w)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	return b.String() + "," + f
}

func batchED(batch string, ed *time.Time) string {
	if ed == nil {
		return dashIf(batch)
	}
	return dashIf(batch) + " / " + ed.Format("01-2006")
}

func percents(v ...float64) string {
	var p []string
	for _, x := range v {
		if x > 0 {
			p = append(p, trimNum(x)+"%")
		}
	}
	if len(p) == 0 {
		return ""
	}
	return " (" + strings.Join(p, " + ") + ")"
}

func safeFile(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>| `, r) || r < 32 {
			return '-'
		}
		return r
	}, s)
}

func greeting(name string) string { return "Yth. " + name + ",\n" }

func pdfErr(err error) error {
	if err == nil {
		return nil
	}
	return errors.New("Gagal membuat PDF")
}

// buildDoc membuat satu dokumen. Kesalahan yang dikembalikan aman ditampilkan ke pengguna.
func buildDoc(kind string, companyID, id uuid.UUID, supplierID *uuid.UUID) (*outDoc, error) {
	var co models.Company
	if database.DB.First(&co, "id = ?", companyID).Error != nil {
		return nil, errors.New("Unit usaha tidak ditemukan")
	}
	switch kind {
	case docSale:
		return saleDoc(&co, id)
	case docPurchase:
		return purchaseDoc(&co, id)
	case docSP:
		return spDoc(&co, id, supplierID)
	}
	return nil, errors.New("Jenis dokumen tidak dikenal")
}

func saleDoc(co *models.Company, id uuid.UUID) (*outDoc, error) {
	var s models.Sale
	if database.DB.Where("id = ? AND company_id = ?", id, co.ID).Preload("Customer").Preload("SalesRep").Preload("Items.Product").Preload("Items.Unit").First(&s).Error != nil {
		return nil, errors.New("Faktur penjualan tidak ditemukan")
	}
	if isCancelledStatus(s.Status) {
		return nil, errors.New("Faktur " + s.InvoiceNo + " sudah dibatalkan, tidak bisa dikirim")
	}
	info := unitPrintInfo(database.DB, co, s.BranchID)
	str := func(k string) string { v, _ := info[k].(string); return v }
	party, phone, addr, npwp := "UMUM", "", "", ""
	if s.Customer != nil {
		party, phone, addr, npwp = s.Customer.Name, s.Customer.Phone, strings.Trim(s.Customer.Address+", "+s.Customer.City, ", "), s.Customer.NPWP
	}

	d := newPDF()
	d.SetFont("Arial", "B", 14)
	d.line(7, "FAKTUR PENJUALAN", "L")
	d.SetFont("Arial", "B", 10)
	d.line(5, str("name"), "L")
	d.SetFont("Arial", "", 8)
	for _, k := range []string{"address", "pbf_license", "phone", "npwp"} {
		if t := str(k); t != "" {
			d.line(4, t, "L")
		}
	}
	d.Ln(2)
	d.Line(12, d.GetY(), 198, d.GetY())
	d.Ln(2)
	y := d.GetY()
	rep, due := "-", "-"
	if s.SalesRep != nil {
		rep = s.SalesRep.Name
	}
	if !s.DueDate.IsZero() {
		due = s.DueDate.Format("02-01-2006")
	}
	d.SetFont("Arial", "", 9)
	d.pair(12, 26, 85, "No. Faktur", s.InvoiceNo)
	d.pair(12, 26, 85, "Tanggal", s.Date.Format("02-01-2006"))
	d.pair(12, 26, 85, "Jatuh Tempo", due)
	d.pair(12, 26, 85, "Sales", rep)
	yl := d.GetY()
	d.SetXY(105, y)
	d.pair(105, 22, 93, "Kepada Yth.", party)
	d.pair(105, 22, 93, "Alamat", addr)
	d.pair(105, 22, 93, "NPWP", npwp)
	d.SetY(math.Max(yl, d.GetY()) + 3)

	rows := [][]string{}
	for i, it := range s.Items {
		name, unit := "-", "-"
		if it.Product != nil {
			name = it.Product.Name
			switch it.Product.DrugClassification {
			case "PREKURSOR", "NARKOTIKA", "PSIKOTROPIKA", "OOT":
				name += " (" + it.Product.DrugClassification + ")"
			}
		}
		if it.Unit != nil {
			unit = it.Unit.Name
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), name, batchED(it.BatchNumber, it.ExpiredDate), trimNum(it.Qty), unit, num2(it.UnitPrice), num2(it.Discount), num2(it.TotalAmount)})
	}
	d.table(invoiceCols, rows)
	tax := "Pajak"
	if s.TaxPercent > 0 {
		tax += " " + trimNum(s.TaxPercent) + "%"
		if s.TaxInclude {
			tax += " (termasuk)"
		}
	}
	tot := [][2]string{{"Sub Total", num2(s.Subtotal)}, {"Potongan" + percents(s.DiscountPercent, s.NotaDiscountPercent), num2(s.Discount)}, {tax, num2(s.TaxAmount)}}
	if s.ShippingFee > 0 {
		tot = append(tot, [2]string{"Ongkos Kirim", num2(s.ShippingFee)})
	}
	d.totals(append(tot, [2]string{"Total Akhir", num2(s.TotalAmount)}))
	d.Ln(2)
	d.SetFont("Arial", "", 8)
	if t := strings.TrimSpace(s.Notes); t != "" {
		d.line(4, "Keterangan: "+t, "L")
	}
	if banks, _ := info["bank_accounts"].([]string); len(banks) > 0 {
		d.room(20)
		d.Ln(1)
		d.line(4, "Pembayaran ke:", "L")
		for _, b := range banks {
			d.line(4, b, "L")
		}
	}
	if ph, _ := info["pharmacist"].(gin.H); ph["name"] != "" {
		d.Ln(2)
		d.line(4, fmt.Sprintf("Apoteker Penanggung Jawab: %v  %v", ph["name"], ph["sipa"]), "L")
	}
	if t := str("cdob_cert"); t != "" {
		d.line(4, t, "L")
	}

	out := &outDoc{No: s.InvoiceNo, Title: "Faktur Penjualan", Party: party, Phone: phone, FileName: "Faktur-" + safeFile(s.InvoiceNo) + ".pdf"}
	out.Caption = greeting(party) + fmt.Sprintf("Berikut faktur penjualan *%s* tanggal %s senilai *%s*.", s.InvoiceNo, s.Date.Format("02-01-2006"), formatRp(s.TotalAmount))
	if s.RemainingAmount > 0.5 {
		out.Caption += fmt.Sprintf("\nSisa tagihan: *%s*, jatuh tempo %s.", formatRp(s.RemainingAmount), due)
	}
	out.Caption += "\n\nTerima kasih.\n" + co.Name
	var err error
	out.PDF, err = d.bytes()
	return out, pdfErr(err)
}

func purchaseDoc(co *models.Company, id uuid.UUID) (*outDoc, error) {
	var p models.Purchase
	if database.DB.Where("id = ? AND company_id = ?", id, co.ID).Preload("Supplier").Preload("PurchaseOrder").Preload("Items.Product").Preload("Items.Unit").First(&p).Error != nil {
		return nil, errors.New("Faktur pembelian tidak ditemukan")
	}
	if isCancelledStatus(p.Status) {
		return nil, errors.New("Faktur pembelian " + p.InvoiceNo + " sudah dibatalkan, tidak bisa dikirim")
	}
	party, phone, addr, po := "-", "", "", "-"
	if p.Supplier != nil {
		party, phone, addr = p.Supplier.Name, p.Supplier.Phone, strings.Trim(p.Supplier.Address+", "+p.Supplier.City, ", ")
	}
	if p.PurchaseOrder != nil {
		po = p.PurchaseOrder.OrderNo
	}
	d := newPDF()
	d.SetFont("Arial", "B", 14)
	d.line(7, "FAKTUR PEMBELIAN", "L")
	d.SetFont("Arial", "B", 10)
	d.line(5, co.Name, "L")
	d.SetFont("Arial", "", 8)
	d.line(4, dashIf(co.Address), "L")
	d.line(4, "Telp: "+dashIf(co.Phone)+"   NPWP: "+dashIf(co.TaxNumber), "L")
	d.Ln(2)
	d.Line(12, d.GetY(), 198, d.GetY())
	d.Ln(2)
	y := d.GetY()
	d.SetFont("Arial", "", 9)
	d.pair(12, 34, 90, "No. Transaksi", p.InvoiceNo)
	d.pair(12, 34, 90, "No. Faktur Supplier", p.PBFInvoiceNo)
	d.pair(12, 34, 90, "No. Pesanan", po)
	d.pair(12, 34, 90, "Tanggal", p.Date.Format("02-01-2006"))
	d.pair(12, 34, 90, "Jatuh Tempo", p.DueDate.Format("02-01-2006"))
	yl := d.GetY()
	d.SetXY(108, y)
	d.pair(108, 18, 90, "Supplier", party)
	d.pair(108, 18, 90, "Alamat", addr)
	d.SetY(math.Max(yl, d.GetY()) + 3)
	rows := [][]string{}
	for i, it := range p.Items {
		name, unit := "-", "-"
		if it.Product != nil {
			name = it.Product.Name
		}
		if it.Unit != nil {
			unit = it.Unit.Name
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), name, batchED(it.BatchNumber, it.ExpiredDate), trimNum(it.Qty), unit, num2(it.UnitPrice), num2(it.Discount), num2(it.TotalAmount)})
	}
	d.table(invoiceCols, rows)
	tax := "Pajak"
	if p.TaxPercent > 0 {
		tax += " " + trimNum(p.TaxPercent) + "%"
	}
	tot := [][2]string{{"Sub Total", num2(p.Subtotal)}, {"Potongan" + percents(p.DiscountPercent, p.NotaDiscountPercent), num2(p.Discount)}, {tax, num2(p.TaxAmount)}}
	if p.ShippingFee > 0 {
		tot = append(tot, [2]string{"Ongkos Kirim", num2(p.ShippingFee)})
	}
	d.totals(append(tot, [2]string{"Total Akhir", num2(p.TotalAmount)}))
	if t := strings.TrimSpace(p.Notes); t != "" {
		d.Ln(2)
		d.SetFont("Arial", "", 8)
		d.line(4, "Keterangan: "+t, "L")
	}

	out := &outDoc{No: p.InvoiceNo, Title: "Faktur Pembelian", Party: party, Phone: phone, FileName: "Faktur-Pembelian-" + safeFile(p.InvoiceNo) + ".pdf"}
	ref := ""
	if p.PBFInvoiceNo != "" {
		ref = " (faktur supplier " + p.PBFInvoiceNo + ")"
	}
	out.Caption = greeting(party) + fmt.Sprintf("Berikut faktur pembelian *%s*%s tanggal %s senilai *%s*.\n\nTerima kasih.\n%s", p.InvoiceNo, ref, p.Date.Format("02-01-2006"), formatRp(p.TotalAmount), co.Name)
	if p.Status != "POSTED" {
		out.Warnings = append(out.Warnings, "Faktur ini belum disetujui Admin, isinya masih bisa berubah.")
	}
	var err error
	out.PDF, err = d.bytes()
	return out, pdfErr(err)
}

var spTitles = map[string]string{
	"PREKURSOR": "SURAT PESANAN OBAT PREKURSOR FARMASI", "OOT": "SURAT PESANAN OBAT-OBAT TERTENTU",
	"NARKOTIKA": "SURAT PESANAN NARKOTIKA", "PSIKOTROPIKA": "SURAT PESANAN PSIKOTROPIKA",
}

// spNumber mengikuti penomoran pada tampilan Dokumen SP: satu nomor, dengan akhiran -A, -B, ... bila lebih dari satu supplier.
func spNumber(po *models.PurchaseOrder, idx, groups int) string {
	suffix := ""
	if groups > 1 {
		suffix = "-" + string(rune('A'+idx%26))
	}
	if n := strings.TrimSpace(po.SPNumber); n != "" {
		return n + suffix
	}
	parts := strings.Split(po.OrderNo, "/")
	seq, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		seq = 1
	}
	return fmt.Sprintf("%d%s/BJP/%d/%s", seq, suffix, int(po.Date.Month()), po.Date.Format("06"))
}

func spDoc(co *models.Company, id uuid.UUID, supplierID *uuid.UUID) (*outDoc, error) {
	var po models.PurchaseOrder
	if database.DB.Where("id = ? AND company_id = ?", id, co.ID).Preload("Supplier").Preload("Items.Product").Preload("Items.Unit").Preload("Items.Supplier").First(&po).Error != nil {
		return nil, errors.New("Pesanan pembelian tidak ditemukan")
	}
	if isCancelledStatus(po.Status) {
		return nil, errors.New("Pesanan " + po.OrderNo + " sudah dibatalkan, tidak bisa dikirim")
	}
	// Kelompokkan per supplier, urutan sama dengan tampilan
	type group struct {
		sup   *models.Supplier
		id    uuid.UUID
		items []models.PurchaseOrderItem
	}
	var groups []*group
	for _, it := range po.Items {
		sid, sup := po.SupplierID, po.Supplier
		if it.SupplierID != nil && *it.SupplierID != uuid.Nil {
			sid = *it.SupplierID
			if it.Supplier != nil {
				sup = it.Supplier
			}
		}
		var g *group
		for _, x := range groups {
			if x.id == sid {
				g = x
			}
		}
		if g == nil {
			g = &group{sup: sup, id: sid}
			groups = append(groups, g)
		}
		g.items = append(g.items, it)
	}
	if len(groups) == 0 {
		return nil, errors.New("Pesanan " + po.OrderNo + " belum punya barang")
	}
	idx := 0
	if supplierID != nil {
		idx = -1
		for i, g := range groups {
			if g.id == *supplierID {
				idx = i
			}
		}
		if idx < 0 {
			return nil, errors.New("Supplier tidak ada di pesanan ini")
		}
	} else if len(groups) > 1 {
		return nil, errors.New("Pesanan ini untuk beberapa supplier. Pilih lembar SP suppliernya dulu.")
	}
	g := groups[idx]
	if g.sup == nil {
		return nil, errors.New("Supplier tidak ditemukan")
	}
	no := spNumber(&po, idx, len(groups))

	tpl := strings.ToUpper(dashIf(po.SPType))
	var master string
	database.DB.Raw("SELECT form_template FROM sp_types WHERE company_id = ? AND upper(code) = ? AND deleted_at IS NULL LIMIT 1", co.ID, tpl).Scan(&master)
	if master != "" {
		tpl = strings.ToUpper(master)
	}
	title := spTitles[tpl]
	special := title != ""
	if !special {
		title = "SURAT PESANAN"
	}
	// Kop sama dengan tampilan Dokumen SP
	unit, izin := unitAtBranch(database.DB, co, po.BranchID)
	name, addr := unit.Name, unit.Address
	contact, license := "Telp: "+dashIf(unit.Phone), "NPWP: "+dashIf(unit.TaxNumber)
	if izin != "" {
		license += "  |  " + izin
	}
	city := ""
	if isBJP(co) {
		city = "Pontianak, "
	}
	apj, sipa := poPharmacist(&unit, po.APJName, po.APJSIPANo)

	d := newPDF()
	d.SetFont("Times", "B", 15)
	d.line(7, name, "C")
	d.SetFont("Arial", "", 8.5)
	for _, t := range []string{addr, contact, license} {
		d.line(4, dashIf(t), "C")
	}
	d.Ln(1.5)
	d.SetLineWidth(0.6)
	d.Line(12, d.GetY(), 198, d.GetY())
	d.SetLineWidth(0.2)
	d.Ln(4)
	d.SetFont("Arial", "B", 12)
	d.line(6, title, "C")
	d.SetFont("Arial", "", 9.5)
	d.line(5, "SP No. "+no, "C")
	d.Ln(3)
	d.SetFont("Arial", "", 9)
	if special {
		d.line(5, "Yang bertanda tangan di bawah ini:", "L")
		d.pair(12, 30, 186, "Nama", apj)
		d.pair(12, 30, 186, "Jabatan", "Apoteker Penanggung Jawab")
		d.pair(12, 30, 186, "No. SIPA", sipa)
		d.Ln(1)
		d.line(5, "Mengajukan pesanan kepada:", "L")
	}
	d.pair(12, 30, 186, "Kepada Yth.", g.sup.Name)
	d.pair(12, 30, 186, "Alamat", strings.Trim(g.sup.Address+", "+g.sup.City, ", "))
	d.pair(12, 30, 186, "Telp", g.sup.Phone)
	d.Ln(3)
	rows := [][]string{}
	for i, it := range g.items {
		item, unit := "-", "-"
		if it.Product != nil {
			item = it.Product.Name
		}
		if it.Unit != nil {
			unit = it.Unit.Name
		}
		rows = append(rows, []string{strconv.Itoa(i + 1), item, trimNum(it.Qty), unit, strings.ToLower(terbilang(int64(it.Qty)) + " " + unit)})
	}
	d.table([]pdfCol{{"No", 10, "C"}, {"Nama Obat", 90, "L"}, {"Jumlah", 18, "C"}, {"Satuan", 22, "C"}, {"Keterangan", 46, "C"}}, rows)
	if special {
		d.Ln(2)
		d.SetFont("Arial", "", 9)
		d.line(4.6, "Obat tersebut akan digunakan oleh "+name+", "+addr+".", "L")
	}
	if t := strings.TrimSpace(po.Notes); t != "" {
		d.Ln(2)
		d.SetFont("Arial", "", 8.5)
		d.line(4.4, "Catatan: "+t, "L")
	}

	d.room(52)
	d.Ln(5)
	d.SetFont("Arial", "", 9.5)
	cell := func(t string) {
		d.SetX(125)
		d.CellFormat(73, 5, d.tr(t), "", 1, "C", false, 0, "")
	}
	cell(city + po.Date.Format("02-01-2006"))
	cell("Pemesan, Penanggung Jawab")
	y := d.GetY()
	stamp := d.image(co.StampURL, 135, y, 22)
	sign := d.image(co.SignatureURL, 150, y, 22)
	d.SetY(y + 24)
	d.SetFont("Arial", "B", 9.5)
	cell(dashIf(apj))
	d.SetFont("Arial", "", 8.5)
	cell("SIPA: " + dashIf(sipa))

	out := &outDoc{No: no, Title: "Surat Pesanan", Party: g.sup.Name, Phone: g.sup.Phone, FileName: "SP-" + safeFile(no) + ".pdf"}
	out.Caption = greeting(g.sup.Name) + fmt.Sprintf("Berikut Surat Pesanan *%s* tanggal %s untuk %d jenis obat. Mohon diproses.\n\nTerima kasih.\n%s", no, po.Date.Format("02-01-2006"), len(g.items), co.Name)
	if !stamp || !sign {
		out.Warnings = append(out.Warnings, "Stempel atau tanda tangan APJ belum diunggah di Pengaturan Perusahaan, jadi SP ini terkirim tanpa itu.")
	}
	if special {
		out.Warnings = append(out.Warnings, "SP "+strings.ToLower(tpl)+": kiriman WhatsApp hanya salinan. Pastikan ke APJ apakah SP asli wajib diserahkan.")
	}
	var err error
	out.PDF, err = d.bytes()
	return out, pdfErr(err)
}

// image menempelkan gambar dari folder uploads (JPG/PNG). false = tidak ada / tidak bisa dibaca.
func (d *pdfDoc) image(url string, x, y, h float64) bool {
	i := strings.Index(url, "/uploads/")
	if i < 0 {
		return false
	}
	rel := filepath.Clean(filepath.FromSlash(strings.SplitN(url[i+len("/uploads/"):], "?", 2)[0]))
	if !filepath.IsLocal(rel) {
		return false
	}
	data, err := os.ReadFile(filepath.Join("uploads", rel))
	if err != nil {
		return false
	}
	typ := ""
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		typ = "PNG"
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		typ = "JPG"
	default:
		return false
	}
	opt := gofpdf.ImageOptions{ImageType: typ}
	d.RegisterImageOptionsReader(url, opt, bytes.NewReader(data))
	if d.Err() {
		d.ClearError() // gambar tidak didukung: dokumen tetap dibuat tanpa gambar
		return false
	}
	d.ImageOptions(url, x, y, 0, h, false, opt, 0, "")
	return true
}

func terbilang(n int64) string {
	w := []string{"", "Satu", "Dua", "Tiga", "Empat", "Lima", "Enam", "Tujuh", "Delapan", "Sembilan", "Sepuluh", "Sebelas"}
	join := func(a string, rest int64) string {
		if rest == 0 {
			return a
		}
		return a + " " + terbilang(rest)
	}
	switch {
	case n <= 0:
		return "Nol"
	case n < 12:
		return w[n]
	case n < 20:
		return w[n-10] + " Belas"
	case n < 100:
		return join(w[n/10]+" Puluh", n%10)
	case n < 200:
		return join("Seratus", n-100)
	case n < 1000:
		return join(w[n/100]+" Ratus", n%100)
	case n < 2000:
		return join("Seribu", n-1000)
	case n < 1000000:
		return join(terbilang(n/1000)+" Ribu", n%1000)
	}
	return strconv.FormatInt(n, 10)
}
