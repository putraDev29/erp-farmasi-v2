package services

import "testing"

func TestAllocateOpenBoxes(t *testing.T) {
	cases := []struct {
		name      string
		perBox    float64
		rem       map[string]float64
		scanned   map[string]int
		wantBoxes map[string]int
		wantRem   map[string]float64
	}{
		{"penuh 2 dus", 10, nil, map[string]int{"A": 20}, map[string]int{"A": 2}, map[string]float64{"A": 0}},
		{"sebagian 12 dari 20", 10, nil, map[string]int{"A": 12}, map[string]int{"A": 2}, map[string]float64{"A": 8}},
		{"hanya 8 → 1 dus terbuka, sisa 2", 10, nil, map[string]int{"A": 8}, map[string]int{"A": 1}, map[string]float64{"A": 2}},
		{"sisa 8 dihabiskan", 10, map[string]float64{"A": 8}, map[string]int{"A": 8}, map[string]int{"A": 0}, map[string]float64{"A": 0}},
		{"sisa 8 + dus baru (18)", 10, map[string]float64{"A": 8}, map[string]int{"A": 18}, map[string]int{"A": 1}, map[string]float64{"A": 0}},
		{"sisa 8, scan 3 → sisa 5", 10, map[string]float64{"A": 8}, map[string]int{"A": 3}, map[string]int{"A": 0}, map[string]float64{"A": 5}},
		{"dua batch", 10, map[string]float64{"A": 4}, map[string]int{"A": 4, "B": 5}, map[string]int{"A": 0, "B": 1}, map[string]float64{"A": 0, "B": 5}},
		{"batch tanpa scan tetap", 10, map[string]float64{"A": 6}, map[string]int{}, map[string]int{"A": 0}, map[string]float64{"A": 6}},
	}
	for _, c := range cases {
		got := AllocateOpenBoxes(c.perBox, c.rem, c.scanned)
		for b, want := range c.wantBoxes {
			if got[b].NewBoxes != want || got[b].Remainder != c.wantRem[b] {
				t.Errorf("%s batch %s: dus %d sisa %g, harus dus %d sisa %g", c.name, b, got[b].NewBoxes, got[b].Remainder, want, c.wantRem[b])
			}
		}
	}
}
