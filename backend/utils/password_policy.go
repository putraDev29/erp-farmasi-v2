package utils

import (
	"errors"
	"strings"
	"unicode"
)

// Password yang terlalu umum / pernah jadi password bawaan sistem: selalu ditolak.
var commonPasswords = map[string]bool{
	"admin123": true, "gudang123": true, "password123": true, "password": true, "12345678": true, "123456789": true,
	"1234567890": true, "qwerty123": true, "admin1234": true, "abcd1234": true, "password1": true, "11111111": true,
	"00000000": true, "87654321": true, "kasir123": true, "sales123": true, "apotek123": true, "farmasi123": true,
}

// ValidatePassword: aturan password akun ERP & aplikasi HP.
// Minimal 8 karakter, ada huruf dan angka, tidak memuat username, bukan password umum.
func ValidatePassword(pw, username string) error {
	if len([]rune(pw)) < 8 {
		return errors.New("Password minimal 8 karakter")
	}
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return errors.New("Password harus berisi huruf dan angka")
	}
	lp := strings.ToLower(pw)
	if u := strings.ToLower(strings.TrimSpace(username)); len(u) >= 3 && strings.Contains(lp, u) {
		return errors.New("Password tidak boleh memuat username")
	}
	if commonPasswords[lp] {
		return errors.New("Password terlalu umum, gunakan yang lain")
	}
	return nil
}
