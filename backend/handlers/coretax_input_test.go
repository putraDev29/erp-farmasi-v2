package handlers

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

func ctDay(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func ctDoc(no, ref, status string, dpp, vat float64) *models.CoretaxInputInvoice {
	return &models.CoretaxInputInvoice{BaseModel: models.BaseModel{ID: uuid.New()}, TaxInvoiceNo: no, Reference: ref, Status: status, SalePrice: dpp, VAT: vat,
		SellerNPWP: "0015887250092000", SellerName: "BINA SAN PRIMA", TaxDate: ctDay("2026-11-03"), PeriodMonth: 11, PeriodYear: 2026, IsValid: true}
}

func ctBuy(inv, taxNo string, dpp, vat float64) *ctPurchase {
	return &ctPurchase{ID: uuid.New(), InvoiceNo: "PI/" + inv, PBFInvoiceNo: inv, TaxInvoiceNo: taxNo, Subtotal: dpp, TaxAmount: vat, Status: "POSTED",
		SupplierName: "PT. BINA SAN PRIMA", Date: ctDay("2026-11-04")}
}

func TestMatchCoretax(t *testing.T) {
	const n1, n2, n3 = "04002600000000001", "04002600000000002", "04012600000000001"
	cases := []struct {
		name   string
		docs   []*models.CoretaxInputInvoice
		buys   []*ctPurchase
		status []string
		issue  string
	}{
		{"nomor & nilai sama", []*models.CoretaxInputInvoice{ctDoc(n1, "X", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("X", "040.026-00.000000001", 417000, 45870.4)}, []string{ctMatch}, ""},
		{"PPN beda", []*models.CoretaxInputInvoice{ctDoc(n1, "X", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("X", n1, 417000, 50040)}, []string{ctDiff}, "PPN di ERP lebih besar Rp 4.170"},
		{"cocok dari referensi", []*models.CoretaxInputInvoice{ctDoc(n1, "SE006 | FKPTK/202611/00540", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("FKPTK/202611/00540", "", 417000, 45870)}, []string{ctFillNo}, "belum diisi"},
		{"nomor lama 16 digit", []*models.CoretaxInputInvoice{ctDoc("00100002600001234", "X", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("X", "010.000-26.00001234", 417000, 45870)}, []string{ctMatch}, ""},
		{"nomor kosong & PPN beda", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("AAAA1", "", 417000, 50040)}, []string{ctDiff}, "PPN di ERP"},
		{"usulan nilai sama", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("BBBB2", "", 417000, 45870)}, []string{ctConfirm}, "nomornya belum cocok"},
		{"tidak ada di ERP", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "APPROVED", 417000, 45870)}, nil, []string{ctNoERP}, ""},
		{"batal tanpa pembelian diabaikan", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "CANCELED", 417000, 45870)}, nil, []string{ctInactive}, ""},
		{"batal tapi masih dipakai", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "CANCELED", 417000, 45870)}, []*ctPurchase{ctBuy("AAAA1", n1, 417000, 45870)}, []string{ctDiff}, "sudah dibatalkan"},
		{"diganti: pasang ke nomor baru", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "AMENDED", 417000, 45870), ctDoc(n3, "AAAA1", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("AAAA1", n1, 417000, 45870)}, []string{ctInactive, ctDiff}, "berbeda"},
		{"faktur ganda", []*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "APPROVED", 417000, 45870), ctDoc(n2, "AAAA1", "APPROVED", 417000, 45870)}, []*ctPurchase{ctBuy("AAAA1", n1, 417000, 45870)}, []string{ctDiff, ctNoERP}, "Faktur ganda"},
	}
	for _, c := range cases {
		rows, _ := matchCoretax(c.docs, c.buys)
		all := ""
		for i, r := range rows {
			if r.Status != c.status[i] {
				t.Errorf("%s: baris %d = %s, harap %s (%v)", c.name, i, r.Status, c.status[i], r.Issues)
			}
			all += strings.Join(r.Issues, ";")
		}
		if !strings.Contains(all, c.issue) {
			t.Errorf("%s: masalah %q tidak memuat %q", c.name, all, c.issue)
		}
	}
	// Penjual berbeda dengan nomor invoice yang kebetulan sama tidak boleh dipasangkan
	p := ctBuy("AAAA1", "", 417000, 45870)
	p.SupplierName = "PT KIMIA FARMA TRADING"
	if rows, _ := matchCoretax([]*models.CoretaxInputInvoice{ctDoc(n1, "AAAA1", "APPROVED", 417000, 45870)}, []*ctPurchase{p}); rows[0].Status != ctNoERP {
		t.Error("penjual berbeda ikut dipasangkan:", rows[0].Status)
	}
}

func TestSameCompanyName(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"PT ENSEVAL PUTERA MEGATRADING TBK.", "PT. ENSEVAL PUTERA MEGATRADING", true},
		{"ANUGRAH ARGON MEDICA", "PT. ANUGERAH ARGON MEDICA", true},
		{"ANUGRAH ARGON MEDICA", "PT ANUGERAH PHARMINDO LESTARI", false},
		{"CASH", "CASHMERE", false},
	} {
		if got := sameCompanyName(c.a, c.b); got != c.want {
			t.Errorf("%s / %s = %v", c.a, c.b, got)
		}
	}
}

func TestParseCoretax(t *testing.T) {
	for s, want := range map[string]float64{" Rp6,391,578 ": 6391578, "6391578": 6391578, "Rp6.391.578": 6391578, "1.234.567,5": 1234567.5, "0": 0, "": 0, "417000.25": 417000.25} {
		if v, err := parseCoretaxAmount(s); err != nil || v != want {
			t.Errorf("%q = %v %v", s, v, err)
		}
	}
	f := excelize.NewFile()
	for i, row := range [][]any{
		{"NPWP Penjual", "Nama Penjual", "Nomor Faktur Pajak", "Tanggal Faktur Pajak", "Masa Pajak", "Tahun", "Status Faktur", " Harga Jual/Penggantian/DPP ", " PPN ", "Referensi"},
		{"0015887250092000", "BINA SAN PRIMA", "04002600457976419", "2026-11-03T00:00:00", "November", "2026", "APPROVED", 417000, 45870, "SE006 | FKPTK/202611/00540"},
		{"0015887250092000", "BINA SAN PRIMA", "4.0026E+16", "2026-11-03T00:00:00", "November", "2026", "APPROVED", 417000, 45870, "X"},
	} {
		_ = f.SetSheetRow("Sheet1", "A"+string(rune('1'+i)), &row)
	}
	var b bytes.Buffer
	_ = f.Write(&b)
	docs, errs, err := parseCoretaxXLSX(b.Bytes())
	if err != nil || len(docs) != 1 || len(errs) != 1 || docs[0].PeriodMonth != 11 || docs[0].Total != 462870 || !docs[0].IsValid {
		t.Fatal(docs, errs, err)
	}
	_ = f.SetCellValue("Sheet1", "I1", "Pajak")
	b.Reset()
	_ = f.Write(&b)
	if _, _, err := parseCoretaxXLSX(b.Bytes()); err == nil || !strings.Contains(err.Error(), "PPN") {
		t.Error("kolom hilang harus ditolak:", err)
	}
}

func TestCheckCoretaxItems(t *testing.T) {
	item := func(qty, price float64) models.PurchaseItem {
		return models.PurchaseItem{BaseModel: models.BaseModel{ID: uuid.New()}, ProductID: uuid.New(), Qty: qty, UnitPrice: price}
	}
	p := &models.Purchase{Subtotal: 350000, TaxAmount: 38500, TaxPercent: 11, Items: []models.PurchaseItem{item(10, 20000), item(1, 150000)}}
	its, _, _ := checkCoretaxItems(p, nil, ctDoc("1", "", "APPROVED", 350000, 38500))
	if its[0].Result != "SESUAI" || its[1].Result != "SESUAI" {
		t.Error("harus sesuai", its)
	}
	its, _, _ = checkCoretaxItems(p, nil, ctDoc("1", "", "APPROVED", 200000, 22000)) // barang ke-2 tidak ada di faktur
	if its[0].Result != "TIDAK_PASTI" || its[1].Result != "DICEK" {
		t.Error("barang ke-2 harus dicurigai", its)
	}
	its, _, _ = checkCoretaxItems(p, nil, ctDoc("1", "", "APPROVED", 310000, 34100)) // qty barang ke-1 lebih 2
	if its[0].Result != "DICEK" || its[1].Result != "TIDAK_PASTI" {
		t.Error("qty barang ke-1 harus dicurigai", its)
	}
}

// No. Faktur Pajak yang sudah tercatat di pembelian lebih kuat daripada pasangan manual yang salah pilih.
func TestMatchCoretaxNumberBeatsManual(t *testing.T) {
	d := ctDoc("04002600000000001", "AAAA1", "APPROVED", 417000, 45870)
	right, wrong := ctBuy("AAAA1", d.TaxInvoiceNo, 417000, 45870), ctBuy("BBBB2", "", 400000, 44000)
	d.PurchaseID = &wrong.ID
	if rows, _ := matchCoretax([]*models.CoretaxInputInvoice{d}, []*ctPurchase{wrong, right}); rows[0].Purchase != right || rows[0].Status != ctMatch {
		t.Error("harusnya dipasangkan lewat nomor:", rows[0].Status)
	}
	right.TaxInvoiceNo = ""
	if rows, _ := matchCoretax([]*models.CoretaxInputInvoice{d}, []*ctPurchase{wrong, right}); rows[0].Purchase != wrong {
		t.Error("pasangan manual harus dipakai bila nomornya belum tercatat")
	}
}
