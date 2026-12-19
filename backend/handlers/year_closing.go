package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Proses Tahunan (tutup buku).
//   - Saldo akun pendapatan & beban tahun itu dinolkan dan labanya dipindah ke akun modal, satu jurnal per cabang tertanggal 31 Desember.
//   - Setelah ditutup, jurnal tahun itu tidak bisa ditambah, diubah, atau dihapus. Penjaganya trigger database (lihat migrateClosedYearLock).
//   - Buka kembali memakai jurnal pembalik. Jurnal penutup tidak dihapus.
//   - Jurnal penutup tidak ikut dihitung di Laba Rugi (notClosingJournal) supaya laporan tahun yang sudah ditutup tetap berisi.

const (
	yearClosingRef = "YEAR_CLOSING"
	yearReopenRef  = "YEAR_CLOSING_VOID"
)

// notClosingJournal: syarat untuk laporan laba rugi. Argumennya nama / alias tabel journals.
func notClosingJournal(journals string) string {
	return "COALESCE(" + journals + ".ref_type,'') NOT IN ('" + yearClosingRef + "','" + yearReopenRef + "')"
}

// commitTx: simpan transaksi dan pastikan benar-benar tersimpan. Bila database menolak, kirim pesan gagal.
func commitTx(c *gin.Context, tx *gorm.DB) bool {
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusConflict, "Gagal, tidak ada yang tersimpan. Bila tanggal dokumen ada di tahun buku yang sudah ditutup, tahun itu harus dibuka kembali dulu", err.Error())
		return false
	}
	return true
}

func yearRange(year int) (time.Time, time.Time) {
	return time.Date(year, 1, 1, 0, 0, 0, 0, wibZone), time.Date(year+1, 1, 1, 0, 0, 0, 0, wibZone)
}

type closingLine struct {
	BranchID uuid.UUID `json:"-"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	Net      float64   `json:"amount"` // kredit - debit: pendapatan plus, beban minus
}

// closingLines: saldo akun pendapatan & beban untuk satu tahun, per cabang. Semua cabang unit usaha ikut.
func closingLines(tx *gorm.DB, companyID uuid.UUID, year int) ([]closingLine, error) {
	from, to := yearRange(year)
	var rows []closingLine
	err := tx.Raw(`SELECT j.branch_id, a.code, a.name, a.type, SUM(e.credit - e.debit) AS net
		FROM journal_entries e JOIN journals j ON j.id = e.journal_id JOIN accounts a ON a.id = e.account_id
		WHERE j.company_id = ? AND j.status = 'POSTED' AND j.deleted_at IS NULL AND e.deleted_at IS NULL AND a.type IN ('REVENUE','EXPENSE')
			AND j.date >= ? AND j.date < ?
		GROUP BY j.branch_id, a.code, a.name, a.type HAVING ABS(SUM(e.credit - e.debit)) >= 0.005 ORDER BY a.code`, companyID, from, to).Scan(&rows).Error
	return rows, err
}

// closingChecks: blocked = penutupan ditolak, warnings = perlu dilihat dulu karena tidak bisa dibukukan lagi setelah ditutup.
func closingChecks(tx *gorm.DB, companyID uuid.UUID, year int) (blocked, warnings []string, err error) {
	blocked, warnings = []string{}, []string{}
	if year < 2000 || year > 2100 {
		return nil, nil, docErr("Tahun tidak valid")
	}
	from, to := yearRange(year)
	if time.Now().Before(to) {
		blocked = append(blocked, fmt.Sprintf("Tahun %d belum berakhir. Bisa ditutup mulai 1 Januari %d, karena transaksi di tahun yang ditutup tidak bisa dicatat lagi.", year, year+1))
	}
	count := func(q string, args ...interface{}) (n int64) {
		if err == nil {
			err = tx.Raw(q, args...).Scan(&n).Error
		}
		return n
	}
	if count("SELECT COUNT(*) FROM accounting_periods WHERE company_id = ? AND year = ? AND month = 12 AND is_closed AND deleted_at IS NULL", companyID, year) > 0 {
		blocked = append(blocked, fmt.Sprintf("Tahun %d sudah ditutup.", year))
	}
	// Tahun sebelumnya yang laba ruginya belum dipindah
	if y := count(`SELECT COALESCE(MIN(y), 0) FROM (SELECT EXTRACT(YEAR FROM j.date AT TIME ZONE 'Asia/Jakarta')::int AS y
			FROM journal_entries e JOIN journals j ON j.id = e.journal_id JOIN accounts a ON a.id = e.account_id
			WHERE j.company_id = ? AND j.status = 'POSTED' AND j.deleted_at IS NULL AND e.deleted_at IS NULL AND a.type IN ('REVENUE','EXPENSE') AND j.date < ?
			GROUP BY 1, j.branch_id, a.id HAVING ABS(SUM(e.credit - e.debit)) >= 0.005) z`, companyID, from); y > 0 {
		blocked = append(blocked, fmt.Sprintf("Tahun %d belum ditutup. Tutup buku harus berurutan.", y))
	}
	if n := count(`SELECT COUNT(*) FROM journals j WHERE j.company_id = ? AND j.status = 'POSTED' AND j.deleted_at IS NULL AND j.date >= ? AND j.date < ?
			AND ABS((SELECT COALESCE(SUM(e.debit - e.credit), 0) FROM journal_entries e WHERE e.journal_id = j.id AND e.deleted_at IS NULL)) >= 0.01`, companyID, from, to); n > 0 {
		blocked = append(blocked, fmt.Sprintf("%d jurnal tidak seimbang. Perbaiki dulu.", n))
	}
	if n := count(`SELECT COUNT(*) FROM initial_balance_entries i JOIN accounts a ON a.id = i.account_id
			WHERE i.company_id = ? AND i.type = 'ACCOUNT' AND i.deleted_at IS NULL AND a.type IN ('REVENUE','EXPENSE') AND ABS(i.debit - i.credit) >= 0.005`, companyID); n > 0 {
		blocked = append(blocked, fmt.Sprintf("%d akun pendapatan/beban memiliki saldo awal. Pindahkan saldo awalnya ke akun modal dulu.", n))
	}
	if n := count(`SELECT COUNT(*) FROM purchases p WHERE p.company_id = ? AND p.deleted_at IS NULL AND NOT p.is_opening AND p.status NOT IN ('CANCELLED','REJECTED') AND p.date >= ? AND p.date < ?
			AND COALESCE(p.verification_status,'') <> 'REJECTED'
			AND NOT EXISTS (SELECT 1 FROM journals j WHERE j.company_id = p.company_id AND j.ref_no = p.invoice_no AND j.deleted_at IS NULL)`, companyID, from, to); n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d faktur pembelian tahun %d belum masuk jurnal (draf atau belum diverifikasi).", n, year))
	}
	if n := count(`SELECT COUNT(*) FROM sales s WHERE s.company_id = ? AND s.deleted_at IS NULL AND NOT s.is_opening AND s.status <> 'CANCELLED' AND s.date >= ? AND s.date < ?
			AND NOT EXISTS (SELECT 1 FROM journals j WHERE j.company_id = s.company_id AND j.ref_no = s.invoice_no AND j.deleted_at IS NULL)`, companyID, from, to); n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d faktur penjualan tahun %d belum masuk jurnal.", n, year))
	}
	if n := count("SELECT COUNT(*) FROM stock_balances b JOIN warehouses w ON w.id = b.warehouse_id JOIN branches r ON r.id = w.branch_id WHERE r.company_id = ? AND b.qty < 0", companyID); n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d stok minus. Lakukan stok opname dulu.", n))
	}
	if err != nil {
		return nil, nil, err
	}
	n, err := pendingDepreciation(tx, companyID, year)
	if err != nil {
		return nil, nil, err
	}
	if n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d aset belum selesai disusutkan untuk tahun %d. Jalankan Proses Penyusutan sampai Desember dulu.", n, year))
	}
	return blocked, warnings, nil
}

// pendingDepreciation: jumlah aset yang masih punya bulan belum disusutkan di tahun itu.
func pendingDepreciation(tx *gorm.DB, companyID uuid.UUID, year int) (int, error) {
	closed, err := loadClosedPeriods(tx, companyID)
	if err != nil {
		return 0, err
	}
	var branches []uuid.UUID
	if err := tx.Model(&models.Branch{}).Unscoped().Where("company_id = ?", companyID).Pluck("id", &branches).Error; err != nil {
		return 0, err
	}
	rows, err := deprecRows(tx, companyID, branches, fmt.Sprintf("%d-12", year), closed, false)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		if r.Status == depReady || r.Status == depGap {
			n++
		}
	}
	return n, nil
}

// retainedAccount: akun modal penerima laba. Bawaan: LABA DITAHAN.
func retainedAccount(tx *gorm.DB, companyID uuid.UUID, id *uuid.UUID) (*models.Account, error) {
	if id != nil && *id != uuid.Nil {
		return assetAccount(tx, companyID, id, "modal", "EQUITY")
	}
	var a models.Account
	if tx.Where("company_id = ? AND type = 'EQUITY' AND is_header = false AND is_active = true AND name ILIKE '%laba ditahan%'", companyID).Order("code").Limit(1).Find(&a).RowsAffected == 0 {
		return nil, docErr("Akun LABA DITAHAN belum ada. Pilih akun modal penerima laba")
	}
	return &a, nil
}

// GetYearlyClosing: GET /accounting/yearly-closing?year=. Pratinjau dan riwayat, hanya membaca.
func (h *AccountingHandler) GetYearlyClosing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	year, _ := strconv.Atoi(c.Query("year"))
	blocked, warnings, err := closingChecks(database.DB, companyID, year)
	if err != nil {
		sendAssetErr(c, "Gagal memeriksa data", err)
		return
	}
	lines, err := closingLines(database.DB, companyID, year)
	if err != nil {
		sendAssetErr(c, "Gagal membaca jurnal", err)
		return
	}
	byCode := map[string]int{}
	accounts := []closingLine{}
	var revenue, expense float64
	for _, l := range lines {
		if i, ok := byCode[l.Code]; ok {
			accounts[i].Net = round2(accounts[i].Net + l.Net)
		} else {
			byCode[l.Code] = len(accounts)
			accounts = append(accounts, l)
		}
		if l.Type == "REVENUE" {
			revenue += l.Net
		} else {
			expense -= l.Net
		}
	}
	type histRow struct {
		models.AccountingPeriod
		ClosedByName   string `json:"closed_by_name"`
		ReopenedByName string `json:"reopened_by_name"`
		AccountName    string `json:"account_name"`
		CanReopen      bool   `json:"can_reopen"`
	}
	history := []histRow{}
	if err := database.DB.Raw(`SELECT p.*, u.username AS closed_by_name, r.username AS reopened_by_name, a.code || ' ' || a.name AS account_name
		FROM accounting_periods p LEFT JOIN users u ON u.id = p.closed_by LEFT JOIN users r ON r.id = p.reopened_by LEFT JOIN accounts a ON a.id = p.equity_account_id
		WHERE p.company_id = ? AND p.month = 12 AND p.deleted_at IS NULL ORDER BY p.year DESC`, companyID).Scan(&history).Error; err != nil {
		sendAssetErr(c, "Gagal membaca riwayat", err)
		return
	}
	for i := range history { // hanya tahun tertutup paling akhir
		if history[i].IsClosed {
			history[i].CanReopen = isSuperOrOwner(c)
			break
		}
	}
	var defaultAcc interface{}
	if a, err := retainedAccount(database.DB, companyID, nil); err == nil {
		defaultAcc = a.ID
	}
	utils.SendSuccess(c, "Proses tahunan", gin.H{"year": year, "blocked": blocked, "warnings": warnings, "accounts": accounts, "total_revenue": round2(revenue),
		"total_expense": round2(expense), "net_profit": round2(revenue - expense), "default_account_id": defaultAcc, "history": history})
}

// YearlyClosing: POST /accounting/yearly-closing {year, equity_account_id, confirm_warnings}
func (h *AccountingHandler) YearlyClosing(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Year            int        `json:"year"`
		EquityAccountID *uuid.UUID `json:"equity_account_id"`
		ConfirmWarnings bool       `json:"confirm_warnings"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Tahun buku harus ditentukan", err.Error())
		return
	}
	var period models.AccountingPeriod
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockBooks(tx); err != nil {
			return err
		}
		blocked, warnings, err := closingChecks(tx, companyID, req.Year)
		if err != nil {
			return err
		}
		if len(blocked) > 0 {
			return docErr(strings.Join(blocked, " "))
		}
		if len(warnings) > 0 && !req.ConfirmWarnings {
			return docErr("Masih ada yang perlu diperiksa: " + strings.Join(warnings, " "))
		}
		equity, err := retainedAccount(tx, companyID, req.EquityAccountID)
		if err != nil {
			return err
		}
		lines, err := closingLines(tx, companyID, req.Year)
		if err != nil {
			return err
		}
		desc := fmt.Sprintf("Tutup buku tahun %d", req.Year)
		profit, err := postBranchClosing(tx, companyID, userID, req.Year, yearClosingRef, desc, equity.Code, lines)
		if err != nil {
			return err
		}
		// Baris periode diisi ulang bila tahun ini pernah dibuka kembali
		if err := tx.Where("company_id = ? AND year = ? AND month = 12", companyID, req.Year).Limit(1).Find(&period).Error; err != nil {
			return err
		}
		now := time.Now()
		period.CompanyID, period.Year, period.Month, period.IsClosed = companyID, req.Year, 12, true
		period.ClosedAt, period.ClosedBy, period.NetProfit, period.EquityAccountID = &now, &userID, profit, &equity.ID
		return tx.Save(&period).Error
	})
	if err != nil {
		sendAssetErr(c, "Tutup buku gagal, tidak ada yang berubah", err)
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("Tutup buku tahun %d selesai", req.Year), period)
}

// lockBooks: transaksi lain yang menulis jurnal menunggu sampai tutup / buka buku selesai.
func lockBooks(tx *gorm.DB) error {
	return tx.Exec("LOCK TABLE journals, journal_entries IN SHARE ROW EXCLUSIVE MODE").Error
}

// postBranchClosing: satu jurnal per cabang yang menolkan lines, lawannya equityCode. Mengembalikan laba yang dipindah.
func postBranchClosing(tx *gorm.DB, companyID, userID uuid.UUID, year int, refType, desc, equityCode string, lines []closingLine) (float64, error) {
	var order []uuid.UUID
	entries, net := map[uuid.UUID][]services.JournalEntryParam{}, map[uuid.UUID]float64{}
	add := func(b uuid.UUID, code string, v float64) { // v > 0 → debit
		e := services.JournalEntryParam{AccountCode: code, Description: desc}
		if v > 0 {
			e.Debit = v
		} else {
			e.Credit = -v
		}
		entries[b] = append(entries[b], e)
	}
	for _, l := range lines {
		if _, ok := entries[l.BranchID]; !ok {
			order = append(order, l.BranchID)
		}
		v := round2(l.Net)
		add(l.BranchID, l.Code, v)
		net[l.BranchID] = round2(net[l.BranchID] + v)
	}
	total := 0.0
	for _, b := range order {
		if math.Abs(net[b]) >= 0.005 {
			add(b, equityCode, -net[b])
		}
		total += net[b]
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: b, Date: time.Date(year, 12, 31, 23, 0, 0, 0, wibZone),
			RefType: refType, RefNo: fmt.Sprintf("TB-%d", year), Description: desc, CreatedBy: userID, Entries: entries[b]}); err != nil {
			return 0, err
		}
	}
	return round2(total), nil
}

// ReopenYear: POST /accounting/yearly-closing/reopen {year, reason}. Hanya Owner / SuperAdmin, mulai dari tahun tertutup paling akhir.
func (h *AccountingHandler) ReopenYear(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if !isSuperOrOwner(c) {
		utils.SendError(c, http.StatusForbidden, "Hanya Owner atau SuperAdmin yang bisa membuka kembali tahun buku", nil)
		return
	}
	var req struct {
		Year   int    `json:"year"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	reason := strings.Join(strings.Fields(req.Reason), " ")
	if n := len([]rune(reason)); n < 5 || n > 200 {
		utils.SendError(c, http.StatusBadRequest, "Alasan wajib diisi (5 sampai 200 huruf)", nil)
		return
	}
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		if err := lockBooks(tx); err != nil {
			return err
		}
		var p models.AccountingPeriod
		if tx.Where("company_id = ? AND month = 12 AND is_closed = true", companyID).Order("year DESC").Limit(1).Find(&p).RowsAffected == 0 || p.Year < req.Year {
			return docErr(fmt.Sprintf("Tahun %d tidak sedang ditutup", req.Year))
		}
		if p.Year != req.Year {
			return docErr(fmt.Sprintf("Buka kembali tahun %d dulu", p.Year))
		}
		// Buka kuncinya dulu, baru jurnal pembaliknya bisa masuk
		now := time.Now()
		if err := tx.Model(&p).Updates(map[string]interface{}{"is_closed": false, "reopened_at": now, "reopened_by": userID, "reopen_reason": reason}).Error; err != nil {
			return err
		}
		var lines []struct {
			BranchID uuid.UUID
			Code     string
			Net      float64
		}
		// Sisa bersih semua jurnal penutup tahun ini (yang sudah pernah dibalik bernilai nol)
		if err := tx.Raw(`SELECT j.branch_id, a.code, SUM(e.debit - e.credit) AS net FROM journal_entries e JOIN journals j ON j.id = e.journal_id JOIN accounts a ON a.id = e.account_id
			WHERE j.company_id = ? AND j.ref_no = ? AND j.ref_type IN (?, ?) AND j.deleted_at IS NULL AND e.deleted_at IS NULL
			GROUP BY j.branch_id, a.code HAVING ABS(SUM(e.debit - e.credit)) >= 0.005 ORDER BY a.code`, companyID, fmt.Sprintf("TB-%d", p.Year), yearClosingRef, yearReopenRef).Scan(&lines).Error; err != nil {
			return err
		}
		back := make([]closingLine, 0, len(lines))
		for _, l := range lines {
			back = append(back, closingLine{BranchID: l.BranchID, Code: l.Code, Net: -l.Net})
		}
		_, err := postBranchClosing(tx, companyID, userID, p.Year, yearReopenRef, truncRunes(fmt.Sprintf("Buka kembali tahun %d: %s", p.Year, reason), 250), "", back)
		return err
	})
	if err != nil {
		sendAssetErr(c, "Gagal membuka tahun buku, tidak ada yang berubah", err)
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("Tahun %d dibuka kembali. Tutup lagi setelah perbaikannya selesai", req.Year), nil)
}

// closedYearTables: dokumen yang tanggalnya menentukan tanggal jurnal.
var closedYearTables = map[string]string{
	"/sales": "sales", "/purchases": "purchases", "/sales/returns": "sales_returns", "/purchases/returns": "purchase_returns",
	"/sales/payments": "customer_payments", "/purchases/payments": "supplier_payments", "/sales/commissions": "sales_commission_payments",
	"/accounting/cash-transactions": "cash_transactions", "/accounting/deposits": "deposit_records", "/accounting/journals/manual": "",
}

// ClosedYearGuard: tolak lebih awal dengan pesan jelas bila dokumen bertanggal di tahun buku yang sudah ditutup.
// Penjaga utamanya tetap trigger database, jadi jalur yang tidak terdaftar di sini tidak bisa menembus.
func ClosedYearGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		base, isID := strings.CutSuffix(strings.TrimPrefix(c.FullPath(), "/api/v1"), "/:id")
		table, ok := closedYearTables[base]
		if !ok || (method != http.MethodPost && method != http.MethodPut && method != http.MethodDelete) {
			c.Next()
			return
		}
		companyID := c.MustGet("company_id").(uuid.UUID)
		closed, err := loadClosedPeriods(database.DB, companyID)
		if err != nil || len(closed) == 0 {
			c.Next()
			return
		}
		var dates []time.Time
		if id, err := uuid.Parse(c.Param("id")); isID && err == nil && table != "" {
			database.DB.Raw("SELECT date FROM "+table+" WHERE id = ? AND company_id = ? AND deleted_at IS NULL", id, companyID).Scan(&dates)
		}
		if method != http.MethodDelete && strings.Contains(c.ContentType(), "json") && c.Request.Body != nil {
			body, err := io.ReadAll(c.Request.Body)
			if err != nil {
				utils.SendError(c, http.StatusBadRequest, "Data tidak terbaca", nil)
				c.Abort()
				return
			}
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
			var req struct {
				Date *string `json:"date"`
			}
			if json.Unmarshal(body, &req) == nil {
				if d := parseDateStrPtr(req.Date); d != nil {
					dates = append(dates, *d)
				}
			}
		}
		for _, d := range dates {
			if p := d.In(wibZone).Format(assetPeriodLayout); closed[p] {
				utils.SendError(c, http.StatusBadRequest, "Tahun buku "+p[:4]+" sudah ditutup. Transaksi bertanggal di tahun itu tidak bisa dicatat, diubah, atau dihapus.", nil)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}
