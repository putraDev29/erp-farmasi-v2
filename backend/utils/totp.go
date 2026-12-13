package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// TOTP (RFC 6238) untuk aplikasi authenticator: Google Authenticator, Microsoft Authenticator, Authy.
// Kode 6 angka, berganti tiap 30 detik, algoritma SHA1 (bawaan semua aplikasi authenticator).

const totpPeriod = 30

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret membuat rahasia acak 160 bit dalam bentuk base32 (yang dipindai lewat QR).
func NewTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return b32.EncodeToString(buf), nil
}

// TOTPURL: isi QR untuk aplikasi authenticator.
func TOTPURL(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func totpAt(secret string, counter int64) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(strings.ReplaceAll(secret, " ", "")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", code), nil
}

// TOTPCode: kode yang berlaku pada waktu t (dipakai untuk pengujian).
func TOTPCode(secret string, t time.Time) string {
	c, _ := totpAt(secret, t.Unix()/totpPeriod)
	return c
}

// VerifyTOTP mencocokkan kode dengan toleransi ±1 langkah (±30 detik, jam HP sedikit meleset).
// Mengembalikan nomor langkah yang cocok; kode dengan langkah <= lastCounter ditolak (tidak bisa dipakai ulang).
func VerifyTOTP(secret, code string, lastCounter int64, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	base := now.Unix() / totpPeriod
	for _, d := range []int64{0, -1, 1} {
		ctr := base + d
		if ctr <= lastCounter {
			continue
		}
		want, err := totpAt(secret, ctr)
		if err == nil && hmac.Equal([]byte(want), []byte(code)) {
			return ctr, true
		}
	}
	return 0, false
}

// ===== Enkripsi rahasia TOTP di database (AES-GCM, kunci dari JWT secret) =====

func totpKey(appSecret string) []byte {
	k := sha256.Sum256([]byte("totp-secret|" + appSecret))
	return k[:]
}

func EncryptSecret(plain, appSecret string) (string, error) {
	block, err := aes.NewCipher(totpKey(appSecret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func DecryptSecret(enc, appSecret string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(totpKey(appSecret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("rahasia rusak")
	}
	out, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// ===== Kode cadangan (dipakai bila HP authenticator hilang / rusak) =====

const backupAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // tanpa 0/O/1/I agar tidak tertukar

// NewBackupCodes membuat n kode sekali pakai berbentuk XXXX-XXXX.
func NewBackupCodes(n int) ([]string, error) {
	codes := make([]string, 0, n)
	buf := make([]byte, 8)
	for i := 0; i < n; i++ {
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		var sb strings.Builder
		for j, b := range buf {
			if j == 4 {
				sb.WriteByte('-')
			}
			sb.WriteByte(backupAlphabet[int(b)%len(backupAlphabet)])
		}
		codes = append(codes, sb.String())
	}
	return codes, nil
}

// NormalizeBackupCode: huruf besar, tanpa spasi/strip.
func NormalizeBackupCode(code string) string {
	r := strings.NewReplacer("-", "", " ", "")
	return strings.ToUpper(r.Replace(strings.TrimSpace(code)))
}

// HashBackupCode: kode cadangan disimpan dalam bentuk hash (terikat ke user).
func HashBackupCode(userID, code string) string {
	s := sha256.Sum256([]byte(userID + "|" + NormalizeBackupCode(code)))
	return hex.EncodeToString(s[:])
}
