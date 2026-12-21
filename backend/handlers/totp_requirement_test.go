package handlers

import (
	"testing"

	"farmasi/backend/models"
)

func TestTOTPRequirement(t *testing.T) {
	for _, c := range []struct {
		role, client  string
		totp, blocked bool
	}{
		{"Gudang", clientMobile, true, false}, {"Checker", clientMobile, true, false},
		{"Sales", clientMobile, true, false}, {"Sopir", clientMobile, true, false},
		{"Gudang", clientWeb, true, false}, {"Sales", clientWeb, false, true},
		{"Keuangan", clientWeb, true, false}, {"Keuangan", clientMobile, false, true},
		{"PELANGGAN", clientMobile, false, false},
	} {
		need, msg := totpRequirement(&models.User{Roles: []models.Role{{Name: c.role}}}, c.client)
		if need != c.totp || (msg != "") != c.blocked {
			t.Errorf("%s %s: totp=%v pesan=%q", c.role, c.client, need, msg)
		}
	}
}
