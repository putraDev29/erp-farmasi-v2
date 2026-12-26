package handlers

import (
	"bytes"
	"fmt"
	"testing"
)

func TestRenderTablePDF(t *testing.T) {
	req := tablePDFReq{
		Title: "Daftar Item", Subtitle: "Total 300 item", Landscape: true,
		Columns: []tablePDFCol{{Title: "Kode", Weight: 1}, {Title: "Nama Item", Weight: 3}, {Title: "Harga Jual", Weight: 2, Align: "R"}},
	}
	for i := 0; i < 300; i++ {
		req.Rows = append(req.Rows, []string{fmt.Sprintf("UJI-%03d", i), "PARACETAMOL 500 MG TABLET dengan nama yang sangat panjang sekali sampai harus dipotong ke baris berikutnya", "Tablet: Rp 350\nStrip: Rp 3.500\nBox: Rp 35.000"})
	}
	b, err := renderTablePDF(req)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Fatalf("bukan PDF: %q", b[:8])
	}
	if n := bytes.Count(b, []byte("/Type /Page\n")); n < 5 {
		t.Fatalf("300 baris bertingkat harus lebih dari satu halaman, dapat %d", n)
	}
	// tabel kosong tetap menghasilkan PDF
	if e, err := renderTablePDF(tablePDFReq{Title: "Kosong", Columns: []tablePDFCol{{Title: "A"}}}); err != nil || !bytes.HasPrefix(e, []byte("%PDF")) {
		t.Fatalf("tabel kosong gagal: %v", err)
	}
}
