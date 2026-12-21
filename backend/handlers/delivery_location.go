package handlers

// Titik lokasi tujuan antar (per pelanggan), dipakai tombol peta / navigasi pengantar.
// Diisi Admin / Gudang di web (tempel link Google Maps atau koordinat), atau pengantar dari HP saat di lokasi.

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const coordNum = `(-?\d{1,3}(?:\.\d+)?)`

// Urutan penting: !3d!4d = titik tempat, @ = hanya tengah layar peta.
var coordPatterns = []*regexp.Regexp{
	regexp.MustCompile(`!3d` + coordNum + `!4d` + coordNum),
	regexp.MustCompile(`[?&](?:q|query|destination|ll)=(?:loc:)?` + coordNum + `,\s*` + coordNum),
	regexp.MustCompile(`@` + coordNum + `,` + coordNum),
	regexp.MustCompile(`^\s*` + coordNum + `\s*,\s*` + coordNum + `\s*$`),
}

// parseLocation membaca "lat, lng" atau link Google Maps panjang.
func parseLocation(text string) (lat, lng float64, ok bool) {
	if s, err := url.QueryUnescape(text); err == nil {
		text = s // "+" menjadi spasi, %2C menjadi koma
	}
	for _, p := range coordPatterns {
		if m := p.FindStringSubmatch(text); m != nil {
			lat, _ = strconv.ParseFloat(m[1], 64)
			lng, _ = strconv.ParseFloat(m[2], 64)
			return lat, lng, validPosition(&lat, &lng)
		}
	}
	return 0, 0, false
}

// POST /fulfillment/ship/location {customer_id, latitude, longitude} atau {customer_id, location}
func (h *SalesHandler) SetDeliveryLocation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		CustomerID uuid.UUID `json:"customer_id"`
		Latitude   *float64  `json:"latitude"`
		Longitude  *float64  `json:"longitude"`
		Location   string    `json:"location"`
	}
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	if text := strings.TrimSpace(req.Location); text != "" {
		lat, lng, ok := parseLocation(text)
		if !ok {
			utils.SendError(c, http.StatusBadRequest, "Titik tidak terbaca. Tempel koordinat (mis. -6.200000, 106.816666) atau link Google Maps yang panjang, bukan link pendek maps.app.goo.gl.", nil)
			return
		}
		req.Latitude, req.Longitude = &lat, &lng
	}
	if !validPosition(req.Latitude, req.Longitude) {
		utils.SendError(c, http.StatusBadRequest, "Titik lokasi tidak valid", nil)
		return
	}
	if !isFulfillmentAdmin(c) && !isUserGudang(c) {
		var n int64 // pengantar: hanya pelanggan yang sedang ia antar
		database.DB.Raw(`SELECT COUNT(*) FROM sales s JOIN sales_deliveries sd ON sd.company_id = s.company_id AND sd.delivery_no = s.delivery_order_no AND sd.deleted_at IS NULL
			WHERE s.company_id = ? AND s.customer_id = ? AND s.deleted_at IS NULL AND s.status IN ('DIKIRIM', 'SELESAI') AND sd.proof_at IS NULL AND sd.driver_id = ?`,
			companyID, req.CustomerID, userID).Scan(&n)
		if n == 0 {
			utils.SendError(c, http.StatusForbidden, "Titik lokasi hanya bisa disimpan untuk pelanggan yang sedang Anda antar", nil)
			return
		}
	}
	var cust models.Customer
	if database.DB.Where("id = ? AND company_id = ?", req.CustomerID, companyID).First(&cust).Error != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", nil)
		return
	}
	old := "belum ada"
	if cust.Latitude != nil && cust.Longitude != nil {
		old = fmt.Sprintf("%.6f, %.6f", *cust.Latitude, *cust.Longitude)
	}
	// UpdateColumns: updated_at tetap, supaya form pelanggan yang sedang dibuka tidak dianggap bentrok
	if err := database.DB.Model(&cust).UpdateColumns(map[string]interface{}{"latitude": *req.Latitude, "longitude": *req.Longitude}).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan titik lokasi", err.Error())
		return
	}
	database.DB.Create(&models.AuditLog{
		CompanyID: companyID, UserID: userID, Category: "MASTER DATA", Action: "TITIK LOKASI", Entity: "PELANGGAN",
		EntityID: cust.ID.String(), DocNo: cust.Code, Status: "Sukses", IPAddress: c.ClientIP(), CreatedAt: time.Now(),
		Description: fmt.Sprintf("Titik lokasi %s: %s → %.6f, %.6f (oleh %s)", cust.Name, old, *req.Latitude, *req.Longitude, ffUserName(userID)),
	})
	utils.SendSuccess(c, "Titik lokasi "+cust.Name+" disimpan", nil)
}
