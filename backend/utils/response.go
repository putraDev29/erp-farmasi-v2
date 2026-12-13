package utils

import (
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Error   interface{} `json:"error,omitempty"`
}

type PaginatedData struct {
	Items      interface{} `json:"items"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

func SendSuccess(c *gin.Context, message string, data interface{}) {
	c.JSON(http.StatusOK, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func SendCreated(c *gin.Context, message string, data interface{}) {
	c.JSON(http.StatusCreated, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func SendError(c *gin.Context, statusCode int, message string, err interface{}) {
	// Alur picking di HP: catat alasan penolakan agar mudah ditelusuri
	if c.Request != nil && strings.Contains(c.Request.URL.Path, "/fulfillment/") {
		log.Printf("[Fulfillment] %d %s %s: %s", statusCode, c.Request.Method, c.Request.URL.Path, message)
	}
	if looksTechnical(message) {
		log.Printf("[Error %d] pesan teknis disembunyikan: %s", statusCode, message)
		message = "Terjadi kesalahan saat memproses data. Coba lagi atau hubungi Admin."
	}
	c.JSON(statusCode, APIResponse{
		Success: false,
		Message: message,
		Error:   safeErrorDetail(c, statusCode, err),
	})
}

// safeErrorDetail: rincian teknis (pesan database, nama tabel/kolom, error server) tidak dikirim ke pengguna,
// hanya dicatat di log server. Set DEBUG_ERRORS=true di .env untuk menampilkannya saat pengembangan.
func safeErrorDetail(c *gin.Context, statusCode int, err interface{}) interface{} {
	if err == nil || os.Getenv("DEBUG_ERRORS") == "true" {
		return err
	}
	txt := ""
	switch v := err.(type) {
	case string:
		txt = v
	case error:
		txt = v.Error()
	default:
		return err // data terstruktur (mis. daftar baris bermasalah) tetap dikirim
	}
	if txt == "" {
		return nil
	}
	if statusCode < 500 && !looksTechnical(txt) {
		return txt
	}
	path := ""
	if c.Request != nil {
		path = c.Request.Method + " " + c.Request.URL.Path
	}
	log.Printf("[Error %d] %s: %s", statusCode, path, txt)
	return nil
}

func SendPaginated(c *gin.Context, message string, items interface{}, total int64, page, pageSize int) {
	totalPages := int((total + int64(pageSize) - 1) / int64(pageSize))
	if totalPages == 0 {
		totalPages = 1
	}

	c.JSON(http.StatusOK, APIResponse{
		Success: true,
		Message: message,
		Data: PaginatedData{
			Items:      items,
			Total:      total,
			Page:       page,
			PageSize:   pageSize,
			TotalPages: totalPages,
		},
	})
}

// SortDir: arah urutan dari parameter permintaan, hanya ASC atau DESC
// (nilai lain diabaikan supaya tidak bisa disisipi perintah SQL lewat ORDER BY).
func SortDir(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "asc") {
		return "ASC"
	}
	return "DESC"
}

// looksTechnical: teks berisi pesan database / sistem yang tidak perlu dilihat pengguna.
func looksTechnical(txt string) bool {
	if os.Getenv("DEBUG_ERRORS") == "true" {
		return false
	}
	low := strings.ToLower(txt)
	for _, k := range []string{"sqlstate", "pq:", "error:", "relation ", "violates", "syntax error", "duplicate key", "constraint", "gorm", "dial tcp", "no such file", "panic", "runtime error"} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}
