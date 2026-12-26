package handlers

import (
	"strings"
	"testing"

	"farmasi/backend/models"
)

func TestApprovalRulesUseKnownScopes(t *testing.T) {
	for key, r := range approvalRules {
		if !contains(approvalScopes, r.scope) {
			t.Errorf("%s memakai cakupan %q yang tidak ada di approvalScopes", key, r.scope)
		}
		if r.table == "" || r.doc == "" || r.action == "" {
			t.Errorf("%s: table, doc, dan action wajib diisi", key)
		}
		if !strings.Contains(key, "/:id") {
			t.Errorf("%s: aturan persetujuan butuh parameter :id supaya baris transaksinya bisa dibaca", key)
		}
	}
	for _, k := range []string{
		"DELETE /accounting/cash-transactions/:id", "DELETE /accounting/deposits/:id",
		"DELETE /inventory/item-entries/:id", "DELETE /inventory/item-exits/:id",
		"DELETE /inventory/transfers/:id", "DELETE /inventory/transfer-orders/:id",
		"DELETE /inventory/initial-stock/:id", "DELETE /inventory/opname/:id",
	} {
		if _, ok := approvalRules[k]; !ok {
			t.Errorf("aturan persetujuan untuk %s hilang", k)
		}
	}
	// Cakupan baru tidak boleh menyala sendiri pada perusahaan yang sudah memakai bawaan.
	if contains(defaultApprovalScopes, "stock") {
		t.Error("cakupan stock tidak boleh masuk bawaan")
	}
}

func TestWaSafeNeutralizesFormatting(t *testing.T) {
	got := waSafe("  *KODE*  _tebal_ ~coret~ `blok` \n baris  baru ")
	for _, bad := range []string{"*", "_", "~", "`", "\n"} {
		if strings.Contains(got, bad) {
			t.Errorf("waSafe masih memuat %q: %q", bad, got)
		}
	}
	if got != "KODE tebal -coret- 'blok' baris baru" {
		t.Errorf("hasil tidak sesuai: %q", got)
	}
}

func TestApprovalTextKeepsOnlyRealCodeBold(t *testing.T) {
	ap := models.ApprovalRequest{Action: "Hapus Kas", DocNo: "KM/1", Party: "*Palsu*", Amount: 1000,
		Reason: "*KODE OTORISASI* _owner setuju_", Changes: "Catatan: *a* → _b_"}
	txt := approvalText(ap, "Petugas *X*", "123456")
	for _, s := range []string{"*Palsu*", "*KODE OTORISASI* _owner", "*X*", "*a*", "_b_"} {
		if strings.Contains(txt, s) {
			t.Errorf("teks petugas lolos dengan format: %q", s)
		}
	}
	if !strings.Contains(txt, "*123456*") {
		t.Error("kode asli harus tetap tampil tebal")
	}
}
