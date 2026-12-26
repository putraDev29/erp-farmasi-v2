package handlers

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"farmasi/backend/models"
)

const pointAdjReturn = "RETUR"

// pointsReversalFor menghitung berapa point yang harus dibalik/dikembalikan untuk satu retur.
//   - earned/redeemed: point faktur asal (didapat / ditukar)
//   - base: nilai belanja faktur asal tanpa ongkir
//   - priorValue: nilai retur lain atas faktur yang sama yang sudah selesai; value: nilai retur ini
//   - priorEarnedRev / priorRedeemedRest: point yang sudah dibalik / dikembalikan oleh retur-retur sebelumnya
//
// Dihitung kumulatif supaya retur kecil berulang tidak lolos pembulatan. Point didapat dibalik dibulatkan KE ATAS
// dan point tukar dikembalikan dibulatkan KE BAWAH (condong ke perusahaan, mencegah akal-akalan beli-retur).
func pointsReversalFor(earned, redeemed, base, priorValue, value, priorEarnedRev, priorRedeemedRest float64) (earnedRev, redeemedRest float64) {
	if base <= 0 || value <= 0 {
		return 0, 0
	}
	ratio := math.Min(1, (priorValue+value)/base)
	earnedRev = math.Ceil(earned*ratio-1e-9) - priorEarnedRev
	redeemedRest = math.Floor(redeemed*ratio+1e-9) - priorRedeemedRest
	earnedRev = math.Max(0, math.Min(earnedRev, earned-priorEarnedRev))
	redeemedRest = math.Max(0, math.Min(redeemedRest, redeemed-priorRedeemedRest))
	return earnedRev, redeemedRest
}

// reverseSalesReturnPoints membalik point pelanggan saat retur penjualan disetujui: point yang didapat dari belanja yang
// diretur dikurangi, point yang sempat ditukar di faktur itu dikembalikan, keduanya sebanding nilai retur. Saldo boleh
// minus (dipotong dari belanja berikutnya). Aman dipanggil berulang: satu retur hanya sekali.
func reverseSalesReturnPoints(tx *gorm.DB, companyID uuid.UUID, ret *models.SalesReturn, value float64, date time.Time, userID uuid.UUID) error {
	if ret.SaleID == nil || value <= 0 {
		return nil
	}
	var done int64
	if err := tx.Model(&models.CustomerPointAdjustment{}).
		Where("company_id = ? AND type = ? AND batch_no = ?", companyID, pointAdjReturn, ret.ReturnNo).Count(&done).Error; err != nil || done > 0 {
		return err
	}
	var sale models.Sale
	if err := tx.First(&sale, "id = ? AND company_id = ?", *ret.SaleID, companyID).Error; err != nil {
		return nil // faktur asal tidak ada: tidak ada point yang bisa dibalik
	}
	if sale.PointsEarned <= 0 && sale.PointsRedeemed <= 0 {
		return nil
	}
	base := sale.TotalAmount - sale.ShippingFee

	var priorValue float64
	if err := tx.Model(&models.SalesReturn{}).
		Select("COALESCE(SUM(total_amount), 0)").
		Where("company_id = ? AND sale_id = ? AND id <> ? AND status = 'SELESAI'", companyID, sale.ID, ret.ID).
		Scan(&priorValue).Error; err != nil {
		return err
	}
	var prior []models.CustomerPointAdjustment
	if err := tx.Table("customer_point_adjustments AS a").
		Select("a.*").
		Joins("JOIN sales_returns r ON r.return_no = a.batch_no AND r.company_id = a.company_id AND r.deleted_at IS NULL").
		Where("a.company_id = ? AND a.type = ? AND a.deleted_at IS NULL AND r.sale_id = ?", companyID, pointAdjReturn, sale.ID).
		Find(&prior).Error; err != nil {
		return err
	}
	var priorEarnedRev, priorRedeemedRest float64
	for _, p := range prior {
		if p.Points < 0 {
			priorEarnedRev += -p.Points
		} else {
			priorRedeemedRest += p.Points
		}
	}

	earnedRev, redeemedRest := pointsReversalFor(sale.PointsEarned, sale.PointsRedeemed, base, priorValue, value, priorEarnedRev, priorRedeemedRest)
	add := func(points float64, note string) error {
		if points == 0 {
			return nil
		}
		uid := userID
		return tx.Create(&models.CustomerPointAdjustment{
			CompanyID: companyID, CustomerID: sale.CustomerID, Date: date, Type: pointAdjReturn,
			Points: points, BatchNo: ret.ReturnNo, Notes: note, CreatedBy: &uid,
		}).Error
	}
	if err := add(-earnedRev, fmt.Sprintf("Retur %s atas %s: point yang didapat dibalik", ret.ReturnNo, sale.InvoiceNo)); err != nil {
		return err
	}
	return add(redeemedRest, fmt.Sprintf("Retur %s atas %s: point yang ditukar dikembalikan", ret.ReturnNo, sale.InvoiceNo))
}
