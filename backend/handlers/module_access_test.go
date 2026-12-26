package handlers

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Setiap endpoint yang butuh login harus punya aturan hak modul (atau sengaja "cukup login").
func TestEveryProtectedRouteHasRule(t *testing.T) {
	src, err := os.ReadFile("../routes/routes.go")
	if err != nil {
		t.Skip(err)
	}
	re := regexp.MustCompile(`protected\.(GET|POST|PUT|PATCH|DELETE)\("([^"]+)"`)
	for _, mt := range re.FindAllStringSubmatch(string(src), -1) {
		path := paramSeg.ReplaceAllString(mt[2], "/*")
		if findRule(path) == nil {
			t.Errorf("tanpa aturan hak modul: %s %s", mt[1], mt[2])
		}
	}
}

func TestActionFor(t *testing.T) {
	cases := []struct{ m, path, pat, want string }{
		{"GET", "/sales/orders", "/sales/orders", "open"},
		{"POST", "/sales/orders", "/sales/orders", "create"},
		{"POST", "/sales/orders/*/approve", "/sales/orders", "edit"},
		{"PUT", "/sales/orders/*", "/sales/orders", "edit"},
		{"DELETE", "/sales/orders/*", "/sales/orders", "delete"},
		{"POST", "/accounting/journals/manual", "/accounting/journals", "create"},
	}
	for _, c := range cases {
		if got := actionFor(c.m, c.path, c.pat); got != c.want {
			t.Errorf("%s %s = %s, harap %s", c.m, c.path, got, c.want)
		}
	}
	if r := findRule("/sales/orders/*/ship"); r == nil || !strings.Contains(strings.Join(r.roles, ","), "Gudang") {
		t.Error("kirim SO dari aplikasi Gudang harus tetap boleh")
	}
}

// Periksa & Terima (gudang) harus memakai aturan yang sama dengan Verifikasi gudang, bukan aturan umum /purchases.
func TestStartReceiveSharesReceiveRule(t *testing.T) {
	recv, start := findRule("/purchases/*/receive"), findRule("/purchases/*/start-receive")
	if recv == nil || start == nil {
		t.Fatal("aturan receive / start-receive tidak ditemukan")
	}
	if start.pat != "/purchases/*/start-receive" {
		t.Fatalf("start-receive jatuh ke aturan umum %q, petugas Gudang akan ditolak", start.pat)
	}
	if len(start.roles) != len(recv.roles) {
		t.Fatalf("peran start-receive %v harus sama dengan receive %v", start.roles, recv.roles)
	}
}
