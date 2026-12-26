package handlers

import (
	"testing"

	"farmasi/backend/models"
)

func TestCashCounterAccountAllowed(t *testing.T) {
	acc := func(typ, sub string, header bool) models.Account {
		return models.Account{Type: typ, Subtype: sub, IsHeader: header}
	}
	cases := []struct {
		name string
		typ  string
		a    models.Account
		want bool
	}{
		{"masuk ke pendapatan", "IN", acc("REVENUE", "SALES", false), true},
		{"masuk ke modal", "IN", acc("EQUITY", "EQUITY", false), true},
		{"masuk ke kewajiban", "IN", acc("LIABILITY", "PAYABLE", false), true},
		{"masuk ke beban ditolak", "IN", acc("EXPENSE", "OPERATING_EXPENSE", false), false},
		{"masuk ke aset ditolak", "IN", acc("ASSET", "INVENTORY", false), false},
		{"keluar ke beban", "OUT", acc("EXPENSE", "OPERATING_EXPENSE", false), true},
		{"keluar ke aset tetap", "OUT", acc("ASSET", "FIXED_ASSET", false), true},
		{"keluar ke kewajiban", "OUT", acc("LIABILITY", "PAYABLE", false), true},
		{"keluar ke modal (prive)", "OUT", acc("EQUITY", "EQUITY", false), true},
		{"keluar ke pendapatan ditolak", "OUT", acc("REVENUE", "SALES", false), false},
		{"kas/bank ditolak di masuk", "IN", acc("ASSET", "CASH_BANK", false), false},
		{"kas/bank ditolak di keluar", "OUT", acc("ASSET", "CASH_BANK", false), false},
		{"akun header ditolak", "IN", acc("REVENUE", "SALES", true), false},
		{"transfer tidak dibatasi", "TRANSFER", acc("ASSET", "CASH_BANK", false), true},
	}
	for _, c := range cases {
		if got := cashCounterAccountAllowed(c.typ, c.a); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
