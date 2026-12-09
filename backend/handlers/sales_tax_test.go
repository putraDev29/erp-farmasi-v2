package handlers

import (
	"math"
	"testing"
)

func TestSalesTax(t *testing.T) {
	for _, c := range []struct {
		base, pct  float64
		include    bool
		tax, addOn float64
	}{
		{111000, 11, true, 11000, 0},
		{100000, 11, false, 11000, 11000},
		{112000, 12, true, 12000, 0},
		{100000, 0, true, 0, 0},
		{100000, 0, false, 0, 0},
	} {
		tax, addOn := salesTax(c.base, c.pct, c.include)
		if math.Abs(tax-c.tax) > 0.001 || math.Abs(addOn-c.addOn) > 0.001 {
			t.Errorf("%+v: dapat pajak %v, tambahan %v", c, tax, addOn)
		}
	}
}
