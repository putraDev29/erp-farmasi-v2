// Konversi "data item.xlsx" (ekspor aplikasi lama, sheet Level) ke format impor "Item Level" ERP.
// Hanya membaca file sumber; hasil ditulis ke folder keluaran. Tidak menyentuh database.
//
//	go run ./tools/convert_item_lama "../data item.xlsx" ../migrasi [nama gudang stok awal]
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const maxLinesPerFile = 4500 // batas importer 5000 baris per file

// gudangStok: nama gudang tujuan stok awal (argumen ketiga, bawaan Gudang APOTEK A)
var gudangStok = "Gudang APOTEK A"

var heads = []string{"Kode Item", "Nama Item", "Satuan", "Isi", "Barcode", "Berat (gram)", "Golongan Obat", "Jenis", "Merek", "Stok Minimum", "Harga Beli",
	"Harga Level 1", "Harga Level 2", "Harga Level 3", "Harga Level 4", "Harga Level 5", "Harga Level 6", "Rak", "Jenis Pajak", "Pajak Include %", "Keterangan"}

var golongan = map[string]string{
	"MERAH": "Obat Keras", "MERAH (ANTIBIOTIK)": "Obat Keras", "MERAH OKH": "Obat Keras", "ANTIBIOTIK": "Obat Keras", "KB/HORMON": "Obat Keras", "VITAMIN": "Obat Bebas", "HERBAL": "Obat Bebas", "BIRU": "Obat Bebas Terbatas",
	"HIJAU": "Obat Bebas", "OBAT BEBAS": "Obat Bebas", "OTC": "Obat Bebas", "ALKES": "Alkes", "BMHP": "BMHP",
}

var barcodeOK = regexp.MustCompile(`^\d{8,14}$`)

type flag struct{ kode, nama, masalah, nilai string }

func num(s string) float64 { v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64); return v }

func main() {
	if len(os.Args) < 3 {
		fmt.Println("pakai: convert_item_lama <data item.xlsx> <folder keluaran>")
		os.Exit(2)
	}
	src, out := os.Args[1], os.Args[2]
	if len(os.Args) > 3 {
		gudangStok = os.Args[3]
	}
	f, err := excelize.OpenFile(src)
	if err != nil {
		panic(err)
	}
	rows, _ := f.GetRows("Level")
	idx := map[string]int{}
	for i, h := range rows[1] {
		idx[h] = i
	}
	get := func(r []string, c string) string {
		if i, ok := idx[c]; ok && i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	var gol, kode, harga, satuan, bcode, nama, pajak []flag
	type line []interface{}
	var lines [][]line // per item: daftar baris
	var stokNoED, stokOddED []flag
	var stok []stokRow
	nameCodes := map[string][]string{}
	seenBarcode := map[string]string{}

	for _, r := range rows[2:] {
		code, name := get(r, "KODEITEM"), get(r, "NAMAITEM")
		nameCodes[strings.ToUpper(name)] = append(nameCodes[strings.ToUpper(name)], code)
		if code != strings.TrimRight(code, ". ") || strings.Contains(code, "- ") || strings.Contains(code, "  ") {
			kode = append(kode, flag{code, name, "Kode berakhir titik atau memuat spasi ganda", ""})
		}
		jenis := get(r, "JENIS")
		g, ok := golongan[strings.ToUpper(jenis)]
		if !ok {
			g = "Obat Keras"
			gol = append(gol, flag{code, name, "Golongan ditebak (jenis lama tidak jelas), dipakai Obat Keras", jenis})
		}
		var item []line
		for u := 1; u <= 4; u++ {
			un := get(r, fmt.Sprintf("SATUAN%d", u))
			if un == "" {
				continue
			}
			isi := num(get(r, fmt.Sprintf("KONVERSI%d", u)))
			if u == 1 {
				isi = 1
			} else if isi <= 0 {
				satuan = append(satuan, flag{code, name, "Satuan " + un + " tanpa isi/konversi, baris dilewati", ""})
				continue
			}
			if strings.ContainsAny(un, "/") || un == "PPN" {
				satuan = append(satuan, flag{code, name, "Nama satuan tidak lazim", un})
			}
			bc := get(r, fmt.Sprintf("BARCODE%d", u))
			if bc != "" {
				if !barcodeOK.MatchString(bc) {
					bcode = append(bcode, flag{code, name, "Barcode bukan angka 8-14 digit, tidak diimpor (scan ulang di HP)", bc})
					bc = ""
				} else if o, dup := seenBarcode[bc]; dup {
					bcode = append(bcode, flag{code, name, "Barcode sama dengan " + o, bc})
					bc = ""
				} else {
					seenBarcode[bc] = code
				}
			}
			buy := num(get(r, fmt.Sprintf("HARGAPOKOK%d", u)))
			p := make([]float64, 6)
			p[0] = num(get(r, fmt.Sprintf("HJ%d", u)))
			for l := 2; l <= 6; l++ {
				p[l-1] = num(get(r, fmt.Sprintf("HJ%d_%d", l, u)))
			}
			if buy > 0 && p[0] > 0 && buy > p[0] {
				harga = append(harga, flag{code, name, "Harga beli lebih tinggi dari harga jual level 1 (" + un + ")", fmt.Sprintf("beli %.2f > jual %.2f", buy, p[0])})
			}
			if u > 1 {
				b1 := num(get(r, "HARGAPOKOK1"))
				if b1 > 0 && buy > 0 {
					if ratio := buy / b1 / isi; ratio < 0.95 || ratio > 1.05 {
						harga = append(harga, flag{code, name, "Harga beli " + un + " tidak sebanding dengan isi", fmt.Sprintf("isi %.0f, rasio %.2f", isi, ratio)})
					}
				}
			}
			l := line{code, name, un, isi, bc, "", g, jenis, "", "", buy, p[0], p[1], p[2], p[3], p[4], p[5], "", "", "", ""}
			if u == 1 {
				l[17] = rackFrom(get(r, "RAK"))
				l[18], l[19] = taxFrom(get(r, "PAJAKINCLUDE"))
				if tp := get(r, "PAJAKINCLUDE"); tp != "11" && tp != "0" && tp != "" {
					pajak = append(pajak, flag{code, name, "PPN selain 11% atau 0%: jenis pajak dikosongkan, periksa", "PAJAKINCLUDE=" + tp})
				}
				l[20] = noteFrom(get(r, "KETERANGAN"))
				l[8] = get(r, "MEREK")
				if m := num(get(r, "STOKMIN")); m > 0 {
					l[9] = m
				}
			}
			for i := range l {
				if i >= 10 {
					if v, isF := l[i].(float64); isF {
						l[i] = math.Round(v*100) / 100
					}
				}
			}
			item = append(item, l)
		}
		if q := num(get(r, "STOKAWAL")); q > 0 {
			if ed, ok := guessED(get(r, "RAK"), get(r, "KETERANGAN")); ok {
				if ed.Year() > 2035 || ed.Before(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
					stokOddED = append(stokOddED, flag{code, name, "ED tidak wajar (sudah lewat atau terlalu jauh), periksa fisiknya", ed.Format("02-01-2006")})
				}
				stok = append(stok, stokRow{code, "MIGRASI", ed, q})
			} else {
				stokNoED = append(stokNoED, flag{code, name, "Ada stok tapi ED tidak terbaca di kolom Rak / Keterangan; hitung lewat opname HP", fmt.Sprintf("stok %v", q)})
			}
		}
		if len(item) > 0 {
			lines = append(lines, item)
		}
	}
	for k, v := range nameCodes {
		if len(v) > 1 {
			nama = append(nama, flag{strings.Join(v, " ; "), k, "Nama sama dengan kode berbeda, putuskan gabung atau tetap terpisah", ""})
		}
	}

	_ = os.MkdirAll(out, 0o755)
	write := func(path string, data [][]line) int {
		x := excelize.NewFile()
		sh := "Item Level"
		x.SetSheetName("Sheet1", sh)
		for i, h := range heads {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			x.SetCellValue(sh, c, h)
		}
		n := 2
		for _, it := range data {
			for _, l := range it {
				for i, v := range l {
					c, _ := excelize.CoordinatesToCellName(i+1, n)
					if s, isS := v.(string); isS && s == "" {
						continue
					}
					x.SetCellValue(sh, c, v)
				}
				n++
			}
		}
		_ = x.SaveAs(path)
		return n - 2
	}
	part, cur, count, total := 1, [][]line{}, 0, 0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		p := filepath.Join(out, fmt.Sprintf("item-level-%d.xlsx", part))
		n := write(p, cur)
		fmt.Printf("%s: %d baris\n", p, n)
		total += n
		part++
		cur, count = nil, 0
	}
	for _, it := range lines {
		if count+len(it) > maxLinesPerFile || len(cur) >= 1000 { // batas importer: 1000 item per file
			flush()
		}
		cur, count = append(cur, it), count+len(it)
	}
	flush()

	rep := excelize.NewFile()
	first := true
	sheet := func(name string, fl []flag) {
		if first {
			rep.SetSheetName("Sheet1", name)
			first = false
		} else {
			rep.NewSheet(name)
		}
		for i, h := range []string{"Kode", "Nama", "Masalah", "Nilai"} {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			rep.SetCellValue(name, c, h)
		}
		for r, x := range fl {
			for i, v := range []string{x.kode, x.nama, x.masalah, x.nilai} {
				c, _ := excelize.CoordinatesToCellName(i+1, r+2)
				rep.SetCellValue(name, c, v)
			}
		}
		fmt.Printf("cek-manual / %-16s %d\n", name, len(fl))
	}
	sheet("Nama Ganda", nama)
	sheet("Barcode Dibuang", bcode)
	sheet("Kode Aneh", kode)
	sheet("Golongan Ditebak", gol)
	sheet("Harga Janggal", harga)
	sheet("Satuan Aneh", satuan)
	sheet("PPN Perlu Dicek", pajak)
	sheet("Stok Tanpa ED", stokNoED)
	sheet("ED Tidak Wajar", stokOddED)
	writeStok(out, stok2rows(stok))
	_ = rep.SaveAs(filepath.Join(out, "cek-manual.xlsx"))
	fmt.Println("total item", len(lines), "total baris", total)
}

var edRe = regexp.MustCompile(`(?:^|[^0-9])(0[1-9]|1[0-2])\.(\d{2})(?:[^0-9]|$)`)

// guessED: ED dari kolom Rak (dua ED atau lebih: yang paling awal, aman untuk FEFO), bila kosong dari baris penerimaan terakhir di Keterangan.
func guessED(rak, ket string) (time.Time, bool) {
	var best time.Time
	found := false
	for _, m := range edRe.FindAllStringSubmatch(rak, -1) {
		t := edDate(m[1], m[2])
		if !found || t.Before(best) {
			best, found = t, true
		}
	}
	if found {
		return best, true
	}
	ls := strings.Split(ket, "\n")
	for i := len(ls) - 1; i >= 0; i-- {
		if m := edRe.FindAllStringSubmatch(ls[i], -1); len(m) > 0 {
			last := m[len(m)-1]
			return edDate(last[1], last[2]), true
		}
	}
	return time.Time{}, false
}

func edDate(mm, yy string) time.Time {
	m, _ := strconv.Atoi(mm)
	y, _ := strconv.Atoi(yy)
	return time.Date(2000+y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC) // hari terakhir bulan itu
}

type stokRow struct {
	code, batch string
	ed          time.Time
	qty         float64
}

func stok2rows(in []stokRow) [][]interface{} {
	out := make([][]interface{}, 0, len(in))
	for _, r := range in {
		out = append(out, []interface{}{r.code, gudangStok, r.batch, r.ed.Format("02/01/2006"), r.qty})
	}
	return out
}

// writeStok: file impor Stok Awal; satu sheet maksimal 1000 baris (batas importer).
func writeStok(out string, rows [][]interface{}) {
	x := excelize.NewFile()
	for i := 0; i*1000 < len(rows); i++ {
		sh := fmt.Sprintf("Stok Awal %d", i+1)
		_, _ = x.NewSheet(sh)
		for c, h := range []string{"Kode Item", "Gudang", "No. Batch", "ED", "Jumlah"} {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = x.SetCellValue(sh, cell, h)
		}
		for j, r := range rows[i*1000 : min(len(rows), (i+1)*1000)] {
			for c, v := range r {
				cell, _ := excelize.CoordinatesToCellName(c+1, j+2)
				_ = x.SetCellValue(sh, cell, v)
			}
		}
	}
	_ = x.DeleteSheet("Sheet1")
	_ = x.SaveAs(filepath.Join(out, "stok-awal-apotek-a.xlsx"))
	fmt.Println("stok-awal-apotek-a.xlsx:", len(rows), "baris")
}

var edToken = regexp.MustCompile(`^(0[1-9]|1[0-2])\.\d{2}$`)
var receiptLine = regexp.MustCompile(`^\d{2}/\d{2}/\d{2}\b`)

// rackFrom: kolom Rak lama memuat lokasi rak dan ED (mm.yy) bercampur. Ambil hanya kode lokasi, buang token ED.
func rackFrom(raw string) string {
	var keep []string
	for _, t := range strings.Fields(raw) {
		if edToken.MatchString(t) {
			continue
		}
		keep = append(keep, t)
	}
	out := strings.Join(keep, " ")
	if len([]rune(out)) > 100 {
		out = string([]rune(out)[:100])
	}
	return out
}

// taxFrom: PAJAKINCLUDE lama (persen PPN yang termasuk di harga) → Jenis Pajak + Pajak Include %.
// 11 → PPN 11%; 0 → Non Pajak; 10 dan nilai lain: jenis dikosongkan (persen tetap disimpan) lalu diperiksa manual; 100 dianggap salah input.
func taxFrom(raw string) (string, interface{}) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return "", ""
	}
	switch {
	case v == 11:
		return "PPN 11%", 11.0
	case v == 0:
		return "Non Pajak", 0.0
	case v > 0 && v <= 30:
		return "", v
	}
	return "", ""
}

// noteFrom: ambil bentuk kemasan (baris bukan riwayat penerimaan). Baris "dd/mm/yy PEMASOK 5BOX mm.yy" adalah riwayat, tidak dibawa.
func noteFrom(raw string) string {
	var keep []string
	for _, l := range strings.Split(raw, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || receiptLine.MatchString(l) {
			continue
		}
		keep = append(keep, l)
	}
	out := strings.Join(keep, " | ")
	if len([]rune(out)) > 255 {
		out = string([]rune(out)[:255])
	}
	return out
}
