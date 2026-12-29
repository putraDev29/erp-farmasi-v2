package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
)

// Kolom, pembacaan file, dan contoh file untuk Import Data (lihat master_import.go).

const (
	impText = iota
	impNum
	impInt
	impDate
	impEnum
	impBool
)

type importCol struct {
	Key     string // nama field model, atau nama bebas bila Special
	Header  string
	Alias   []string
	Kind    int
	Max     float64 // huruf terbanyak (teks) atau nilai terbesar (angka)
	Need    bool
	Special bool // diisi oleh kode jenis impornya, bukan langsung ke field
	Help    string
	Enum    [][]string // {nilai, label, sebutan lain...}
}

type importKind struct {
	slug, title, codeFormat string
	pricing                 string // jenis harga item
	opening                 bool   // saldo awal hutang / piutang: hak aksesnya Saldo Awal Akuntansi
	notes                   []string
	cols                    []importCol
	samples                 []map[string]interface{}
	run                     func(*importRun, []importLine) error
}

func (k *importKind) sample(i int, key string) interface{} {
	if i < len(k.samples) {
		if v, ok := k.samples[i][key]; ok {
			return v
		}
	}
	return ""
}

func importHeaderKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func (c *importCol) enumValue(s string) string {
	k := importHeaderKey(s)
	if k == "" {
		return ""
	}
	for _, e := range c.Enum {
		for _, x := range e {
			if importHeaderKey(x) == k {
				return e[0]
			}
		}
	}
	return ""
}

func (c *importCol) label(v string) string {
	for _, e := range c.Enum {
		if e[0] == v {
			return e[1]
		}
	}
	return v
}

func (c *importCol) helpText() string {
	h := c.Help
	if c.Kind == impEnum {
		labels := make([]string, len(c.Enum))
		for i, e := range c.Enum {
			labels[i] = e[1]
		}
		h = strings.TrimSpace(h + " Pilihan: " + strings.Join(labels, ", "))
	}
	switch c.Kind {
	case impDate:
		h = strings.TrimSpace(h + " Format 31/12/2027")
	case impBool:
		h = strings.TrimSpace(h + " Ya / Tidak")
	}
	return h
}

// importNum: 1234567.5 → 1.234.567,5
func importNum(f float64) string {
	s := strconv.FormatFloat(math.Abs(f), 'f', -1, 64)
	frac := ""
	if i := strings.Index(s, "."); i >= 0 {
		s, frac = s[:i], ","+s[i+1:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if f < 0 {
		s = "-" + s
	}
	return s + frac
}

type importCell struct {
	s   string
	num bool // sel angka Excel: titiknya pasti desimal, bukan pemisah ribuan
}

type importLine struct {
	n    int
	vals map[string]interface{}
	err  error
}

func (l importLine) text(key string) string { s, _ := l.vals[key].(string); return s }

func readImportFile(ext string, data []byte, want string) (sheets []string, sheet string, grid [][]importCell, err error) {
	switch ext {
	case ".csv", ".txt":
		rows, err := readCsvGrid(data)
		if err != nil {
			return nil, "", nil, err
		}
		for _, r := range rows {
			line := make([]importCell, len(r))
			for i, s := range r {
				line[i].s = strings.TrimSpace(s)
			}
			grid = append(grid, line)
		}
		return []string{}, "", grid, nil
	case ".xlsx", ".xlsm":
	case ".xls":
		return nil, "", nil, errors.New("file .xls (Excel lama) tidak didukung; di Excel pilih Simpan Sebagai lalu .xlsx")
	default:
		return nil, "", nil, errors.New("format file tidak didukung, gunakan .xlsx atau .csv")
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 50 << 20})
	if err != nil {
		return nil, "", nil, errors.New("file .xlsx tidak valid, rusak, atau dikunci kata sandi")
	}
	defer f.Close()
	sheets = f.GetSheetList()
	if len(sheets) == 0 {
		return nil, "", nil, errors.New("file tidak berisi sheet")
	}
	sheet = sheets[0]
	for _, s := range sheets {
		if s == want {
			sheet = s
		}
	}
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, "", nil, fmt.Errorf("sheet %s tidak dapat dibaca", sheet)
	}
	if len(rows) > maxImportLines*2 {
		rows = rows[:maxImportLines*2]
	}
	for i, r := range rows {
		line := make([]importCell, len(r))
		for j, s := range r {
			s = strings.TrimSpace(s)
			line[j].s = s
			if s == "" {
				continue
			}
			if _, e := strconv.ParseFloat(s, 64); e == nil {
				ref, _ := excelize.CoordinatesToCellName(j+1, i+1)
				t, _ := f.GetCellType(sheet, ref)
				line[j].num = t == excelize.CellTypeUnset || t == excelize.CellTypeNumber
			}
		}
		grid = append(grid, line)
	}
	return sheets, sheet, grid, nil
}

// readLines mengenali kolom dari judulnya dan mengubah tiap baris menjadi nilai yang sudah diperiksa.
func (k *importKind) readLines(grid [][]importCell) (lines []importLine, unknown []string, err error) {
	colOf := map[string]int{}
	for i := range k.cols {
		for _, h := range append([]string{k.cols[i].Header}, k.cols[i].Alias...) {
			colOf[importHeaderKey(h)] = i
		}
	}
	// Baris judul: baris awal dengan kolom dikenal terbanyak (file boleh punya judul di atasnya)
	head, best := -1, 1
	for i := 0; i < len(grid) && i < 15; i++ {
		n, name := 0, false
		for _, cell := range grid[i] {
			if ci, ok := colOf[importHeaderKey(cell.s)]; ok {
				n++
				name = name || k.cols[ci].Key == "Name" || k.cols[ci].Key == "Code"
			}
		}
		if name && n > best {
			head, best = i, n
		}
	}
	if head < 0 {
		return nil, nil, fmt.Errorf("judul kolom tidak ditemukan di sheet ini. Baris judul harus memuat \"%s\". Pakai Contoh File", k.nameHeader())
	}
	unknown = []string{}
	at := map[int]int{} // posisi di file → kolom
	seen := map[int]bool{}
	for j, cell := range grid[head] {
		if cell.s == "" {
			continue
		}
		ci, ok := colOf[importHeaderKey(cell.s)]
		if !ok {
			unknown = append(unknown, truncRunes(cell.s, 40))
			continue
		}
		if seen[ci] {
			return nil, nil, fmt.Errorf("kolom \"%s\" ada lebih dari satu", k.cols[ci].Header)
		}
		seen[ci], at[j] = true, ci
	}
	for i := head + 1; i < len(grid); i++ {
		l := importLine{n: i + 1, vals: map[string]interface{}{}}
		var errs []string
		for j, cell := range grid[i] {
			ci, ok := at[j]
			if !ok || cell.s == "" || cell.s == "-" {
				continue
			}
			v, e := k.cols[ci].parse(cell)
			if e != nil {
				errs = append(errs, fmt.Sprintf("%s: %s", k.cols[ci].Header, e))
				continue
			}
			l.vals[k.cols[ci].Key] = v
		}
		if len(errs) > 0 {
			l.err = errors.New(strings.Join(errs, "; "))
		}
		if len(l.vals) > 0 || l.err != nil {
			lines = append(lines, l)
		}
	}
	switch {
	case len(lines) == 0:
		return nil, nil, errors.New("tidak ada data di bawah judul kolom")
	case len(lines) > maxImportLines, k.pricing == "" && len(lines) > maxImportRecords:
		return nil, nil, fmt.Errorf("sheet ini berisi lebih dari %d data; bagi ke beberapa sheet lalu impor satu per satu", maxImportRecords)
	}
	return lines, unknown, nil
}

func (k *importKind) nameHeader() string {
	for i := range k.cols {
		if k.cols[i].Key == "Name" {
			return k.cols[i].Header
		}
	}
	return "Nama"
}

func (c *importCol) parse(cell importCell) (interface{}, error) {
	if strings.HasPrefix(cell.s, "#") && (strings.HasSuffix(cell.s, "!") || cell.s == "#N/A" || cell.s == "#NAME?") {
		return nil, errors.New("berisi kesalahan rumus Excel (" + cell.s + ")")
	}
	switch c.Kind {
	case impNum, impInt:
		var f float64
		var err error
		if cell.num {
			f, err = strconv.ParseFloat(cell.s, 64)
		} else {
			f, err = parseImportAmount(cell.s)
		}
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("\"%s\" bukan angka", truncRunes(cell.s, 30))
		}
		if f < 0 {
			return nil, errors.New("tidak boleh minus")
		}
		if c.Max > 0 && f > c.Max {
			return nil, fmt.Errorf("terlalu besar (maksimal %s)", importNum(c.Max))
		}
		if c.Kind == impInt {
			if f != math.Trunc(f) {
				return nil, errors.New("harus bilangan bulat")
			}
			return int(f), nil
		}
		if c.Key == "isi" { // unit_conversions.multiplier menyimpan 4 desimal
			return math.Round(f*10000) / 10000, nil
		}
		return round2(f), nil
	case impDate:
		var t time.Time
		err := errors.New("x")
		if cell.num {
			n, _ := strconv.ParseFloat(cell.s, 64)
			t, err = excelize.ExcelDateToTime(math.Floor(n), false)
		} else {
			for _, f := range []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006", "02.01.2006", "2006-01-02 15:04:05", time.RFC3339} {
				if t, err = time.Parse(f, cell.s); err == nil {
					break
				}
			}
		}
		if err != nil || t.Year() < 1950 || t.Year() > 2100 {
			return nil, fmt.Errorf("tanggal \"%s\" tidak dikenali, tulis seperti 31/12/2027", truncRunes(cell.s, 30))
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
	case impEnum:
		if v := c.enumValue(cell.s); v != "" {
			return v, nil
		}
		return nil, fmt.Errorf("\"%s\" tidak dikenali.%s", truncRunes(cell.s, 30), strings.TrimPrefix(" "+c.helpText(), " "+c.Help))
	case impBool:
		switch importHeaderKey(cell.s) {
		case "ya", "y", "yes", "true", "1", "x", "v":
			return true, nil
		case "tidak", "t", "n", "no", "false", "0":
			return false, nil
		}
		return nil, errors.New("isi Ya atau Tidak")
	}
	s := strings.TrimPrefix(cell.s, "'")
	if cell.num {
		f, _ := strconv.ParseFloat(s, 64)
		s = strconv.FormatFloat(f, 'f', -1, 64)
		if len(strings.TrimLeft(strings.SplitN(s, ".", 2)[0], "-")) > 15 {
			return nil, errors.New("nomor panjang tersimpan sebagai angka sehingga digit akhirnya hilang; jadikan kolom ini Teks di Excel lalu ketik ulang")
		}
		if strings.HasSuffix(c.Key, "Phone") && strings.HasPrefix(s, "8") {
			s = "0" + s // Excel membuang 0 di depan
		}
	}
	if n := len([]rune(s)); c.Max > 0 && float64(n) > c.Max {
		return nil, fmt.Errorf("terlalu panjang (%d huruf, maksimal %.0f)", n, c.Max)
	}
	return s, nil
}

// buildImportTemplate: sheet Data (kosong, siap diisi), Contoh, dan Petunjuk.
func buildImportTemplate(k *importKind) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const textFmt = 49
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E2E8F0"}}, NumFmt: textFmt})
	if err != nil {
		return nil, err
	}
	need, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"FDE68A"}}, NumFmt: textFmt})
	text, _ := f.NewStyle(&excelize.Style{NumFmt: textFmt})
	wrap, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	_ = f.SetSheetName("Sheet1", "Data")
	_, _ = f.NewSheet("Contoh")
	_, _ = f.NewSheet("Petunjuk")
	for _, sh := range []string{"Data", "Contoh"} {
		for i := range k.cols {
			col := &k.cols[i]
			name, _ := excelize.ColumnNumberToName(i + 1)
			_ = f.SetColWidth(sh, name, name, math.Max(14, float64(len(col.Header))+4))
			if col.Kind != impNum && col.Kind != impInt { // nomor telepon / NPWP / barcode tidak boleh menjadi angka
				_ = f.SetColStyle(sh, name, text)
			}
			_ = f.SetCellValue(sh, name+"1", col.Header)
			st := head
			if col.Need {
				st = need
			}
			_ = f.SetCellStyle(sh, name+"1", name+"1", st)
			if sh == "Contoh" {
				for s := range k.samples {
					if v := k.sample(s, col.Key); v != "" {
						_ = f.SetCellValue(sh, fmt.Sprintf("%s%d", name, s+2), v)
					}
				}
			}
		}
		_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	row := 1
	put := func(a, b, c string) {
		_ = f.SetSheetRow("Petunjuk", fmt.Sprintf("A%d", row), &[]string{a, b, c})
		row++
	}
	put("Isi data di sheet \"Data\". Judul kolom jangan diubah; kolom yang tidak dipakai boleh dihapus.", "", "")
	for _, n := range k.notes {
		put(n, "", "")
	}
	put("", "", "")
	first := row
	put("Kolom", "Wajib", "Keterangan")
	_ = f.SetCellStyle("Petunjuk", fmt.Sprintf("A%d", first), fmt.Sprintf("C%d", first), head)
	for i := range k.cols {
		w := ""
		if k.cols[i].Need {
			w = "Ya (data baru)"
		}
		put(k.cols[i].Header, w, k.cols[i].helpText())
	}
	_ = f.SetCellStyle("Petunjuk", fmt.Sprintf("C%d", first+1), fmt.Sprintf("C%d", row), wrap)
	_ = f.SetColWidth("Petunjuk", "A", "A", 28)
	_ = f.SetColWidth("Petunjuk", "B", "B", 16)
	_ = f.SetColWidth("Petunjuk", "C", "C", 90)
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------- Daftar jenis impor ----------

const importMoneyMax = 9_999_999_999_999 // numeric(15,2)

func txt(key, header string, max float64, help string, alias ...string) importCol {
	return importCol{Key: key, Header: header, Max: max, Help: help, Alias: alias}
}

func num(key, header string, max float64, help string, alias ...string) importCol {
	return importCol{Key: key, Header: header, Kind: impNum, Max: max, Help: help, Alias: alias}
}

func date(key, header string, alias ...string) importCol {
	return importCol{Key: key, Header: header, Kind: impDate, Alias: alias}
}

func (c importCol) must() importCol    { c.Need = true; return c }
func (c importCol) special() importCol { c.Special = true; return c }

const codeHelp = "Kosongkan untuk kode otomatis. Kode yang sudah ada dianggap data yang sama."

var (
	importKinds        map[string]*importKind
	openingImportKinds = map[string]*importKind{} // lihat opening_debt.go
)

func init() {
	common := func(thing string) []string {
		return []string{
			"Maksimal 1000 " + thing + " sekali impor; selebihnya bagi ke beberapa sheet.",
			"Sel kosong tidak menghapus data yang sudah ada.",
		}
	}
	top := importCol{Key: "TermOfPaymentDays", Header: "TOP (hari)", Kind: impInt, Max: 3650, Help: "Jangka waktu pembayaran", Alias: []string{"TOP", "Jatuh Tempo", "Termin", "Jatuh Tempo (hari)"}}

	supplier := &importKind{slug: "supplier", title: "Supplier", codeFormat: "SUP-%04d", run: importSuppliers, notes: common("supplier"),
		cols: []importCol{
			txt("Code", "Kode Supplier", 50, codeHelp, "Kode"),
			txt("Name", "Nama Supplier", 150, "", "Nama").must(),
			txt("Address", "Alamat", 0, ""), txt("City", "Kota", 100, ""), txt("Province", "Provinsi", 100, ""),
			txt("Phone", "Telepon", 50, "", "No Telepon", "Telp", "HP", "No HP"), txt("Email", "Email", 100, ""), txt("ContactPerson", "Kontak Person", 100, "", "Kontak"),
			top,
			txt("BankName", "Bank", 50, "", "Nama Bank"), txt("BankAccount", "No. Rekening", 50, ""), txt("BankHolder", "Atas Nama Rekening", 100, "", "Atas Nama"),
			txt("NPWP", "NPWP", 50, ""),
			{Key: "IsPBF", Header: "PBF", Kind: impBool, Help: "Supplier ini Pedagang Besar Farmasi."},
			{Key: "PBFType", Header: "Jenis PBF", Kind: impEnum, Enum: [][]string{{"PBF Pusat", "PBF Pusat", "Pusat"}, {"PBF Cabang", "PBF Cabang", "Cabang"}, {"PAKF", "PAKF"}}},
			txt("PBFLicenseNo", "No. Izin PBF", 100, ""), date("PBFLicenseExpiryDate", "Masa Berlaku Izin PBF"),
			txt("CDOBLicenseNo", "No. Sertifikat CDOB", 100, "", "No. CDOB"), date("CDOBLicenseExpiryDate", "Masa Berlaku CDOB"),
			txt("APJName", "Nama APJ", 150, "Apoteker Penanggung Jawab"), txt("APJSIPANo", "No. SIPA APJ", 100, "", "No. SIPA"), date("APJSIPAExpiryDate", "Masa Berlaku SIPA"),
			txt("Notes", "Catatan", 0, "", "Keterangan"),
		},
		samples: []map[string]interface{}{
			{"Name": "PT Contoh Farma", "Address": "Jl. Contoh No. 1", "City": "Medan", "Province": "Sumatera Utara", "Phone": "0610000000", "TermOfPaymentDays": 30, "IsPBF": "Ya", "PBFType": "PBF Cabang", "PBFLicenseNo": "ISI NOMOR IZIN", "PBFLicenseExpiryDate": "31/12/2027"},
		}}

	customer := &importKind{slug: "customer", title: "Pelanggan", codeFormat: "CUST-%04d", run: importCustomers,
		notes: append(common("pelanggan"),
			"Pelanggan baru masuk dengan status Terdaftar; verifikasi legalitas tetap dilakukan di menu Pelanggan.",
			"Sales dan wilayah pelanggan yang sudah ada tidak berubah lewat impor."),
		cols: []importCol{
			txt("Code", "Kode Pelanggan", 50, codeHelp, "Kode"),
			txt("Name", "Nama Pelanggan", 150, "", "Nama").must(),
			{Key: "PharmacyType", Header: "Jenis Sarana", Kind: impEnum, Alias: []string{"Tipe Pelanggan", "Jenis"}, Help: "Kosong = Umum.", Enum: [][]string{
				{"UMUM", "Umum", "Non Farmasi", "Perorangan"}, {"APOTEK", "Apotek"}, {"RUMAH_SAKIT", "Rumah Sakit", "RS"}, {"KLINIK", "Klinik"}, {"TOKO_OBAT", "Toko Obat"}, {"PBF", "PBF"}}},
			txt("group", "Grup Pelanggan", 100, "Nama atau kode grup", "Grup", "Kelompok Pelanggan").special(),
			txt("territory", "Wilayah", 100, "Nama atau kode wilayah").special(),
			txt("sales", "Sales", 100, "Nama atau kode sales. Kosong = mengikuti wilayah").special(),
			txt("Address", "Alamat", 0, ""), txt("City", "Kota", 100, ""), txt("Province", "Provinsi", 100, ""),
			txt("Phone", "Telepon", 30, "", "No Telepon", "Telp", "HP", "No HP"), txt("Email", "Email", 100, ""), txt("ContactPerson", "Kontak Person", 100, "", "Kontak"),
			num("CreditLimit", "Batas Kredit", importMoneyMax, "Rupiah", "Plafon", "Limit Kredit"),
			top,
			txt("NPWP", "NPWP", 50, ""), txt("NIK", "NIK", 30, ""), txt("NIB", "NIB", 100, ""),
			{Key: "TaxDocType", Header: "Opsi Dokumen", Kind: impEnum, Alias: []string{"OPSIDOKUMEN"}, Enum: [][]string{{"TIN_NPWP", "TIN/NPWP", "TIN", "NPWP"}, {"NIK", "NIK"}, {"PASPOR", "Paspor", "PASPOR"}, {"LAINNYA", "Dokumen Lainnya", "LAINNYA"}}},
			txt("NITKU", "NITKU", 30, ""),
			txt("PassportNo", "Paspor", 50, "", "PASPOR"),
			txt("OtherDocID", "ID Dokumen Lain", 100, "", "IDDOKUMENLAIN"),
			txt("TaxName", "Nama Pajak", 150, "", "NAMANPWP", "Nama NPWP"),
			txt("TaxEmail", "Email Pajak", 100, "", "EMAILPAJAK"),
			txt("TaxAddress", "Alamat Pajak", 0, "", "ALAMATNPWP", "Alamat NPWP"),
			txt("TaxCountry", "Kode Negara Pajak", 10, "", "KODENEGARA"),
			txt("OperationalLicenseNumber", "No. Izin Operasional", 100, ""),
			txt("SIANumber", "No. SIA", 100, "Surat Izin Apotek", "SIA"), date("SIAExpiryDate", "Masa Berlaku SIA"),
			txt("APJName", "Nama APJ", 150, "Apoteker Penanggung Jawab"), txt("APJSTRANumber", "No. STRA APJ", 100, "", "No. STRA"),
			txt("APJSIPANumber", "No. SIPA APJ", 100, "", "No. SIPA"), date("APJSIPAExpiryDate", "Masa Berlaku SIPA"), txt("APJPhone", "Telepon APJ", 30, ""),
			txt("Notes", "Catatan", 0, "", "Keterangan"),
		},
		samples: []map[string]interface{}{
			{"Name": "Apotek Contoh", "PharmacyType": "Apotek", "territory": "Medan Kota", "Address": "Jl. Contoh No. 2", "City": "Medan", "Phone": "081200000000", "CreditLimit": 10000000, "TermOfPaymentDays": 30, "SIANumber": "ISI NOMOR SIA", "SIAExpiryDate": "31/12/2027", "APJName": "Nama Apoteker"},
		}}

	sales := &importKind{slug: "sales", title: "Sales", codeFormat: "SLS-%03d", run: importSalesReps,
		notes: append(common("sales"),
			"Atasan boleh berada di file yang sama, urutan baris bebas.",
			"Level, atasan, wilayah, dan target sales yang sudah ada tidak berubah lewat impor karena menentukan insentif."),
		cols: []importCol{
			txt("Code", "Kode Sales", 30, codeHelp, "Kode"),
			txt("Name", "Nama Sales", 100, "", "Nama").must(),
			{Key: "level", Header: "Level", Kind: impEnum, Special: true, Help: "Kosong = Sales.", Enum: [][]string{{"SALES", "Sales"}, {"SPV", "SPV", "Supervisor"}, {"MANAGER", "Manager", "MGR", "Manajer"}}},
			txt("parent", "Atasan", 100, "Nama atau kode atasan langsung").special(),
			txt("territory", "Wilayah", 100, "Nama atau kode wilayah").special(),
			num("target", "Target per Bulan", importMoneyMax, "Rupiah", "Target Bulanan", "Target").special(),
			txt("Address", "Alamat", 0, ""), txt("City", "Kota", 100, ""), txt("Province", "Provinsi", 100, ""),
			txt("Phone", "Telepon", 30, "", "No Telepon", "Telp", "HP", "No HP"), txt("Email", "Email", 100, ""), txt("ContactPerson", "Kontak Person", 100, "", "Kontak"),
			txt("Notes", "Catatan", 0, "", "Keterangan"),
		},
		samples: []map[string]interface{}{
			{"Name": "Nama SPV", "level": "SPV", "Phone": "081200000001"},
			{"Name": "Nama Sales", "level": "Sales", "parent": "Nama SPV", "territory": "Medan Kota", "target": 50000000, "Phone": "081200000002"},
		}}

	itemHead := []importCol{
		txt("Code", "Kode Item", 50, codeHelp, "Kode", "Kode Obat", "Kode Barang"),
		txt("Name", "Nama Item", 200, "", "Nama", "Nama Obat", "Nama Barang").must(),
		txt("unit", "Satuan", 50, "Nama atau kode satuan").must().special(),
	}
	isi := num("isi", "Isi", 99_999_999, "Jumlah satuan terkecil di dalam satuan ini. Satuan terkecil isinya 1", "Konversi", "Jml Konversi", "Isi per Satuan").must().special()
	itemMid := []importCol{
		txt("barcode", "Barcode", 50, "Barcode satuan di baris ini. Satuan terkecil yang kosong memakai kode item").special(),
		num("Weight", "Berat (gram)", maxItemWeight, "Berat satu satuan terkecil, dalam gram", "Berat", "Berat Satuan Terkecil").must(),
		{Key: "DrugClassification", Header: "Golongan Obat", Kind: impEnum, Need: true, Alias: []string{"Golongan", "Gol Obat"}, Enum: [][]string{
			{"OBAT_BEBAS", "Obat Bebas", "Bebas"}, {"OBAT_BEBAS_TERBATAS", "Obat Bebas Terbatas", "Bebas Terbatas"}, {"OBAT_KERAS", "Obat Keras", "Keras"},
			{"PSIKOTROPIKA", "Psikotropika"}, {"NARKOTIKA", "Narkotika"}, {"PREKURSOR", "Prekursor", "Prekursor Farmasi"}, {"OOT", "OOT", "Obat-Obat Tertentu"},
			{"OBAT_KHUSUS_RS", "Obat Khusus RS"}, {"ALKES", "Alkes", "Alat Kesehatan"}, {"BMHP", "BMHP", "Bahan Medis Habis Pakai"}, {"BAHAN_BAKU", "Bahan Baku", "Bahan Baku Obat"}}},
		txt("BPOMNumber", "No. Izin Edar (NIE)", 100, "", "NIE", "No. Izin Edar", "No BPOM", "BPOM"),
		txt("category", "Jenis", 100, "Nama atau kode jenis", "Kategori").special(),
		txt("brand", "Merek", 100, "Nama atau kode merek", "Pabrik", "Principal").special(),
		txt("supplier", "Supplier", 150, "Nama atau kode supplier yang sudah ada").special(),
		{Key: "DistributionChannel", Header: "Saluran", Kind: impEnum, Help: "Kosong = Semua.", Enum: [][]string{{"ALL", "Semua"}, {"PBF_ONLY", "Khusus PBF"}, {"APOTEK_ONLY", "Khusus Apotek"}}},
		txt("Rack", "Rak", 100, ""),
		{Key: "TaxType", Header: "Jenis Pajak", Kind: impEnum, Help: "Kosong = tidak diubah (item baru: Non Pajak).", Alias: []string{"Pajak", "Tipe Pajak"}, Enum: [][]string{
			{"NON_PAJAK", "Non Pajak", "Non-Pajak"}, {"PPN_11", "PPN 11%", "PPN 11"}, {"PPN_12", "PPN 12%", "PPN 12"}, {"PAJAK_FINAL", "Pajak Final"}}},
		num("TaxIncludePercent", "Pajak Include %", 100, "Persen pajak yang sudah termasuk di harga (0 sampai 100)", "Pajak Include", "PPN Include"),
		txt("Notes", "Keterangan", 500, "Catatan tambahan item (bentuk kemasan dan sejenisnya)", "Catatan"),
		num("MinStock", "Stok Minimum", 9_999_999_999, "Dalam satuan terkecil", "Min Stok"),
		num("buy", "Harga Beli", importMoneyMax, "Harga beli satuan di baris ini", "Harga Pokok").special(),
	}
	item := func(slug, title, pricing string, withIsi bool, prices []importCol, notes []string, samples ...map[string]interface{}) *importKind {
		cols := append([]importCol{}, itemHead...)
		if withIsi {
			cols = append(cols, isi)
			notes = append([]string{"Item dengan beberapa satuan ditulis satu baris per satuan, kode / namanya sama. Baris satuan berikutnya cukup berisi Satuan, Isi, Barcode, dan harga."}, notes...)
		}
		cols = append(append(cols, itemMid...), prices...)
		return &importKind{slug: slug, title: title, codeFormat: "ITM-%04d", pricing: pricing, run: importItems, cols: cols, samples: samples,
			notes: append(append(common("item"), "Stok tidak ikut diimpor; isi stok lewat Saldo Awal atau Stock Opname."), notes...)}
	}
	jual := num("price1", "Harga Jual", importMoneyMax, "Harga jual satuan di baris ini").special()
	base := func(extra map[string]interface{}) map[string]interface{} {
		m := map[string]interface{}{"Code": "CONTOH-01", "Name": "Contoh Tablet 500 mg", "unit": "Tablet", "Weight": 0.8, "DrugClassification": "Obat Bebas", "category": "Tablet", "brand": "Merek Contoh", "buy": 400}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	box := func(extra map[string]interface{}) map[string]interface{} {
		m := map[string]interface{}{"Code": "CONTOH-01", "unit": "Box", "isi": 100, "buy": 40000}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	level, levelBase, levelBox := []importCol{}, map[string]interface{}{"isi": 1}, map[string]interface{}{}
	for i := 1; i <= 6; i++ {
		level = append(level, num(fmt.Sprintf("price%d", i), fmt.Sprintf("Harga Level %d", i), importMoneyMax, "", fmt.Sprintf("Level %d", i), fmt.Sprintf("Harga %d", i)).special())
		if i <= 3 {
			levelBase[fmt.Sprintf("price%d", i)], levelBox[fmt.Sprintf("price%d", i)] = 600-20*(i-1), 58000-2000*(i-1)
		}
	}
	qty, qtyBase := []importCol{}, map[string]interface{}{"isi": 1, "qty1": 1, "price1": 600, "qty2": 100, "price2": 580}
	for i := 1; i <= 4; i++ {
		qty = append(qty,
			num(fmt.Sprintf("qty%d", i), fmt.Sprintf("Jumlah %d", i), 9_999_999_999, "Mulai pembelian sebanyak ini", fmt.Sprintf("Qty %d", i), fmt.Sprintf("Min Qty %d", i)).special(),
			num(fmt.Sprintf("price%d", i), fmt.Sprintf("Harga %d", i), importMoneyMax, "Harga jual mulai jumlah tersebut", fmt.Sprintf("Harga Jual %d", i)).special())
	}

	importKinds = map[string]*importKind{}
	for _, k := range []*importKind{supplier, customer, sales,
		item("item-single-price", "Item Satu Harga", "SATU_HARGA", false, []importCol{jual}, nil, base(map[string]interface{}{"price1": 600})),
		item("item-units", "Item Satuan", "SATUAN", true, []importCol{jual}, nil, base(map[string]interface{}{"isi": 1, "price1": 600}), box(map[string]interface{}{"price1": 58000})),
		item("item-quantity", "Item Jumlah", "JUMLAH", true, qty, []string{"Faktur penjualan saat ini memakai Harga 1; Harga 2 sampai 4 tersimpan sebagai daftar harga."}, base(qtyBase), box(map[string]interface{}{"qty1": 1, "price1": 58000})),
		item("item-level", "Item Level", "LEVEL", true, level, []string{"Faktur penjualan saat ini memakai Harga Level 1; level lain tersimpan sebagai daftar harga."}, base(levelBase), box(levelBox)),
	} {
		importKinds[k.slug] = k
	}
}
