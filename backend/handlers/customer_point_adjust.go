package handlers

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	pointAdjOpening = "OPENING"
	pointAdjClosing = "CLOSING"
)

func parsePointDate(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
	return t, err == nil
}

func endOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
}

func currentUserIDPtr(c *gin.Context) *uuid.UUID {
	if v, ok := c.Get("user_id"); ok {
		if id, ok := v.(uuid.UUID); ok && id != uuid.Nil {
			return &id
		}
	}
	return nil
}

// ==========================================
// SALDO AWAL POINT
// ==========================================

// GetPointOpeningBalances: daftar saldo awal point semua pelanggan.
func (h *SalesHandler) GetPointOpeningBalances(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rows []models.CustomerPointAdjustment
	database.DB.Preload("Customer").
		Where("company_id = ? AND type = ?", companyID, pointAdjOpening).
		Order("date ASC, created_at ASC").Find(&rows)
	total := 0.0
	for _, r := range rows {
		total += r.Points
	}
	utils.SendSuccess(c, "Saldo awal point pelanggan", gin.H{"items": rows, "total_points": total})
}

// SavePointOpeningBalance: simpan saldo awal point seorang pelanggan
// (satu baris per pelanggan; disimpan ulang bila sudah ada).
func (h *SalesHandler) SavePointOpeningBalance(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		CustomerID uuid.UUID `json:"customer_id"`
		Date       string    `json:"date"`
		Points     float64   `json:"points"`
		Notes      string    `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data saldo awal point tidak valid", err.Error())
		return
	}
	if req.CustomerID == uuid.Nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih pelanggan terlebih dahulu", nil)
		return
	}
	if req.Points <= 0 || req.Points != math.Floor(req.Points) {
		utils.SendError(c, http.StatusBadRequest, "Jumlah point harus bilangan bulat lebih dari 0", nil)
		return
	}
	date, ok := parsePointDate(req.Date)
	if !ok {
		utils.SendError(c, http.StatusBadRequest, "Tanggal saldo awal tidak valid", nil)
		return
	}

	var cust models.Customer
	if err := database.DB.Where("id = ? AND company_id = ?", req.CustomerID, companyID).First(&cust).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pelanggan tidak ditemukan", nil)
		return
	}

	// Saldo awal tidak boleh diubah ke tanggal setelah Tutup Point terakhir yang sudah diproses
	// melewati tanggal tersebut — supaya point yang sudah dihanguskan tidak berubah.
	var lastClose models.CustomerPointAdjustment
	if err := database.DB.Where("company_id = ? AND type = ?", companyID, pointAdjClosing).
		Order("date DESC").First(&lastClose).Error; err == nil && !date.After(lastClose.Date) {
		utils.SendError(c, http.StatusBadRequest,
			fmt.Sprintf("Tanggal saldo awal harus setelah Tutup Point terakhir (%s). Batalkan Tutup Point dulu bila ingin mengubah saldo sebelum tanggal itu.",
				lastClose.Date.Format("02/01/2006")), nil)
		return
	}

	var row models.CustomerPointAdjustment
	err := database.DB.Where("company_id = ? AND customer_id = ? AND type = ?", companyID, cust.ID, pointAdjOpening).First(&row).Error
	if err == nil && !row.Date.After(lastClose.Date) && lastClose.ID != uuid.Nil {
		utils.SendError(c, http.StatusBadRequest, "Saldo awal pelanggan ini sudah ikut diproses Tutup Point, tidak dapat diubah", nil)
		return
	}
	row.CompanyID = companyID
	row.CustomerID = cust.ID
	row.Type = pointAdjOpening
	row.Date = date
	row.Points = req.Points
	row.Notes = strings.TrimSpace(req.Notes)
	if row.Notes == "" {
		row.Notes = "Saldo awal point"
	}
	row.CreatedBy = currentUserIDPtr(c)
	if err := database.DB.Omit("Customer").Save(&row).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan saldo awal point", err.Error())
		return
	}
	row.Customer = &cust
	utils.SendSuccess(c, "Saldo awal point "+cust.Name+" tersimpan", row)
}

func (h *SalesHandler) DeletePointOpeningBalance(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var row models.CustomerPointAdjustment
	if err := database.DB.Where("id = ? AND company_id = ? AND type = ?", id, companyID, pointAdjOpening).First(&row).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Saldo awal point tidak ditemukan", nil)
		return
	}
	var closed int64
	database.DB.Model(&models.CustomerPointAdjustment{}).
		Where("company_id = ? AND type = ? AND date >= ?", companyID, pointAdjClosing, row.Date).Count(&closed)
	if closed > 0 {
		utils.SendError(c, http.StatusBadRequest, "Saldo awal ini sudah ikut diproses Tutup Point, tidak dapat dihapus. Batalkan Tutup Point terlebih dahulu.", nil)
		return
	}
	if err := database.DB.Delete(&row).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghapus saldo awal point", err.Error())
		return
	}
	utils.SendSuccess(c, "Saldo awal point dihapus", nil)
}

// ==========================================
// TUTUP POINT (hanguskan sisa point per tanggal)
// ==========================================

type pointCloseLine struct {
	CustomerID   uuid.UUID `json:"customer_id"`
	CustomerCode string    `json:"customer_code"`
	CustomerName string    `json:"customer_name"`
	Balance      float64   `json:"balance"`
}

func pointCloseCandidates(companyID uuid.UUID, asOf time.Time) []pointCloseLine {
	balances := pointBalancesAsOf(database.DB, companyID, uuid.Nil, asOf)
	ids := []uuid.UUID{}
	for id, b := range balances {
		if b > 0.0001 {
			ids = append(ids, id)
		}
	}
	lines := []pointCloseLine{}
	if len(ids) == 0 {
		return lines
	}
	var custs []models.Customer
	database.DB.Unscoped().Select("id, code, name").Where("id IN ?", ids).Find(&custs)
	names := map[uuid.UUID]models.Customer{}
	for _, cu := range custs {
		names[cu.ID] = cu
	}
	for _, id := range ids {
		cu := names[id]
		lines = append(lines, pointCloseLine{CustomerID: id, CustomerCode: cu.Code, CustomerName: cu.Name, Balance: balances[id]})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].CustomerName < lines[j].CustomerName })
	return lines
}

func lastPointClosing(companyID uuid.UUID) (models.CustomerPointAdjustment, bool) {
	var last models.CustomerPointAdjustment
	err := database.DB.Where("company_id = ? AND type = ?", companyID, pointAdjClosing).
		Order("date DESC, created_at DESC").First(&last).Error
	return last, err == nil
}

// PreviewPointClosing: daftar pelanggan yang sisa point-nya akan dihanguskan per tanggal.
func (h *SalesHandler) PreviewPointClosing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	date, ok := parsePointDate(c.Query("date"))
	if !ok {
		utils.SendError(c, http.StatusBadRequest, "Tanggal tutup point tidak valid", nil)
		return
	}
	lines := pointCloseCandidates(companyID, endOfDay(date))
	total := 0.0
	for _, l := range lines {
		total += l.Balance
	}
	resp := gin.H{"items": lines, "total_points": total, "customer_count": len(lines)}
	if last, ok := lastPointClosing(companyID); ok {
		resp["last_closing_date"] = last.Date
	}
	utils.SendSuccess(c, "Preview tutup point", resp)
}

// ProcessPointClosing: hanguskan sisa point semua pelanggan per akhir tanggal yang dipilih.
func (h *SalesHandler) ProcessPointClosing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var req struct {
		Date  string `json:"date"`
		Notes string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tutup point tidak valid", err.Error())
		return
	}
	date, ok := parsePointDate(req.Date)
	if !ok {
		utils.SendError(c, http.StatusBadRequest, "Tanggal tutup point tidak valid", nil)
		return
	}
	closeAt := endOfDay(date)
	if closeAt.After(endOfDay(time.Now())) {
		utils.SendError(c, http.StatusBadRequest, "Tanggal tutup point tidak boleh melebihi hari ini", nil)
		return
	}
	if last, ok := lastPointClosing(companyID); ok && !closeAt.After(last.Date) {
		utils.SendError(c, http.StatusBadRequest,
			fmt.Sprintf("Tanggal tutup point harus setelah tutup point terakhir (%s)", last.Date.Format("02/01/2006")), nil)
		return
	}

	lines := pointCloseCandidates(companyID, closeAt)
	if len(lines) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada sisa point pelanggan yang perlu ditutup per tanggal tersebut", nil)
		return
	}

	batch := fmt.Sprintf("TP-%s-%s", date.Format("20060102"), time.Now().Format("150405"))
	notes := strings.TrimSpace(req.Notes)
	if notes == "" {
		notes = "Tutup point per " + date.Format("02/01/2006")
	}
	userID := currentUserIDPtr(c)
	total := 0.0
	tx := database.DB.Begin()
	for _, l := range lines {
		row := models.CustomerPointAdjustment{
			CompanyID:  companyID,
			CustomerID: l.CustomerID,
			Date:       closeAt,
			Type:       pointAdjClosing,
			Points:     -l.Balance,
			BatchNo:    batch,
			Notes:      notes,
			CreatedBy:  userID,
		}
		if err := tx.Create(&row).Error; err != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, "Gagal memproses tutup point", err.Error())
			return
		}
		total += l.Balance
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses tutup point", err.Error())
		return
	}
	utils.SendSuccess(c,
		fmt.Sprintf("Tutup point selesai: %d pelanggan, %s point dihanguskan", len(lines), formatPointNumber(total)),
		gin.H{"batch_no": batch, "customer_count": len(lines), "total_points": total})
}

// GetPointClosingHistory: riwayat proses tutup point (per batch).
func (h *SalesHandler) GetPointClosingHistory(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	type row struct {
		BatchNo       string    `json:"batch_no"`
		Date          time.Time `json:"date"`
		Notes         string    `json:"notes"`
		CustomerCount int64     `json:"customer_count"`
		TotalPoints   float64   `json:"total_points"`
		ProcessedAt   time.Time `json:"processed_at"`
	}
	var rows []row
	database.DB.Model(&models.CustomerPointAdjustment{}).
		Select("batch_no, MAX(date) AS date, MAX(notes) AS notes, COUNT(*) AS customer_count, -SUM(points) AS total_points, MAX(created_at) AS processed_at").
		Where("company_id = ? AND type = ? AND deleted_at IS NULL", companyID, pointAdjClosing).
		Group("batch_no").Order("MAX(date) DESC").Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Riwayat tutup point", rows)
}

// CancelPointClosing: batalkan tutup point (hanya batch terakhir) — point kembali seperti semula.
func (h *SalesHandler) CancelPointClosing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	batch := c.Param("batch")
	last, ok := lastPointClosing(companyID)
	if !ok {
		utils.SendError(c, http.StatusNotFound, "Belum ada proses tutup point", nil)
		return
	}
	if last.BatchNo != batch {
		utils.SendError(c, http.StatusBadRequest, "Hanya tutup point terakhir yang dapat dibatalkan", nil)
		return
	}
	res := database.DB.Where("company_id = ? AND type = ? AND batch_no = ?", companyID, pointAdjClosing, batch).
		Delete(&models.CustomerPointAdjustment{})
	if res.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membatalkan tutup point", res.Error.Error())
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("Tutup point %s dibatalkan (%d pelanggan)", batch, res.RowsAffected), nil)
}

func formatPointNumber(v float64) string {
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

// validatePointSetting memeriksa pengaturan point sebelum disimpan. Tipe lama yang sudah
// tersimpan (prevType) tetap dibolehkan supaya form tidak terkunci karena data warisan.
func validatePointSetting(s *models.CustomerPointSetting, prevType string) string {
	s.PointType = strings.TrimSpace(s.PointType)
	switch s.PointType {
	case "", "TIDAK_MEMAKAI", "POTONGAN", "TUKAR_HADIAH", "POINT_ITEM":
	default:
		if s.PointType != prevType {
			return "Tipe point tidak dikenal"
		}
	}
	active := s.PointType != "" && s.PointType != "TIDAK_MEMAKAI"
	if active && s.InvoiceMultipleAmount <= 0 {
		return "Kelipatan nilai faktur harus lebih dari 0"
	}
	if s.InvoiceMultipleAmount < 0 || s.PointRedeemValue < 0 {
		return "Kelipatan faktur dan nilai tukar point tidak boleh minus"
	}
	if s.PointType == "POTONGAN" && s.PointRedeemValue <= 0 {
		return "Nilai tukar point (Rp per point) harus lebih dari 0 untuk tipe potongan"
	}
	if s.PointValidityDays < 0 {
		return "Masa berlaku point tidak boleh minus"
	}
	for _, p := range []struct{ label, a, b string }{
		{"pengumpulan", s.CollectStartDate, s.CollectEndDate},
		{"penukaran", s.RedeemStartDate, s.RedeemEndDate},
	} {
		st, ok1 := parsePromoDate(p.a)
		en, ok2 := parsePromoDate(p.b)
		if strings.TrimSpace(p.a) != "" && !ok1 || strings.TrimSpace(p.b) != "" && !ok2 {
			return "Tanggal periode " + p.label + " tidak valid"
		}
		if ok1 && ok2 && en.Before(st) {
			return "Periode " + p.label + ": tanggal akhir tidak boleh sebelum tanggal mulai"
		}
	}
	return ""
}
