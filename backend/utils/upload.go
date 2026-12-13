package utils

import (
	"path/filepath"
	"strings"
)

// Jenis berkas yang boleh diunggah. HTML, SVG, skrip, dan berkas program ditolak
// karena bisa dijalankan browser saat dibuka dari folder /uploads.
var (
	ImageExts    = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true}
	DocumentExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".pdf": true,
		".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".csv": true, ".txt": true}
	SPExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".pdf": true}
)

// UploadExt: ekstensi berkas (huruf kecil) bila termasuk daftar yang diizinkan.
func UploadExt(name string, allowed map[string]bool) (string, bool) {
	ext := strings.ToLower(filepath.Ext(filepath.Base(name)))
	return ext, allowed[ext]
}

// AllowedList: teks daftar ekstensi untuk pesan kesalahan.
func AllowedList(allowed map[string]bool) string {
	var out []string
	for _, e := range []string{".pdf", ".jpg", ".jpeg", ".png", ".webp", ".gif", ".doc", ".docx", ".xls", ".xlsx", ".csv", ".txt"} {
		if allowed[e] {
			out = append(out, strings.ToUpper(strings.TrimPrefix(e, ".")))
		}
	}
	return strings.Join(out, ", ")
}
