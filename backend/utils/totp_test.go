package utils

import (
	"testing"
	"time"
)

// Vektor uji RFC 6238 (SHA1, 6 angka terakhir).
func TestTOTPRFC6238(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // "12345678901234567890"
	cases := map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"}
	for ts, want := range cases {
		if got := TOTPCode(secret, time.Unix(ts, 0)); got != want {
			t.Errorf("t=%d: got %s want %s", ts, got, want)
		}
	}
	now := time.Unix(1234567890, 0)
	ctr, ok := VerifyTOTP(secret, "005924", 0, now)
	if !ok {
		t.Fatal("kode berlaku ditolak")
	}
	if _, ok := VerifyTOTP(secret, "005924", ctr, now); ok {
		t.Fatal("kode yang sama boleh dipakai ulang")
	}
	if _, ok := VerifyTOTP(secret, TOTPCode(secret, now.Add(-30*time.Second)), 0, now); !ok {
		t.Fatal("toleransi 30 detik tidak jalan")
	}
	if _, ok := VerifyTOTP(secret, TOTPCode(secret, now.Add(-90*time.Second)), 0, now); ok {
		t.Fatal("kode lama 90 detik masih diterima")
	}
}

func TestSecretEncryptAndBackup(t *testing.T) {
	enc, err := EncryptSecret("ABC", "k")
	if err != nil {
		t.Fatal(err)
	}
	if d, err := DecryptSecret(enc, "k"); err != nil || d != "ABC" {
		t.Fatal("dekripsi gagal")
	}
	if _, err := DecryptSecret(enc, "lain"); err == nil {
		t.Fatal("kunci lain bisa membuka")
	}
	codes, _ := NewBackupCodes(10)
	if len(codes) != 10 || len(codes[0]) != 9 {
		t.Fatalf("format kode cadangan: %v", codes)
	}
	if HashBackupCode("u", codes[0]) != HashBackupCode("u", " "+toLower(codes[0])) {
		t.Fatal("normalisasi kode cadangan")
	}
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
