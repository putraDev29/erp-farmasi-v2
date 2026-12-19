package handlers

import (
	"strings"
	"testing"
	"time"

	"farmasi/backend/models"
)

func TestSupplierLicenseMsg(t *testing.T) {
	today := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	past, same := today.AddDate(0, 0, -1), today
	if m := supplierLicenseMsg(&models.Supplier{Name: "A"}, today); m != "" {
		t.Errorf("tanggal kosong tidak boleh menolak: %s", m)
	}
	if m := supplierLicenseMsg(&models.Supplier{Name: "A", PBFLicenseExpiryDate: &same}, today); m != "" {
		t.Errorf("hari terakhir masih berlaku: %s", m)
	}
	if m := supplierLicenseMsg(&models.Supplier{Name: "A", CDOBLicenseExpiryDate: &past}, today); !strings.Contains(m, "CDOB") {
		t.Errorf("CDOB habis harus ditolak: %q", m)
	}
}

func TestCreditIncrease(t *testing.T) {
	for _, c := range []struct {
		changed             bool
		before, after, want float64
	}{{false, 100, 80, 0}, {false, 100, 100, 0}, {false, 100, 150, 150}, {true, 100, 80, 80}} {
		if got := creditIncrease(c.changed, c.before, c.after); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}
