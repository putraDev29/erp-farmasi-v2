package services

import (
	"testing"

	"farmasi/backend/models"

	"github.com/google/uuid"
)

func TestFitRacks(t *testing.T) {
	strip, box := uuid.New(), uuid.New()
	mult := map[uuid.UUID]float64{box: 10}
	for _, c := range []struct{ total, wantBox, wantStrip float64 }{
		{58, 50, 8}, // pas: tidak berubah
		{55, 50, 5}, // kurang 3: diambil dari strip
		{47, 40, 0}, // strip habis, 1 box dibuka (sisa 7 belum ditempatkan)
		{0, 0, 0},
	} {
		rows := []models.RackStock{{UnitID: box, Qty: 50}, {UnitID: strip, Qty: 8}}
		FitRacks(rows, mult, c.total)
		if rows[0].Qty != c.wantBox || rows[1].Qty != c.wantStrip {
			t.Errorf("total %g: box %g strip %g, mau %g %g", c.total, rows[0].Qty, rows[1].Qty, c.wantBox, c.wantStrip)
		}
	}
}
