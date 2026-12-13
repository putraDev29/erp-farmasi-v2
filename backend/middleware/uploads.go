package middleware

import (
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// UploadHeaders: berkas di /uploads ditampilkan apa adanya tanpa bisa menjalankan skrip.
//   - nosniff: browser tidak menebak jenis berkas (mis. .txt berisi HTML tidak dianggap halaman)
//   - CSP sandbox: halaman/SVG yang terlanjur tersimpan tidak bisa menjalankan skrip
//   - selain gambar & PDF: diunduh, tidak dibuka di browser
func UploadHeaders() gin.HandlerFunc {
	view := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".pdf": true}
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		ext := strings.ToLower(filepath.Ext(c.Request.URL.Path))
		if ext != ".pdf" { // penampil PDF Chrome tidak jalan di bawah CSP sandbox
			h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
		}
		if !view[ext] {
			h.Set("Content-Disposition", "attachment")
		}
		c.Next()
	}
}
