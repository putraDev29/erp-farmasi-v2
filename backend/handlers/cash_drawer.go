package handlers

import (
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// cashDrawerAccountCode: akun kas laci kasir. Penjualan kasir (POS) tunai dijurnal ke akun ini.
const cashDrawerAccountCode = "1-1110"

// GetCashDrawer: GET /sales/cash-drawer?date=YYYY-MM-DD
// Saldo kas laci (dihitung dari jurnal), mutasi hari itu, dan ringkasan penjualan kasir tunai.
func (h *SalesHandler) GetCashDrawer(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	day := time.Now()
	if d := strings.TrimSpace(c.Query("date")); d != "" {
		t, err := time.ParseInLocation("2006-01-02", d, time.Local)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, "Tanggal tidak valid", nil)
			return
		}
		day = t
	}
	dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
	dayEnd := dayStart.Add(24*time.Hour - time.Nanosecond)

	var acc models.Account
	if err := database.DB.Where("company_id = ? AND code = ?", companyID, cashDrawerAccountCode).First(&acc).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Akun kas laci (1-1110) belum ada di daftar akun", nil)
		return
	}

	type sums struct {
		Debit  float64
		Credit float64
	}
	movement := func(from *time.Time, to time.Time) sums {
		var s sums
		q := database.DB.Table("journal_entries").
			Select("COALESCE(SUM(journal_entries.debit),0) AS debit, COALESCE(SUM(journal_entries.credit),0) AS credit").
			Joins("JOIN journals ON journals.id = journal_entries.journal_id").
			Where("journals.company_id = ? AND journal_entries.account_id = ?", companyID, acc.ID).
			Where("journals.deleted_at IS NULL AND journal_entries.deleted_at IS NULL").
			Where("journals.date <= ?", to)
		if from != nil {
			q = q.Where("journals.date >= ?", *from)
		}
		q.Scan(&s)
		return s
	}
	beforeEnd := dayStart.Add(-time.Nanosecond)
	opening := movement(nil, beforeEnd)
	today := movement(&dayStart, dayEnd)
	openingBal := opening.Debit - opening.Credit
	closingBal := openingBal + today.Debit - today.Credit

	// Penjualan kasir (POS) hari itu per metode bayar
	type payRow struct {
		Method string  `json:"method"`
		Count  int64   `json:"count"`
		Amount float64 `json:"amount"`
	}
	var pays []payRow
	database.DB.Table("sale_payments").
		Select("UPPER(sale_payments.method) AS method, COUNT(DISTINCT sales.id) AS count, COALESCE(SUM(sale_payments.amount),0) AS amount").
		Joins("JOIN sales ON sales.id = sale_payments.sale_id").
		Where("sales.company_id = ? AND sales.type = 'POS' AND sales.status <> 'CANCELLED'", companyID).
		Where("sales.deleted_at IS NULL AND sale_payments.deleted_at IS NULL").
		Where("sales.date BETWEEN ? AND ?", dayStart, dayEnd).
		Group("UPPER(sale_payments.method)").Order("amount DESC").Scan(&pays)
	if pays == nil {
		pays = []payRow{}
	}
	var posCount int64
	var posTotal float64
	database.DB.Model(&models.Sale{}).
		Where("company_id = ? AND type = 'POS' AND status <> 'CANCELLED' AND date BETWEEN ? AND ?", companyID, dayStart, dayEnd).
		Count(&posCount)
	database.DB.Model(&models.Sale{}).Select("COALESCE(SUM(total_amount),0)").
		Where("company_id = ? AND type = 'POS' AND status <> 'CANCELLED' AND date BETWEEN ? AND ?", companyID, dayStart, dayEnd).
		Scan(&posTotal)

	utils.SendSuccess(c, "Kas laci kasir", gin.H{
		"date":            dayStart.Format("2006-01-02"),
		"account_code":    acc.Code,
		"account_name":    acc.Name,
		"opening_balance": openingBal,
		"cash_in":         today.Debit,
		"cash_out":        today.Credit,
		"closing_balance": closingBal,
		"pos_count":       posCount,
		"pos_total":       posTotal,
		"pos_payments":    pays,
	})
}
