package handlers

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// =====================================================================
// Promosi & Point Pelanggan pada transaksi penjualan
//  - Diskon Periode : persen potongan transaksi. Otomatis di Kasir (POS),
//                     opsional di Faktur Penjualan (apply_periodic_discount).
//  - Periode Promosi: informasi promo yang sedang berjalan (ditampilkan di kasir).
//  - Tebus Murah    : bila belanja (di luar item tebus) >= minimal, item promo
//                     boleh dibeli dengan harga tebus, maksimal MaxQty.
//  - Point          : didapat per kelipatan belanja; bila tipe POTONGAN, point
//                     bisa ditukar jadi potongan (nilai per point).
// Semua potongan promo & point digabung ke Sale.Discount sehingga jurnal
// (akun Potongan Penjualan) & total tetap konsisten.
// =====================================================================

var promoDateLayouts = []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05", time.RFC3339, "02/01/2006"}

func parsePromoDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range promoDateLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// isPeriodActive: tanggal kosong = tidak dibatasi; tanggal selesai dihitung sampai akhir hari.
func isPeriodActive(start, end string, now time.Time) bool {
	if st, ok := parsePromoDate(start); ok && now.Before(st) {
		return false
	}
	if en, ok := parsePromoDate(end); ok {
		if len(strings.TrimSpace(end)) <= 10 { // hanya tanggal: berlaku s/d 23:59:59
			en = en.Add(24*time.Hour - time.Second)
		}
		if now.After(en) {
			return false
		}
	}
	return true
}

// activePeriodicDiscount: Diskon Periode aktif dengan prioritas tertinggi (angka prioritas terkecil).
func activePeriodicDiscount(db *gorm.DB, companyID uuid.UUID, now time.Time) *models.PeriodicDiscount {
	var list []models.PeriodicDiscount
	db.Where("company_id = ? AND is_active = ? AND discount_percent > 0", companyID, true).
		Order("priority ASC, created_at ASC").Find(&list)
	for i := range list {
		if isPeriodActive(list[i].StartDate, list[i].EndDate, now) {
			return &list[i]
		}
	}
	return nil
}

func activePeriodicPromotions(db *gorm.DB, companyID uuid.UUID, now time.Time) []models.PeriodicPromotion {
	var list, active []models.PeriodicPromotion
	db.Where("company_id = ? AND is_active = ?", companyID, true).Order("priority ASC, created_at ASC").Find(&list)
	for _, p := range list {
		if isPeriodActive(p.StartDate, p.EndDate, now) {
			active = append(active, p)
		}
	}
	return active
}

func activeTebusMurah(db *gorm.DB, companyID uuid.UUID, now time.Time) []models.TebusMurahPromotion {
	var list, active []models.TebusMurahPromotion
	db.Where("company_id = ? AND is_active = ? AND product_id IS NOT NULL", companyID, true).
		Preload("Product").Preload("Product.BaseUnit").Preload("Unit").
		Order("priority ASC, min_total_spent ASC").Find(&list)
	for _, p := range list {
		if p.Product != nil && isPeriodActive(p.StartDate, p.EndDate, now) {
			active = append(active, p)
		}
	}
	return active
}

// loadPointSetting: pengaturan point perusahaan; enabled=false bila belum diatur / TIDAK_MEMAKAI.
func loadPointSetting(db *gorm.DB, companyID uuid.UUID) (models.CustomerPointSetting, bool) {
	var s models.CustomerPointSetting
	if err := db.Where("company_id = ?", companyID).First(&s).Error; err != nil {
		return s, false
	}
	enabled := s.PointType != "" && s.PointType != "TIDAK_MEMAKAI" && s.InvoiceMultipleAmount > 0
	return s, enabled
}

// isGeneralCustomer: pelanggan umum / non-member (pelanggan default kasir).
func isGeneralCustomer(db *gorm.DB, companyID, custID uuid.UUID, setting models.CustomerPointSetting) bool {
	if custID == uuid.Nil {
		return true
	}
	var cust models.Customer
	if err := db.Select("id, code, name").Where("id = ? AND company_id = ?", custID, companyID).First(&cust).Error; err != nil {
		return true
	}
	general := strings.ToUpper(strings.TrimSpace(setting.GeneralCustomerName))
	if general == "" {
		general = "KASIR"
	}
	code, name := strings.ToUpper(strings.TrimSpace(cust.Code)), strings.ToUpper(strings.TrimSpace(cust.Name))
	return code == "KASIR" || name == "KASIR" || code == general || name == general
}

// customerPointBalance: total point didapat - ditukar dari penjualan yang tidak dibatalkan.
func customerPointBalance(db *gorm.DB, companyID, custID, excludeSaleID uuid.UUID) float64 {
	var bal float64
	q := db.Model(&models.Sale{}).
		Select("COALESCE(SUM(points_earned - points_redeemed), 0)").
		Where("company_id = ? AND customer_id = ? AND status <> 'CANCELLED'", companyID, custID)
	if excludeSaleID != uuid.Nil {
		q = q.Where("id <> ?", excludeSaleID)
	}
	q.Scan(&bal)
	var adj float64
	db.Model(&models.CustomerPointAdjustment{}).
		Select("COALESCE(SUM(points), 0)").
		Where("company_id = ? AND customer_id = ?", companyID, custID).
		Scan(&adj)
	return bal + adj
}

// pointBalancesAsOf: saldo point per pelanggan sampai akhir waktu asOf
// (penjualan + saldo awal + tutup point). custID uuid.Nil = semua pelanggan.
func pointBalancesAsOf(db *gorm.DB, companyID, custID uuid.UUID, asOf time.Time) map[uuid.UUID]float64 {
	type row struct {
		CustomerID uuid.UUID
		Total      float64
	}
	out := map[uuid.UUID]float64{}
	var rows []row
	q := db.Model(&models.Sale{}).
		Select("customer_id, COALESCE(SUM(points_earned - points_redeemed), 0) AS total").
		Where("company_id = ? AND status <> 'CANCELLED' AND date <= ?", companyID, asOf)
	if custID != uuid.Nil {
		q = q.Where("customer_id = ?", custID)
	}
	q.Group("customer_id").Scan(&rows)
	for _, r := range rows {
		out[r.CustomerID] += r.Total
	}
	rows = nil
	q2 := db.Model(&models.CustomerPointAdjustment{}).
		Select("customer_id, COALESCE(SUM(points), 0) AS total").
		Where("company_id = ? AND date <= ?", companyID, asOf)
	if custID != uuid.Nil {
		q2 = q2.Where("customer_id = ?", custID)
	}
	q2.Group("customer_id").Scan(&rows)
	for _, r := range rows {
		out[r.CustomerID] += r.Total
	}
	return out
}

// pointsEarnedFor: point yang didapat dari nilai belanja pada tanggal transaksi.
func pointsEarnedFor(db *gorm.DB, companyID, custID uuid.UUID, setting models.CustomerPointSetting, enabled bool, spend float64, date time.Time) float64 {
	if !enabled || spend <= 0 || !isPeriodActive(setting.CollectStartDate, setting.CollectEndDate, date) {
		return 0
	}
	if !setting.NonMemberEarnPoints && isGeneralCustomer(db, companyID, custID, setting) {
		return 0
	}
	return math.Floor(spend / setting.InvoiceMultipleAmount)
}

type salePromoResult struct {
	PromoCode      string
	PromoPercent   float64
	PromoDiscount  float64
	PointsRedeemed float64
	PointDiscount  float64
}

// applySalePromotions memvalidasi & menerapkan Tebus Murah, Diskon Periode dan tukar point
// ke request (harga item tebus dikunci, req.Discount ditambah potongan promo + point).
// Mengembalikan (hasil, status HTTP, pesan) — status 0 berarti berhasil.
func applySalePromotions(tx *gorm.DB, companyID uuid.UUID, req *CheckoutRequest, saleType string, custID, excludeSaleID uuid.UUID, now time.Time) (salePromoResult, int, string) {
	var res salePromoResult

	// 1) Tebus Murah
	var regularSubtotal, fullSubtotal float64
	tebusQty := map[uuid.UUID]float64{}
	tebusPromo := map[uuid.UUID]models.TebusMurahPromotion{}
	for i := range req.Items {
		it := &req.Items[i]
		if it.TebusMurahID == nil || *it.TebusMurahID == uuid.Nil {
			it.TebusMurahID = nil
			line := it.Qty*it.UnitPrice - it.Discount
			regularSubtotal += line
			fullSubtotal += line
			continue
		}
		promo, ok := tebusPromo[*it.TebusMurahID]
		if !ok {
			if err := tx.Where("id = ? AND company_id = ?", *it.TebusMurahID, companyID).First(&promo).Error; err != nil {
				return res, http.StatusBadRequest, "Promo tebus murah tidak ditemukan"
			}
			tebusPromo[promo.ID] = promo
		}
		if !promo.IsActive || !isPeriodActive(promo.StartDate, promo.EndDate, now) {
			return res, http.StatusBadRequest, fmt.Sprintf("Promo tebus murah %s sudah tidak berlaku", promo.Code)
		}
		if promo.ProductID == nil || *promo.ProductID != it.ProductID {
			return res, http.StatusBadRequest, fmt.Sprintf("Item tidak sesuai dengan promo tebus murah %s", promo.Code)
		}
		it.UnitPrice = promo.RedeemPrice
		it.Discount = 0
		tebusQty[promo.ID] += it.Qty
		fullSubtotal += it.Qty * it.UnitPrice
	}
	for id, qty := range tebusQty {
		promo := tebusPromo[id]
		maxQty := promo.MaxQty
		if maxQty <= 0 {
			maxQty = 1
		}
		if qty > maxQty {
			return res, http.StatusBadRequest, fmt.Sprintf("Tebus murah %s maksimal %.0f item per transaksi", promo.Code, maxQty)
		}
		if regularSubtotal < promo.MinTotalSpent {
			return res, http.StatusBadRequest, fmt.Sprintf("Tebus murah %s butuh minimal belanja %s (belanja saat ini %s)",
				promo.Code, formatRupiah(promo.MinTotalSpent), formatRupiah(regularSubtotal))
		}
	}

	// 2) Diskon Periode
	applyPeriodic := saleType == "POS"
	if req.ApplyPeriodicDiscount != nil {
		applyPeriodic = *req.ApplyPeriodicDiscount
	}
	if applyPeriodic {
		if pd := activePeriodicDiscount(tx, companyID, now); pd != nil {
			base := math.Max(0, regularSubtotal-req.Discount)
			res.PromoCode = pd.Code
			res.PromoPercent = pd.DiscountPercent
			res.PromoDiscount = math.Round(base * pd.DiscountPercent / 100)
		}
	}

	// 3) Tukar point jadi potongan
	if req.RedeemPoints > 0 {
		setting, enabled := loadPointSetting(tx, companyID)
		switch {
		case !enabled || setting.PointType != "POTONGAN":
			return res, http.StatusBadRequest, "Penukaran point hanya bisa dipakai bila tipe point = POTONGAN"
		case setting.PointRedeemValue <= 0:
			return res, http.StatusBadRequest, "Nilai tukar point belum diatur di Point Pelanggan"
		case !isPeriodActive(setting.RedeemStartDate, setting.RedeemEndDate, now):
			return res, http.StatusBadRequest, "Di luar periode penukaran point"
		case isGeneralCustomer(tx, companyID, custID, setting):
			return res, http.StatusBadRequest, "Penukaran point hanya untuk pelanggan member (bukan pelanggan umum/KASIR)"
		case req.RedeemPoints != math.Floor(req.RedeemPoints):
			return res, http.StatusBadRequest, "Jumlah point yang ditukar harus bilangan bulat"
		}
		balance := customerPointBalance(tx, companyID, custID, excludeSaleID)
		if req.RedeemPoints > balance {
			return res, http.StatusBadRequest, fmt.Sprintf("Saldo point pelanggan tidak cukup (saldo %.0f, ditukar %.0f)", balance, req.RedeemPoints)
		}
		remaining := math.Max(0, fullSubtotal-req.Discount-res.PromoDiscount)
		pointDisc := req.RedeemPoints * setting.PointRedeemValue
		if pointDisc > remaining {
			return res, http.StatusBadRequest, fmt.Sprintf("Potongan point (%s) melebihi total belanja (%s)", formatRupiah(pointDisc), formatRupiah(remaining))
		}
		res.PointsRedeemed = req.RedeemPoints
		res.PointDiscount = pointDisc
	}

	req.Discount += res.PromoDiscount + res.PointDiscount
	return res, 0, ""
}

func formatRupiah(v float64) string {
	s := fmt.Sprintf("%.0f", math.Round(v))
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

// GetActiveSalesPromotions: promo yang sedang berlaku + info point pelanggan untuk form Kasir / Faktur.
// Query: customer_id (opsional), exclude_sale_id (saat ubah transaksi).
func (h *SalesHandler) GetActiveSalesPromotions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	now := time.Now()
	db := database.DB

	setting, enabled := loadPointSetting(db, companyID)
	point := gin.H{
		"enabled":                 enabled,
		"point_type":              setting.PointType,
		"invoice_multiple_amount": setting.InvoiceMultipleAmount,
		"redeem_value":            setting.PointRedeemValue,
		"collect_active":          enabled && isPeriodActive(setting.CollectStartDate, setting.CollectEndDate, now),
		"redeem_active":           enabled && setting.PointType == "POTONGAN" && setting.PointRedeemValue > 0 && isPeriodActive(setting.RedeemStartDate, setting.RedeemEndDate, now),
		"non_member_earn_points":  setting.NonMemberEarnPoints,
		"customer_is_member":      false,
		"balance":                 0.0,
	}
	if custID, err := uuid.Parse(c.Query("customer_id")); err == nil && custID != uuid.Nil {
		excludeID, _ := uuid.Parse(c.Query("exclude_sale_id"))
		point["customer_is_member"] = !isGeneralCustomer(db, companyID, custID, setting)
		point["balance"] = customerPointBalance(db, companyID, custID, excludeID)
	}

	var periodic interface{}
	if pd := activePeriodicDiscount(db, companyID, now); pd != nil {
		periodic = pd
	}

	utils.SendSuccess(c, "Promosi aktif", gin.H{
		"periodic_discount": periodic,
		"promotions":        activePeriodicPromotions(db, companyID, now),
		"tebus_murah":       activeTebusMurah(db, companyID, now),
		"point":             point,
	})
}
