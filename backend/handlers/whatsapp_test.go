package handlers

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"farmasi/backend/models"
	"farmasi/backend/services"
)

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"0812-3456-7890": "6281234567890", "+62 812 3456 7890": "6281234567890", "6281234567890": "6281234567890", "81234567890": "6281234567890",
		"+62 0812 3456 7890": "6281234567890", "0561-572028": "", "": "", "-": "", "0812": "", "+65 9123 4567": "6591234567",
	} {
		if got := services.NormalizePhone(in); got != want {
			t.Errorf("%q = %q, seharusnya %q", in, got, want)
		}
	}
}

func TestDocLocked(t *testing.T) {
	for _, x := range []struct {
		table, method string
		row           map[string]interface{}
		want          bool
	}{
		{"sales", http.MethodDelete, map[string]interface{}{"status": "SELESAI"}, true},
		{"sales", http.MethodDelete, map[string]interface{}{"status": "MENUNGGU_PENGIRIMAN"}, false},
		{"sales", http.MethodPut, map[string]interface{}{"status": "POSTED", "type": "POS"}, false},
		{"sales", http.MethodPut, map[string]interface{}{"status": "POSTED", "type": "BACKOFFICE"}, true},
		{"purchases", http.MethodDelete, map[string]interface{}{"status": "DRAFT", "is_verified": true}, true},
		{"purchases", http.MethodDelete, map[string]interface{}{"status": "DRAFT", "verification_status": "MENUNGGU_PENERIMAAN"}, false},
		{"purchase_orders", http.MethodDelete, map[string]interface{}{"status": "COMPLETED"}, true},
		{"customer_payments", http.MethodDelete, map[string]interface{}{"status": "POSTED"}, false},
	} {
		if got := docLocked(x.table, x.method, x.row); got != x.want {
			t.Errorf("%s %s %v = %v", x.method, x.table, x.row, got)
		}
	}
}

func TestDocumentText(t *testing.T) {
	for n, want := range map[int64]string{0: "Nol", 10: "Sepuluh", 11: "Sebelas", 15: "Lima Belas", 100: "Seratus", 121: "Seratus Dua Puluh Satu", 1000: "Seribu", 2500: "Dua Ribu Lima Ratus", 100000: "Seratus Ribu"} {
		if got := terbilang(n); got != want {
			t.Errorf("%d = %q", n, got)
		}
	}
	if num2(1234567.5) != "1.234.567,50" || num2(-999) != "-999,00" {
		t.Error(num2(1234567.5), num2(-999))
	}
	po := models.PurchaseOrder{OrderNo: "PO/2026/12/00054", Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local)}
	if a, b := spNumber(&po, 0, 1), spNumber(&po, 1, 2); a != "54/BJP/12/26" || b != "54-B/BJP/12/26" {
		t.Error(a, b)
	}
	s := approvalText(models.ApprovalRequest{Action: "Hapus", DocNo: "INV/1", Changes: "A\nB"}, "Budi", "012345")
	if !strings.Contains(s, "👉 *012345* 👈") || !strings.Contains(s, "- A\n- B\n") {
		t.Error(s)
	}
}

// Faktur panjang: banyak halaman, teks panjang, dan huruf khusus tidak membuat PDF gagal.
func TestLongPDF(t *testing.T) {
	d := newPDF()
	rows := [][]string{}
	for i := 0; i < 150; i++ {
		rows = append(rows, []string{"1", strings.Repeat("PARACETAMOL 500 MG ", 1+i%6), "B1 / 12-2027", "1", "Tablet / Kaplet", "1,00", "0,00", "1,00"})
	}
	d.table(invoiceCols, rows)
	d.totals([][2]string{{"Total – “uji”", "1,00"}})
	b, err := d.bytes()
	if err != nil || d.PageCount() < 4 || !strings.HasPrefix(string(b), "%PDF") {
		t.Fatal(err, d.PageCount())
	}
}

func TestNewCode(t *testing.T) {
	for i := 0; i < 2000; i++ {
		if c, err := newCode(); err != nil || len(c) != 6 || strings.Trim(c, "0123456789") != "" {
			t.Fatal(c, err)
		}
	}
}
