package services

import (
	"testing"
	"time"
)

func TestExpiryBarcode(t *testing.T) {
	exp := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	if got := BuildExpiryBarcode(" ab/65 667 ", exp); got != "261118AB65667" {
		t.Fatalf("isi barcode: %s", got)
	}
	cases := []struct {
		label, stored string
		want          bool
	}{
		{"26111865667", "", true},
		{"26121265667", "ITM-1/65667/261212", true},
		{"65667/261212", "26121265667", true},
		{"26111965667", "", false},
		{"261118", "", false},
		{"65667/261118", "", true},       // label lama
		{"ITM-1/65667/261118", "", true}, // label lama
		{"itm-1/lama/261118", "ITM-1/LAMA/261118", true},
		{"65667/261212", "ITM-1/65667/261212", true}, // ED di barcode beda dari ED batch
		{"ITM-1/65667/261212", "65667/261212", true},
		{"261212", "ITM-1/65667/261212", false},
		{"ITM-2/65667/261118", "", false}, // label lama obat lain
		{"65667/261119", "", false},
		{"65668/261118", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := MatchExpiryBarcode(c.label, c.stored, "ITM-1", "65667", exp); got != c.want {
			t.Errorf("%q = %v", c.label, got)
		}
	}
}
