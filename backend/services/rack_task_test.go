package services

import (
	"testing"

	"github.com/google/uuid"
)

func ru(name string, mult float64, rack string, qtyUnits float64) RackLayoutUnit {
	return RackLayoutUnit{UnitID: uuid.New(), Name: name, Mult: mult, Rack: rack, Qty: qtyUnits * mult}
}

func TestPlanReplenish(t *testing.T) {
	cases := []struct {
		name     string
		units    []RackLayoutUnit
		unplaced float64
		min      float64
		want     int // jumlah tugas
		wantTo   float64
	}{
		{"sisa di atas batas: tanpa tugas", []RackLayoutUnit{ru("STRIP", 1, "E-01", 4), ru("DUS", 10, "D-01", 5)}, 0, 3, 0, 0},
		{"sisa tepat 3: tugas muncul", []RackLayoutUnit{ru("STRIP", 1, "E-01", 3), ru("DUS", 10, "D-01", 5)}, 0, 3, 1, 10},
		{"rak eceran kosong", []RackLayoutUnit{ru("STRIP", 1, "E-01", 0), ru("DUS", 10, "D-01", 2)}, 0, 3, 1, 10},
		{"rak dus kosong, tidak ada sumber", []RackLayoutUnit{ru("STRIP", 1, "E-01", 1), ru("DUS", 10, "D-01", 0)}, 0, 3, 0, 0},
		{"rak dus kosong tapi ada stok belum ditempatkan", []RackLayoutUnit{ru("STRIP", 1, "E-01", 1), ru("DUS", 10, "D-01", 0)}, 10, 3, 1, 10},
		{"belum ditempatkan kurang dari 1 dus", []RackLayoutUnit{ru("STRIP", 1, "E-01", 1), ru("DUS", 10, "D-01", 0)}, 9, 3, 0, 0},
		{"rak eceran belum diberi nama: diabaikan", []RackLayoutUnit{ru("STRIP", 1, "", 0), ru("DUS", 10, "D-01", 5)}, 0, 3, 0, 0},
		{"rasio tidak bulat: diabaikan", []RackLayoutUnit{ru("STRIP", 1, "E-01", 0), ru("DUS", 2.5, "D-01", 5)}, 0, 3, 0, 0},
		{"hanya satu satuan", []RackLayoutUnit{ru("STRIP", 1, "E-01", 0)}, 100, 3, 0, 0},
		{"batas dihitung dalam satuan rak itu (box, bukan satuan dasar)", []RackLayoutUnit{ru("TAB", 1, "", 0), ru("STRIP", 10, "S-01", 2), ru("DUS", 100, "D-01", 3)}, 0, 3, 1, 10},
	}
	for _, c := range cases {
		got := PlanReplenish(c.units, c.unplaced, c.min)
		if len(got) != c.want {
			t.Fatalf("%s: tugas = %d, mau %d (%+v)", c.name, len(got), c.want, got)
		}
		if c.want > 0 && got[0].ToQty != c.wantTo {
			t.Fatalf("%s: isi hasil = %v, mau %v", c.name, got[0].ToQty, c.wantTo)
		}
	}
}

// Tiga tingkat: strip dan box sama-sama menipis → dua tugas berantai (strip dari box, box dari dus).
func TestPlanReplenishChain(t *testing.T) {
	units := []RackLayoutUnit{ru("STRIP", 1, "E-01", 1), ru("BOX", 10, "B-01", 2), ru("DUS", 100, "D-01", 4)}
	got := PlanReplenish(units, 0, 3)
	if len(got) != 2 {
		t.Fatalf("tugas = %d, mau 2 (%+v)", len(got), got)
	}
	if got[0].From != 1 || got[0].To != 0 || got[0].ToQty != 10 {
		t.Fatalf("tugas strip salah: %+v", got[0])
	}
	if got[1].From != 2 || got[1].To != 1 || got[1].ToQty != 10 {
		t.Fatalf("tugas box salah: %+v", got[1])
	}
}
