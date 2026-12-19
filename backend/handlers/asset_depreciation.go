package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Penyusutan aset garis lurus.
//   - satu aset hanya bisa disusutkan sekali per bulan (dijaga kunci baris dan indeks unik);
//   - bulan harus berurutan, dimulai dari FixedAsset.DeprecStart;
//   - bulan mendatang dan tahun buku yang sudah ditutup ditolak;
//   - pembatalan dimulai dari bulan terakhir dan memakai jurnal pembalik. Jurnal asal tidak dihapus.

// closedPeriods: bulan tertutup milik unit usaha. Tutup buku tahunan (bulan 12) menutup seluruh tahun.
type closedPeriods map[string]bool

func loadClosedPeriods(tx *gorm.DB, companyID uuid.UUID) (closedPeriods, error) {
	var rows []models.AccountingPeriod
	if err := tx.Where("company_id = ? AND is_closed = true", companyID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := closedPeriods{}
	for _, r := range rows {
		if r.Month != 12 {
			out[fmt.Sprintf("%04d-%02d", r.Year, r.Month)] = true
			continue
		}
		for mo := 1; mo <= 12; mo++ {
			out[fmt.Sprintf("%04d-%02d", r.Year, mo)] = true
		}
	}
	return out, nil
}

func nextPeriod(p string) string {
	t, err := time.Parse(assetPeriodLayout, p)
	if err != nil {
		return p
	}
	return t.AddDate(0, 1, 0).Format(assetPeriodLayout)
}

// monthlyDeprec: penyusutan per bulan. Nol bila aset tidak disusutkan.
func monthlyDeprec(a *models.FixedAsset) float64 {
	if a.UsefulLifeMonths <= 0 {
		return 0
	}
	return round2((a.AcquisitionCost - a.SalvageValue) / float64(a.UsefulLifeMonths))
}

// deprecAmount: jumlah bulan ini. Bulan terakhir mengambil sisa pembulatan supaya nilai buku tepat sama dengan nilai sisa.
func deprecAmount(a *models.FixedAsset) float64 {
	left := round2(a.BookValue - a.SalvageValue)
	if left <= 0 || a.UsefulLifeMonths <= 0 {
		return 0
	}
	per := monthlyDeprec(a)
	if per <= 0 || left-per <= float64(a.UsefulLifeMonths)*0.005+0.001 {
		return left
	}
	return per
}

// Status aset terhadap bulan yang dipilih
const (
	depReady    = "SIAP"
	depDone     = "SUDAH"
	depGap      = "TERLEWAT" // ada bulan sebelumnya yang belum diproses
	depEarly    = "BELUM_MULAI"
	depFinished = "HABIS"
	depNever    = "NON_DEPRESIASI"
	depInactive = "NONAKTIF"
)

// deprecStatus: last = bulan terakhir yang sudah disusutkan ("" bila belum), done = bulan yang dipilih sudah diproses.
// Nilai kedua = bulan berikutnya yang harus diproses.
func deprecStatus(a *models.FixedAsset, period, last string, done bool, closed closedPeriods) (string, string) {
	if a.UsefulLifeMonths <= 0 {
		return depNever, ""
	}
	next := a.DeprecStart
	if next == "" {
		next = a.AcquisitionDate.In(wibZone).Format(assetPeriodLayout)
	}
	if last != "" {
		next = nextPeriod(last)
	}
	for closed[next] { // bulan di tahun buku tertutup tidak bisa dibukukan lagi
		next = nextPeriod(next)
	}
	switch {
	case done:
		return depDone, next
	case a.Status != "ACTIVE":
		return depInactive, ""
	case deprecAmount(a) <= 0:
		return depFinished, ""
	case period < next:
		return depEarly, next
	case period > next:
		return depGap, next
	}
	return depReady, next
}

type deprecRow struct {
	ID          uuid.UUID `json:"id"`
	AssetCode   string    `json:"asset_code"`
	Name        string    `json:"name"`
	Date        time.Time `json:"acquisition_date"`
	LifeMonths  int       `json:"useful_life_months"`
	Qty         float64   `json:"qty"`
	Cost        float64   `json:"acquisition_cost"`
	Accumulated float64   `json:"accumulated_deprec"`
	BookValue   float64   `json:"book_value"`
	Amount      float64   `json:"amount"` // penyusutan bulan ini (sudah / akan dibukukan)
	Status      string    `json:"status"`
	NextPeriod  string    `json:"next_period"`
	asset       *models.FixedAsset
}

// deprecRows: status tiap aset untuk satu bulan. lock = kunci aset (dipakai saat memproses).
func deprecRows(tx *gorm.DB, companyID uuid.UUID, branches []uuid.UUID, period string, closed closedPeriods, lock bool) ([]deprecRow, error) {
	q := tx.Where("company_id = ? AND branch_id IN ?", companyID, branches).Order("asset_code")
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var assets []models.FixedAsset
	if err := q.Find(&assets).Error; err != nil {
		return nil, err
	}
	var deps []struct {
		FixedAssetID uuid.UUID
		Last         string
		Amount       *float64
	}
	if err := tx.Raw(`SELECT d.fixed_asset_id, MAX(d.period) AS last, SUM(d.amount) FILTER (WHERE d.period = ?) AS amount
		FROM asset_depreciations d JOIN fixed_assets a ON a.id = d.fixed_asset_id
		WHERE d.deleted_at IS NULL AND a.company_id = ? GROUP BY d.fixed_asset_id`, period, companyID).Scan(&deps).Error; err != nil {
		return nil, err
	}
	last, done := map[uuid.UUID]string{}, map[uuid.UUID]*float64{}
	for _, d := range deps {
		last[d.FixedAssetID], done[d.FixedAssetID] = d.Last, d.Amount
	}
	out := make([]deprecRow, 0, len(assets))
	for i := range assets {
		a := &assets[i]
		r := deprecRow{ID: a.ID, AssetCode: a.AssetCode, Name: a.Name, Date: a.AcquisitionDate, LifeMonths: a.UsefulLifeMonths, Qty: a.Qty,
			Cost: a.AcquisitionCost, Accumulated: a.AccumulatedDeprec, BookValue: a.BookValue, asset: a}
		r.Status, r.NextPeriod = deprecStatus(a, period, last[a.ID], done[a.ID] != nil, closed)
		switch r.Status {
		case depDone:
			r.Amount = *done[a.ID]
		case depReady:
			r.Amount = deprecAmount(a)
		}
		out = append(out, r)
	}
	return out, nil
}

// checkDeprecPeriod: bulan mendatang dan bulan tertutup tidak bisa diproses.
func checkDeprecPeriod(period string, closed closedPeriods) error {
	if period > todayWIB().Format(assetPeriodLayout) {
		return docErr("Bulan " + periodText(period) + " belum berjalan")
	}
	if closed[period] {
		return docErr("Tahun buku " + period[:4] + " sudah ditutup, penyusutan tidak bisa dibukukan")
	}
	return nil
}

// periodText: 2026-12 → 12/2026
func periodText(p string) string {
	if len(p) != 7 {
		return p
	}
	return p[5:] + "/" + p[:4]
}

// GetDepreciationPreview: GET /accounting/assets/depreciate?date=YYYY-MM-DD. Hanya membaca.
func (h *AccountingHandler) GetDepreciationPreview(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	date, err := assetDate(c.Query("date"), "Tanggal")
	if err != nil {
		sendAssetErr(c, "", err)
		return
	}
	period := date.Format(assetPeriodLayout)
	closed, err := loadClosedPeriods(database.DB, companyID)
	if err != nil {
		sendAssetErr(c, "Gagal membaca periode buku", err)
		return
	}
	rows, err := deprecRows(database.DB, companyID, viewBranchIDs(c), period, closed, false)
	if err != nil {
		sendAssetErr(c, "Gagal membaca aset", err)
		return
	}
	blocked := ""
	if e := checkDeprecPeriod(period, closed); e != nil {
		blocked = e.Error()
	}
	utils.SendSuccess(c, "Status penyusutan", gin.H{"period": period, "blocked": blocked, "rows": rows})
}

// ProcessAssetDepreciation: POST /accounting/assets/depreciate {date}
func (h *AccountingHandler) ProcessAssetDepreciation(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		Date string `json:"date"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Tanggal wajib diisi", nil)
		return
	}
	date, err := assetDate(req.Date, "Tanggal")
	if err != nil {
		sendAssetErr(c, "", err)
		return
	}
	period := date.Format(assetPeriodLayout)

	var runs []*models.AssetDepreciationRun // satu per cabang
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		closed, err := loadClosedPeriods(tx, companyID)
		if err != nil {
			return err
		}
		if err := checkDeprecPeriod(period, closed); err != nil {
			return err
		}
		rows, err := deprecRows(tx, companyID, viewBranchIDs(c), period, closed, true)
		if err != nil {
			return err
		}
		byBranch := map[uuid.UUID]*models.AssetDepreciationRun{}
		done, gap := 0, ""
		for _, r := range rows {
			switch r.Status {
			case depDone:
				done++
			case depGap:
				if gap == "" || r.NextPeriod < gap {
					gap = r.NextPeriod
				}
			}
			if r.Status != depReady {
				continue
			}
			run := byBranch[r.asset.BranchID]
			if run == nil {
				no, err := services.GenerateDocNumber(tx, companyID, "PNY")
				if err != nil {
					return err
				}
				run = &models.AssetDepreciationRun{CompanyID: companyID, BranchID: r.asset.BranchID, DocNo: no, Period: period, Date: date, Status: "POSTED", CreatedBy: userID}
				if err := tx.Create(run).Error; err != nil {
					return err
				}
				byBranch[r.asset.BranchID] = run
				runs = append(runs, run)
			}
			if err := postDepreciation(tx, run, r.asset, r.Amount, userID); err != nil {
				return err
			}
		}
		if len(runs) == 0 {
			switch {
			case gap != "":
				return docErr("Penyusutan harus berurutan. Proses dulu bulan " + periodText(gap))
			case done > 0:
				return docErr("Penyusutan bulan " + periodText(period) + " sudah diproses")
			}
			return docErr("Tidak ada aset yang perlu disusutkan pada bulan " + periodText(period))
		}
		for _, run := range runs {
			if err := tx.Model(&models.AssetDepreciationRun{}).Where("id = ?", run.ID).
				Updates(map[string]interface{}{"asset_count": run.AssetCount, "total_amount": run.TotalAmount}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		sendAssetErr(c, "Penyusutan gagal, tidak ada yang dibukukan", err)
		return
	}
	count, total, nos := 0, 0.0, []string{}
	for _, r := range runs {
		count += r.AssetCount
		total += r.TotalAmount
		nos = append(nos, r.DocNo)
	}
	utils.SendSuccess(c, "Proses penyusutan selesai", gin.H{"assets_processed": count, "total_amount": round2(total), "period": period, "doc_no": strings.Join(nos, ", ")})
}

// postDepreciation: jurnal, rincian, dan nilai buku untuk satu aset. Aset sudah dikunci pemanggil.
func postDepreciation(tx *gorm.DB, run *models.AssetDepreciationRun, a *models.FixedAsset, amount float64, userID uuid.UUID) error {
	expense, err := assetAccount(tx, run.CompanyID, a.DeprecAccountID, "Beban Penyusutan aset "+a.AssetCode, "EXPENSE")
	if err != nil {
		return err
	}
	accum, err := assetAccount(tx, run.CompanyID, a.AccumDeprecAccID, "Akumulasi Penyusutan aset "+a.AssetCode, "ASSET")
	if err != nil {
		return err
	}
	desc := truncRunes(fmt.Sprintf("Penyusutan %s %s (%s)", periodText(run.Period), a.Name, a.AssetCode), 250)
	jrn, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: run.CompanyID, BranchID: a.BranchID, Date: run.Date,
		RefType: "DEPRECIATION", RefNo: run.DocNo, Description: desc, CreatedBy: userID, Entries: []services.JournalEntryParam{
			{AccountCode: expense.Code, Debit: amount, Description: desc},
			{AccountCode: accum.Code, Credit: amount, Description: desc},
		}})
	if err != nil {
		return err
	}
	if err := tx.Create(&models.AssetDepreciation{FixedAssetID: a.ID, RunID: &run.ID, Period: run.Period, PeriodDate: run.Date, Amount: amount, JournalID: &jrn.ID}).Error; err != nil {
		return err
	}
	run.AssetCount++
	run.TotalAmount = round2(run.TotalAmount + amount)
	return setAssetBook(tx, a, round2(a.AccumulatedDeprec+amount))
}

// setAssetBook: akumulasi & nilai buku selalu diubah bersama supaya cocok dengan harga perolehan.
func setAssetBook(tx *gorm.DB, a *models.FixedAsset, accumulated float64) error {
	a.AccumulatedDeprec, a.BookValue = accumulated, round2(a.AcquisitionCost-accumulated)
	return tx.Model(&models.FixedAsset{}).Where("id = ?", a.ID).Updates(map[string]interface{}{"accumulated_deprec": a.AccumulatedDeprec, "book_value": a.BookValue}).Error
}

type deprecRunRow struct {
	models.AssetDepreciationRun
	CreatedByName string `json:"created_by_name"`
	CanCancel     bool   `json:"can_cancel"`
}

// GetDepreciationRuns: riwayat proses penyusutan.
func (h *AccountingHandler) GetDepreciationRuns(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	closed, err := loadClosedPeriods(database.DB, companyID)
	if err != nil {
		sendAssetErr(c, "Gagal membaca periode buku", err)
		return
	}
	rows := []deprecRunRow{}
	if err := database.DB.Raw(`SELECT r.*, u.username AS created_by_name, r.status = 'POSTED' AND NOT EXISTS (SELECT 1 FROM asset_depreciations d
			JOIN asset_depreciations n ON n.fixed_asset_id = d.fixed_asset_id AND n.period > d.period AND n.deleted_at IS NULL
			WHERE d.run_id = r.id AND d.deleted_at IS NULL) AS can_cancel
		FROM asset_depreciation_runs r LEFT JOIN users u ON u.id = r.created_by
		WHERE r.deleted_at IS NULL AND r.company_id = ? AND r.branch_id IN ? ORDER BY r.period DESC, r.created_at DESC`, companyID, viewBranchIDs(c)).Scan(&rows).Error; err != nil {
		sendAssetErr(c, "Gagal membaca riwayat", err)
		return
	}
	for i := range rows {
		rows[i].CanCancel = rows[i].CanCancel && !closed[rows[i].Period]
	}
	utils.SendSuccess(c, "Riwayat penyusutan", rows)
}

// CancelDepreciationRun: POST /accounting/assets/depreciate/runs/:id/cancel {reason}
func (h *AccountingHandler) CancelDepreciationRun(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	reason := strings.Join(strings.Fields(req.Reason), " ")
	if n := len([]rune(reason)); n < 5 || n > 200 {
		utils.SendError(c, http.StatusBadRequest, "Alasan pembatalan wajib diisi (5 sampai 200 huruf)", nil)
		return
	}
	var run models.AssetDepreciationRun
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		if tx.Where("id = ? AND company_id = ? AND branch_id IN ?", id, companyID, viewBranchIDs(c)).Limit(1).Find(&run).RowsAffected == 0 {
			return docErr("Proses penyusutan tidak ditemukan")
		}
		closed, err := loadClosedPeriods(tx, companyID)
		if err != nil {
			return err
		}
		if closed[run.Period] {
			return docErr("Tahun buku " + run.Period[:4] + " sudah ditutup")
		}
		// Kunci aset dulu (urutan kunci sama dengan proses), baru statusnya dibaca lagi
		var assets []models.FixedAsset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN (SELECT fixed_asset_id FROM asset_depreciations WHERE run_id = ?)", run.ID).
			Order("asset_code").Find(&assets).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&run, "id = ?", id).Error; err != nil {
			return err
		}
		if run.Status != "POSTED" {
			return docErr("Penyusutan " + run.DocNo + " sudah dibatalkan")
		}
		byID := map[uuid.UUID]*models.FixedAsset{}
		for i := range assets {
			byID[assets[i].ID] = &assets[i]
		}
		var deps []models.AssetDepreciation
		if err := tx.Where("run_id = ?", run.ID).Find(&deps).Error; err != nil {
			return err
		}
		for _, d := range deps {
			a := byID[d.FixedAssetID]
			if a == nil || d.JournalID == nil {
				return docErr("Rincian penyusutan " + run.DocNo + " tidak lengkap, pembatalan tidak bisa dilakukan")
			}
			var later string
			if err := tx.Raw("SELECT COALESCE(MAX(period),'') FROM asset_depreciations WHERE fixed_asset_id = ? AND period > ? AND deleted_at IS NULL", a.ID, d.Period).Scan(&later).Error; err != nil {
				return err
			}
			if later != "" {
				return docErr("Batalkan dulu penyusutan bulan " + periodText(later) + " (aset " + a.AssetCode + ")")
			}
			desc := truncRunes(fmt.Sprintf("Batal penyusutan %s %s: %s", periodText(run.Period), a.AssetCode, reason), 250)
			if _, err := reverseJournalID(tx, *d.JournalID, userID, "DEPRECIATION_VOID", run.DocNo, desc, d.PeriodDate); err != nil {
				return err
			}
			if err := setAssetBook(tx, a, round2(a.AccumulatedDeprec-d.Amount)); err != nil {
				return err
			}
		}
		// Rincian hanya ditandai batal (soft delete). Jurnal asal dan pembaliknya tetap ada.
		if err := tx.Where("run_id = ?", run.ID).Delete(&models.AssetDepreciation{}).Error; err != nil {
			return err
		}
		now := time.Now()
		return tx.Model(&run).Updates(map[string]interface{}{"status": "CANCELLED", "cancel_reason": reason, "cancelled_at": now, "cancelled_by": userID}).Error
	})
	if err != nil {
		sendAssetErr(c, "Pembatalan gagal", err)
		return
	}
	utils.SendSuccess(c, "Penyusutan "+run.DocNo+" dibatalkan", run)
}

// reverseJournalID: jurnal kebalikan dari satu jurnal. Jurnal asal tetap ada.
func reverseJournalID(tx *gorm.DB, journalID, userID uuid.UUID, refType, refNo, desc string, date time.Time) (*models.Journal, error) {
	var j models.Journal
	if err := tx.First(&j, "id = ?", journalID).Error; err != nil {
		return nil, err
	}
	var rows []struct {
		Code          string
		Debit, Credit float64
	}
	if err := tx.Raw("SELECT a.code, e.debit, e.credit FROM journal_entries e JOIN accounts a ON a.id = e.account_id WHERE e.journal_id = ? AND e.deleted_at IS NULL", j.ID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	entries := make([]services.JournalEntryParam, 0, len(rows))
	for _, r := range rows {
		entries = append(entries, services.JournalEntryParam{AccountCode: r.Code, Debit: r.Credit, Credit: r.Debit, Description: desc})
	}
	return services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: j.CompanyID, BranchID: j.BranchID, Date: date,
		RefType: refType, RefNo: refNo, Description: desc, CreatedBy: userID, Entries: entries})
}
