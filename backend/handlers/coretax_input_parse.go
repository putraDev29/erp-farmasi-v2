package handlers

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/models"

	"github.com/xuri/excelize/v2"
)

// Kolom file unduhan Pajak Masukan Coretax. Dicocokkan dari judul kolom, jadi urutan boleh berubah.
var coretaxHeaders = map[string]string{
	"npwppenjual": "npwp", "namapenjual": "name", "nomorfakturpajak": "no", "tanggalfakturpajak": "date",
	"masapajak": "month", "tahun": "year",
	"masapajakpengkreditkan": "cmonth", "masapajakpengkreditan": "cmonth", "tahunpajakpengkreditan": "cyear",
	"statusfaktur": "status", "hargajualpenggantiandpp": "price", "dppnilailaindpp": "other", "ppn": "vat",
	"hargajualppn": "total", "ppnbm": "stlg", "perekam": "recorder", "referensi": "ref", "nomorsp2d": "sp2d",
	"valid": "valid", "dilaporkan": "reported", "dilaporkanolehpenjual": "sreported",
}

var coretaxRequired = []struct{ key, label string }{
	{"npwp", "NPWP Penjual"}, {"name", "Nama Penjual"}, {"no", "Nomor Faktur Pajak"}, {"date", "Tanggal Faktur Pajak"},
	{"status", "Status Faktur"}, {"price", "Harga Jual/Penggantian/DPP"}, {"vat", "PPN"}, {"ref", "Referensi"},
}

func alnum(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, s)
}

func onlyDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// npwp16: NPWP 15 digit (format lama) menjadi 16 digit seperti di Coretax.
func npwp16(s string) string {
	d := onlyDigits(s)
	if len(d) == 15 {
		return "0" + d
	}
	return d
}

func parseCoretaxAmount(raw string) (float64, error) {
	s := strings.NewReplacer("Rp", "", "rp", "", " ", "", " ", "").Replace(strings.TrimSpace(raw))
	if s == "" || s == "-" {
		return 0, nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		switch {
		case strings.Contains(s, ".") && strings.LastIndex(s, ",") > strings.LastIndex(s, "."): // 1.234.567,89
			s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
		case strings.Count(s, ".") > 1: // 1.234.567
			s = strings.ReplaceAll(s, ".", "")
		default: // 1,234,567.89
			s = strings.ReplaceAll(s, ",", "")
		}
		v, err = strconv.ParseFloat(s, 64)
	}
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("angka \"%s\" tidak terbaca", raw)
	}
	return math.Round(v*100) / 100, nil
}

func parseCoretaxDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		for _, f := range []string{"2006-01-02", "02/01/2006", "02-01-2006"} {
			if t, err := time.Parse(f, s[:10]); err == nil {
				return t, nil
			}
		}
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 30000 && n < 80000 { // nomor tanggal Excel
		if t, err := excelize.ExcelDateToTime(n, false); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
		}
	}
	return time.Time{}, fmt.Errorf("tanggal \"%s\" tidak terbaca", s)
}

var coretaxMonths = map[string]int{
	"januari": 1, "january": 1, "februari": 2, "february": 2, "maret": 3, "march": 3, "april": 4, "mei": 5, "may": 5,
	"juni": 6, "june": 6, "juli": 7, "july": 7, "agustus": 8, "august": 8, "september": 9, "oktober": 10, "october": 10,
	"november": 11, "nopember": 11, "desember": 12, "december": 12,
}

func parseCoretaxMonth(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= 12 {
		return n
	}
	return coretaxMonths[s]
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// findCoretaxSheet mencari sheet & baris judul kolom.
func findCoretaxSheet(f *excelize.File) (grid [][]string, col map[string]int, head int, err error) {
	var missing []string
	for _, sheet := range f.GetSheetList() {
		rows, e := f.GetRows(sheet, excelize.Options{RawCellValue: true})
		if e != nil {
			continue
		}
		for i := 0; i < len(rows) && i < 10; i++ {
			found := map[string]int{}
			for j, h := range rows[i] {
				if k, ok := coretaxHeaders[strings.ToLower(alnum(h))]; ok {
					if _, dup := found[k]; !dup {
						found[k] = j
					}
				}
			}
			if len(found) < 4 {
				continue
			}
			missing = nil
			for _, r := range coretaxRequired {
				if _, ok := found[r.key]; !ok {
					missing = append(missing, r.label)
				}
			}
			if len(missing) == 0 {
				return rows, found, i, nil
			}
			break
		}
	}
	if len(missing) > 0 {
		return nil, nil, 0, fmt.Errorf("Kolom tidak lengkap: %s. Gunakan file unduhan Pajak Masukan dari Coretax tanpa mengubah judul kolom", strings.Join(missing, ", "))
	}
	return nil, nil, 0, fmt.Errorf("Ini bukan file Pajak Masukan Coretax (judul kolom tidak ditemukan)")
}

// parseCoretaxXLSX membaca file Pajak Masukan Coretax. Baris yang tidak terbaca dilaporkan, tidak dilewati diam-diam.
func parseCoretaxXLSX(data []byte) ([]models.CoretaxInputInvoice, []string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 200 << 20, UnzipXMLSizeLimit: 50 << 20})
	if err != nil {
		return nil, nil, fmt.Errorf("File tidak terbaca. Gunakan file .xlsx unduhan Pajak Masukan dari Coretax")
	}
	defer f.Close()
	grid, col, head, err := findCoretaxSheet(f)
	if err != nil {
		return nil, nil, err
	}
	_, hasValid := col["valid"]
	_, hasTotal := col["total"]

	var out []models.CoretaxInputInvoice
	errs := []string{}
	seen := map[string]int{}
	for i := head + 1; i < len(grid); i++ {
		row := grid[i]
		get := func(k string) string {
			if j, ok := col[k]; ok && j < len(row) {
				return strings.TrimSpace(row[j])
			}
			return ""
		}
		truthy := func(k string) bool {
			v := strings.ToUpper(get(k))
			return v == "1" || v == "TRUE" || v == "YA"
		}
		if get("no") == "" && get("npwp") == "" {
			continue
		}
		fail := func(msg string) { errs = append(errs, fmt.Sprintf("Baris %d: %s", i+1, msg)) }

		no := onlyDigits(get("no"))
		if strings.ContainsAny(get("no"), "eE+") || len(no) < 16 || len(no) > 17 {
			fail(fmt.Sprintf("Nomor Faktur Pajak \"%s\" tidak valid (harus 17 digit)", get("no")))
			continue
		}
		if len(no) == 16 { // nol di depan hilang karena disimpan sebagai angka
			no = "0" + no
		}
		date, err := parseCoretaxDate(get("date"))
		if err != nil {
			fail(err.Error())
			continue
		}
		d := models.CoretaxInputInvoice{
			TaxInvoiceNo: no, SellerNPWP: cutRunes(npwp16(get("npwp")), 30), SellerName: cutRunes(get("name"), 200), TaxDate: date,
			Status: strings.ToUpper(cutRunes(get("status"), 30)), Recorder: cutRunes(get("recorder"), 150),
			Reference: cutRunes(get("ref"), 255), SP2D: cutRunes(get("sp2d"), 100),
			IsValid: !hasValid || truthy("valid"), Reported: truthy("reported"), ReportedBySeller: truthy("sreported"),
		}
		if get("cmonth") != "" {
			d.CreditPeriod = cutRunes(strings.TrimSpace(get("cmonth")+" "+get("cyear")), 40)
		}
		d.PeriodMonth = parseCoretaxMonth(get("month"))
		d.PeriodYear, _ = strconv.Atoi(get("year"))
		if d.PeriodMonth == 0 || d.PeriodYear < 2000 {
			d.PeriodMonth, d.PeriodYear = int(date.Month()), date.Year()
		}
		ok := true
		for _, a := range []struct {
			k   string
			dst *float64
		}{{"price", &d.SalePrice}, {"other", &d.OtherTaxBase}, {"vat", &d.VAT}, {"total", &d.Total}, {"stlg", &d.STLG}} {
			v, err := parseCoretaxAmount(get(a.k))
			if err != nil {
				fail(err.Error())
				ok = false
				break
			}
			*a.dst = v
		}
		if !ok {
			continue
		}
		if !hasTotal {
			d.Total = d.SalePrice + d.VAT
		}
		if at, dup := seen[no]; dup { // nomor sama dua kali: pakai yang masih berlaku
			if !coretaxActive(out[at].Status) {
				out[at] = d
			}
			continue
		}
		seen[no] = len(out)
		out = append(out, d)
	}
	return out, errs, nil
}

// coretaxActive: faktur masih berlaku (bukan dibatalkan / sudah diganti).
func coretaxActive(status string) bool {
	switch status {
	case "CANCELED", "CANCELLED", "AMENDED", "REJECTED", "DELETED":
		return false
	}
	return true
}
