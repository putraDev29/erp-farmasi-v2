package handlers

import (
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// Sel angka Excel bertitik desimal tidak boleh dibaca sebagai ribuan, dan nomor panjang yang rusak harus ditolak.
func TestImportReadXlsx(t *testing.T) {
	f := excelize.NewFile()
	set := func(c string, v interface{}) {
		if err := f.SetCellValue("Sheet1", c, v); err != nil {
			t.Fatal(err)
		}
	}
	for i, h := range []string{"NAMA item ", "Berat", "Harga Beli", "Barcode", "Harga Jual", "Golongan", "Lain"} {
		c, _ := excelize.CoordinatesToCellName(i+1, 3)
		set(c, h)
	}
	set("A1", "Daftar Barang")
	set("A4", "Obat A")
	set("B4", 1.125)
	set("C4", "1.125")
	set("D4", 8991234567890)
	set("E4", "Rp 1.500,50")
	set("F4", "gol")
	set("A5", "Obat B")
	set("D5", 1234567890123456789.0)
	set("F5", "KERAS")
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	_, sheet, grid, err := readImportFile(".xlsx", buf.Bytes(), "")
	if err != nil || sheet != "Sheet1" {
		t.Fatal(sheet, err)
	}
	lines, unknown, err := importKinds["item-single-price"].readLines(grid)
	if err != nil || len(lines) != 2 || len(unknown) != 1 {
		t.Fatalf("%v %v %v", lines, unknown, err)
	}
	v := lines[0].vals
	if lines[0].n != 4 || v["Weight"] != 1.13 || v["buy"] != 1125.0 || v["barcode"] != "8991234567890" || v["price1"] != 1500.5 {
		t.Fatalf("%+v", lines[0])
	}
	if lines[0].err == nil || lines[1].err == nil || lines[1].vals["DrugClassification"] != "OBAT_KERAS" {
		t.Fatalf("%+v %+v", lines[0].err, lines[1])
	}
}

func TestImportDates(t *testing.T) {
	c := date("X", "X")
	want := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, x := range []importCell{{"31/12/2027", false}, {"2027-12-31", false}, {"46752", true}, {"46752.5", true}} {
		if v, err := c.parse(x); err != nil || v != want {
			t.Errorf("%v: %v %v", x, v, err)
		}
	}
	for _, x := range []importCell{{"12/31/2027", false}, {"5", true}, {"besok", false}} {
		if v, err := c.parse(x); err == nil {
			t.Errorf("%v harus ditolak: %v", x, v)
		}
	}
}

// Semua judul dan sebutan kolom harus merujuk satu kolom saja, dan contoh filenya bisa dibaca kembali.
func TestImportTemplates(t *testing.T) {
	for slug, k := range importKinds {
		seen := map[string]string{}
		for i := range k.cols {
			for _, h := range append([]string{k.cols[i].Header}, k.cols[i].Alias...) {
				if o, dup := seen[importHeaderKey(h)]; dup && o != k.cols[i].Key {
					t.Errorf("%s: judul %q milik %s dan %s", slug, h, o, k.cols[i].Key)
				}
				seen[importHeaderKey(h)] = k.cols[i].Key
			}
		}
		b, err := buildImportTemplate(k)
		if err != nil {
			t.Fatal(slug, err)
		}
		_, _, grid, err := readImportFile(".xlsx", b, "Contoh")
		if err != nil {
			t.Fatal(slug, err)
		}
		lines, unknown, err := k.readLines(grid)
		if err != nil || len(unknown) > 0 || len(lines) != len(k.samples) {
			t.Errorf("%s: %v %v %d", slug, err, unknown, len(lines))
		}
		for _, l := range lines {
			if l.err != nil {
				t.Errorf("%s: %v", slug, l.err)
			}
		}
	}
}
