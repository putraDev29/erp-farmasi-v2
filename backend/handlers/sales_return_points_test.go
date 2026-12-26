package handlers

import "testing"

func TestPointsReversalFor(t *testing.T) {
	cases := []struct {
		name                                                           string
		earned, redeemed, base, prior, value, priorE, priorR, wantE, wantR float64
	}{
		{"retur penuh membalik semua", 10, 5, 1000, 0, 1000, 0, 0, 10, 5},
		{"retur setengah: didapat ke atas, tukar ke bawah", 3, 3, 1000, 0, 500, 0, 0, 2, 1},
		{"retur kecil berulang tidak lolos pembulatan", 100, 0, 1000, 0, 3, 0, 0, 1, 0},
		{"retur kedua kumulatif", 10, 4, 1000, 400, 400, 4, 1, 4, 2},
		{"retur melebihi faktur tidak melewati batas", 10, 4, 1000, 900, 500, 9, 3, 1, 1},
		{"tanpa nilai atau dasar", 10, 4, 0, 0, 100, 0, 0, 0, 0},
		{"tanpa point", 0, 0, 1000, 0, 1000, 0, 0, 0, 0},
	}
	for _, c := range cases {
		e, r := pointsReversalFor(c.earned, c.redeemed, c.base, c.prior, c.value, c.priorE, c.priorR)
		if e != c.wantE || r != c.wantR {
			t.Errorf("%s: dapat (%v,%v), seharusnya (%v,%v)", c.name, e, r, c.wantE, c.wantR)
		}
	}
}
