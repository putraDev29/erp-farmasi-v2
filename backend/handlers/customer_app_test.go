package handlers

import (
	"strings"
	"testing"

	"farmasi/backend/models"
)

func TestCustomerDocsComplete(t *testing.T) {
	mk := func(specs ...string) (out []models.DocumentAttachment) {
		for _, s := range specs {
			p := strings.Split(s, ":")
			out = append(out, models.DocumentAttachment{DocumentType: p[0], ApprovalStatus: p[1]})
		}
		return
	}
	full := []string{"NIB:APPROVED", "IZIN_OPERASIONAL:APPROVED", "NPWP:APPROVED", "SIPA:APPROVED", "STRA:APPROVED"}
	cases := []struct {
		name string
		docs []string
		want bool
	}{
		{"satu dokumen belum cukup", full[:1], false},
		{"lengkap", full, true},
		{"bundel", []string{"BUNDLE_ALL:APPROVED"}, true},
		{"masih ada menunggu", append([]string{"SK_APJ:PENDING"}, full...), false},
		{"ditolak sudah diganti", append(append([]string{}, full...), "NIB:REJECTED"), true},
		{"unggahan terbaru ditolak", append([]string{"NIB:REJECTED"}, full...), false},
	}
	for _, tc := range cases {
		if got := customerDocsComplete(mk(tc.docs...)); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}
