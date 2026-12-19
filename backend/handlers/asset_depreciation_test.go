package handlers

import (
	"testing"
	"time"

	"farmasi/backend/models"
)

// Seluruh umur aset: jumlah bulannya tepat dan nilai buku akhir sama dengan nilai sisa.
func TestDeprecAmountHabisTepat(t *testing.T) {
	for _, x := range []struct {
		cost, salvage, opening float64
		life, months           int
	}{{10_000_000, 0, 0, 48, 48}, {9_999_999.99, 1_000_000, 0, 36, 36}, {1000, 0, 0, 7, 7}, {12_000_000, 0, 3_000_000, 48, 36}, {100, 0, 0, 48, 48}, {5_000_001, 1, 0, 240, 240}, {0.01, 0, 0, 12, 1}} {
		a := &models.FixedAsset{AcquisitionCost: x.cost, SalvageValue: x.salvage, UsefulLifeMonths: x.life, AccumulatedDeprec: x.opening, BookValue: round2(x.cost - x.opening)}
		n := 0
		for ; deprecAmount(a) > 0 && n < 1000; n++ {
			a.BookValue = round2(a.BookValue - deprecAmount(a))
		}
		if n != x.months || a.BookValue != x.salvage {
			t.Errorf("%+v: %d bulan, nilai buku akhir %.2f", x, n, a.BookValue)
		}
	}
}

func TestDeprecStatus(t *testing.T) {
	a := &models.FixedAsset{AcquisitionCost: 1200, BookValue: 1200, UsefulLifeMonths: 12, Status: "ACTIVE", DeprecStart: "2025-11", AcquisitionDate: time.Date(2025, 11, 3, 0, 0, 0, 0, time.UTC)}
	closed := closedPeriods{"2025-11": true, "2025-12": true}
	for _, x := range []struct {
		period, last string
		done         bool
		closed       closedPeriods
		want, next   string
	}{
		{"2025-11", "", false, nil, depReady, "2025-11"},
		{"2025-10", "", false, nil, depEarly, "2025-11"},
		{"2025-12", "", false, nil, depGap, "2025-11"},
		{"2025-12", "2025-12", true, nil, depDone, "2026-01"},
		{"2026-01", "2025-12", false, nil, depReady, "2026-01"},
		{"2026-01", "", false, closed, depReady, "2026-01"}, // tahun tertutup dilewati
	} {
		if got, next := deprecStatus(a, x.period, x.last, x.done, x.closed); got != x.want || next != x.next {
			t.Errorf("%+v: %s %s", x, got, next)
		}
	}
	a.UsefulLifeMonths = 0
	if got, _ := deprecStatus(a, "2025-11", "", false, nil); got != depNever {
		t.Error(got)
	}
}
