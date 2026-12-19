package handlers

import (
	"testing"

	"farmasi/backend/models"
)

func TestPoPharmacist(t *testing.T) {
	co := &models.Company{APJName: "apt. A", APJSIPA: "S-1"}
	for _, c := range [][4]string{{"", "", "apt. A", "S-1"}, {"", "S-9", "apt. A", "S-1"}, {"apt. a", "", "apt. a", "S-1"}, {"apt. B", "", "apt. B", ""}, {"apt. B", "S-2", "apt. B", "S-2"}} {
		if n, s := poPharmacist(co, c[0], c[1]); n != c[2] || s != c[3] {
			t.Errorf("%v: %s %s", c, n, s)
		}
	}
}
