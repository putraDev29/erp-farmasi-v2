package handlers

import "testing"

func TestValidateNewUserIdentity(t *testing.T) {
	cases := []struct {
		user, email, name string
		ok                bool
	}{
		{"kasir_1", "kasir1@toko.co.id", "Kasir Satu", true},
		{"a.b-c_9", "a@b.com", "A", true},
		{"uji 7 e", "a@b.com", "A", false},
		{"ab", "a@b.com", "A", false},
		{"kasir_1", "bukan-email", "A", false},
		{"kasir_1", "a@b", "A", false},
		{"kasir_1", "Nama <a@b.com>", "A", false},
		{"kasir_1", "a@b.com", "   ", false},
	}
	for _, c := range cases {
		got := validateNewUserIdentity(c.user, c.email, c.name) == ""
		if got != c.ok {
			t.Errorf("validateNewUserIdentity(%q,%q,%q) ok=%v, want %v", c.user, c.email, c.name, got, c.ok)
		}
	}
}
