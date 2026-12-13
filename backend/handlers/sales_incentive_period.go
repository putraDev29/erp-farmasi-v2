package handlers

// Periode insentif: hitung (DRAFT, bisa diulang) → kunci (LOCK, permanen) → Export Payroll → bayar (pembayaran komisi + jurnal Biaya Komisi / Kas-Bank).

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GET /sales-incentive/periods
func (h *SalesHandler) IncentivePeriods(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	type row struct {
		models.IncentivePeriod
		Receivers    int     `json:"receivers"`
		Paid         float64 `json:"paid"`
		ApprovedName string  `json:"approved_name"`
	}
	var rows []row
	database.DB.Raw(`SELECT p.*, (SELECT COUNT(*) FROM incentive_payouts x WHERE x.period_id = p.id AND x.deleted_at IS NULL AND x.total_amount <> 0) AS receivers,
			(SELECT COALESCE(SUM(x.total_amount), 0) FROM incentive_payouts x WHERE x.period_id = p.id AND x.deleted_at IS NULL AND x.commission_pay_id IS NOT NULL) AS paid,
			COALESCE((SELECT u.full_name FROM users u WHERE u.id = p.approved_by), '') AS approved_name
		FROM incentive_periods p WHERE p.company_id = ? AND p.deleted_at IS NULL ORDER BY p.period DESC`, companyID).Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Periode insentif", rows)
}

// POST /sales-incentive/periods/calculate {period}
func (h *SalesHandler) CalculateIncentivePeriod(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		Period string `json:"period"`
	}
	_ = c.ShouldBindJSON(&req)
	start, _, err := parsePeriod(req.Period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if start.After(time.Now()) {
		utils.SendError(c, http.StatusBadRequest, "Periode belum berjalan", nil)
		return
	}
	var p models.IncentivePeriod
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		// kunci baris periode agar dua hitung bersamaan tidak menggandakan data
		found := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("company_id = ? AND period = ?", companyID, req.Period).First(&p).Error == nil
		if found && p.Status != models.IncentiveDraft {
			return fmt.Errorf("insentif %s sudah dikunci dan tidak bisa dihitung ulang", req.Period)
		}
		var later int64
		tx.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period > ? AND status <> ?", companyID, req.Period, models.IncentiveDraft).Count(&later)
		if later > 0 {
			return fmt.Errorf("bulan sesudah %s sudah dikunci; bulan ini tidak bisa dihitung lagi", req.Period)
		}
		if !found {
			p = models.IncentivePeriod{CompanyID: companyID, Period: req.Period, Status: models.IncentiveDraft}
			if err := tx.Create(&p).Error; err != nil {
				return err
			}
		}
		ctx, err := newIncCtx(tx, companyID, req.Period)
		if err != nil {
			return err
		}
		res := ctx.compute(p.ID)
		// hasil hitung DRAFT diganti seluruhnya (bukan data transaksi)
		tx.Unscoped().Where("period_id = ?", p.ID).Delete(&models.IncentiveLine{})
		tx.Unscoped().Where("period_id = ?", p.ID).Delete(&models.IncentivePayout{})
		for i := range res.Lines {
			res.Lines[i].PeriodID = p.ID
		}
		if len(res.Lines) > 0 {
			if err := tx.CreateInBatches(res.Lines, 200).Error; err != nil {
				return err
			}
		}
		total := 0.0
		for _, po := range res.Payouts {
			if po.TotalAmount == 0 && po.PersonalBase == 0 && po.TeamBase == 0 && po.Target == 0 && po.TeamTarget == 0 && po.OutletCount+po.TeamOutletCount == 0 {
				continue
			}
			po.PeriodID = p.ID
			if err := tx.Create(po).Error; err != nil {
				return err
			}
			if po.TotalAmount > 0 {
				total += po.TotalAmount
			}
		}
		now := time.Now()
		p.TotalAmount, p.CalculatedAt, p.CalculatedBy, p.SchemeJSON = round2(total), &now, &userID, schemeSnapshot(ctx.scheme)
		p.Notes = incentiveWarnings(res)
		return tx.Save(&p).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal menghitung insentif: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Insentif "+req.Period+" dihitung", p)
}

// incentiveWarnings: hal yang membuat omzet tidak menghasilkan insentif, supaya dibetulkan sebelum dikunci.
func incentiveWarnings(res incResult) string {
	w := []string{}
	if res.UnassignedNo > 0 {
		w = append(w, fmt.Sprintf("%d faktur/retur lunas (omzet %s) belum punya sales, tidak dihitung. Atur di menu Pelanggan Sales.", res.UnassignedNo, formatRp(res.Unassigned)))
	}
	if len(res.NoTarget) > 0 {
		w = append(w, "Target belum diisi, insentif omzetnya 0: "+strings.Join(res.NoTarget, ", ")+". Isi di menu Target.")
	}
	return strings.Join(w, " ")
}

type payoutOut struct {
	models.IncentivePayout
	Code          string `json:"code"`
	Name          string `json:"name"`
	TerritoryName string `json:"territory_name"`
	ParentName    string `json:"parent_name"`
}

func periodPayouts(periodID uuid.UUID) []payoutOut {
	var rows []payoutOut
	database.DB.Raw(`SELECT x.*, r.code, r.name, COALESCE(t.name, '') AS territory_name, COALESCE(pr.name, '') AS parent_name
		FROM incentive_payouts x JOIN sales_representatives r ON r.id = x.sales_rep_id
		LEFT JOIN territories t ON t.id = r.territory_id JOIN incentive_periods ip ON ip.id = x.period_id
		LEFT JOIN LATERAL (SELECT h.parent_id FROM sales_rep_histories h WHERE h.sales_rep_id = r.id AND h.deleted_at IS NULL
			AND h.valid_from < to_date(ip.period, 'YYYY-MM') + INTERVAL '1 month' ORDER BY h.valid_from DESC, h.created_at DESC LIMIT 1) hp ON true
		LEFT JOIN sales_representatives pr ON pr.id = hp.parent_id
		WHERE x.period_id = ? AND x.deleted_at IS NULL`, periodID).Scan(&rows)
	sort.Slice(rows, func(i, j int) bool {
		if a, b := models.SalesLevelRank(rows[i].Level), models.SalesLevelRank(rows[j].Level); a != b {
			return a > b
		}
		return rows[i].TotalAmount > rows[j].TotalAmount
	})
	if rows == nil {
		rows = []payoutOut{}
	}
	return rows
}

func loadIncentivePeriod(c *gin.Context) *models.IncentivePeriod {
	var p models.IncentivePeriod
	if err := database.DB.Where("id = ? AND company_id = ?", c.Param("id"), c.MustGet("company_id").(uuid.UUID)).First(&p).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Periode insentif tidak ditemukan", nil)
		return nil
	}
	return &p
}

// GET /sales-incentive/periods/:id
func (h *SalesHandler) IncentivePeriodDetail(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	utils.SendSuccess(c, "Detail periode insentif", gin.H{"period": p, "payouts": periodPayouts(p.ID)})
}

// GET /sales-incentive/periods/:id/slip/:rep_id — data slip (rincian per baris).
func (h *SalesHandler) IncentiveSlip(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	repID, err := uuid.Parse(c.Param("rep_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID sales tidak valid", nil)
		return
	}
	utils.SendSuccess(c, "Slip insentif", slipPayload(p, repID))
}

func slipPayload(p *models.IncentivePeriod, repID uuid.UUID) gin.H {
	var payout payoutOut
	for _, x := range periodPayouts(p.ID) {
		if x.SalesRepID == repID {
			payout = x
		}
	}
	type line struct {
		models.IncentiveLine
		SourceName string `json:"source_name"`
	}
	var lines []line
	database.DB.Raw(`SELECT l.*, COALESCE(r.name, '') AS source_name FROM incentive_lines l LEFT JOIN sales_representatives r ON r.id = l.source_rep_id
		WHERE l.period_id = ? AND l.sales_rep_id = ? AND l.deleted_at IS NULL ORDER BY l.kind, l.date`, p.ID, repID).Scan(&lines)
	if lines == nil {
		lines = []line{}
	}
	var company models.Company
	database.DB.Select("name, address, phone").First(&company, "id = ?", p.CompanyID)
	return gin.H{"period": p, "payout": payout, "lines": lines, "company": gin.H{"name": company.Name, "address": company.Address, "phone": company.Phone}}
}

// POST /sales-incentive/periods/:id/approve
func (h *SalesHandler) ApproveIncentivePeriod(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	if p.Status != models.IncentiveDraft || p.CalculatedAt == nil {
		utils.SendError(c, http.StatusBadRequest, "Hanya periode DRAFT yang sudah dihitung yang bisa dikunci", nil)
		return
	}
	// Bulan yang masih berjalan jangan dikunci: pembayaran setelah disetujui tidak akan ikut terhitung
	if _, end, err := parsePeriod(p.Period); err == nil && end.After(time.Now()) {
		utils.SendError(c, http.StatusBadRequest, "Bulan "+p.Period+" belum selesai. Insentif baru bisa dikunci mulai "+end.Format("02/01/2006"), nil)
		return
	}
	var earlier []string
	database.DB.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period < ? AND status = ?", p.CompanyID, p.Period, models.IncentiveDraft).Order("period").Pluck("period", &earlier)
	if len(earlier) > 0 {
		utils.SendError(c, http.StatusBadRequest, "Kunci dulu periode sebelumnya: "+strings.Join(earlier, ", ")+" (saldo minus dibawa berurutan)", nil)
		return
	}
	// Data bisa berubah sejak terakhir dihitung: yang dikunci harus angka terbaru, karena sesudah ini tidak bisa diubah
	if ctx, err := newIncCtx(database.DB, p.CompanyID, p.Period); err == nil {
		now, saved := map[uuid.UUID]float64{}, map[uuid.UUID]float64{}
		for id, po := range ctx.compute(p.ID).Payouts {
			now[id] = po.TotalAmount
		}
		for _, po := range periodPayouts(p.ID) {
			saved[po.SalesRepID] = po.TotalAmount
		}
		changed := false
		for id, v := range now {
			changed = changed || math.Abs(v-saved[id]) > 0.01
		}
		for id, v := range saved {
			changed = changed || math.Abs(v-now[id]) > 0.01
		}
		if changed {
			utils.SendError(c, http.StatusConflict, "Ada data yang berubah sejak terakhir dihitung. Klik Hitung Ulang, periksa angkanya, lalu kunci.", nil)
			return
		}
	}
	uid := c.MustGet("user_id").(uuid.UUID)
	now := time.Now()
	res := database.DB.Model(&models.IncentivePeriod{}).Where("id = ? AND status = ?", p.ID, models.IncentiveDraft).
		Updates(map[string]interface{}{"status": models.IncentiveApproved, "approved_at": now, "approved_by": uid})
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Status periode sudah berubah, muat ulang", nil)
		return
	}
	utils.SendSuccess(c, "Insentif "+p.Period+" dikunci", nil)
}

// GET /sales-incentive/periods/:id/export — Export Payroll (Excel), hanya periode yang sudah dikunci.
func (h *SalesHandler) ExportIncentivePeriod(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	if p.Status == models.IncentiveDraft {
		utils.SendError(c, http.StatusBadRequest, "Export Payroll tersedia setelah insentif dikunci", nil)
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	money, _ := f.NewStyle(&excelize.Style{NumFmt: 3})
	fill := func(sheet string, widths []float64, moneyCols string, head []interface{}, rows [][]interface{}) {
		_ = f.SetSheetRow(sheet, "A1", &head)
		last, _ := excelize.ColumnNumberToName(len(head))
		_ = f.SetCellStyle(sheet, "A1", last+"1", bold)
		for k, w := range widths {
			col, _ := excelize.ColumnNumberToName(k + 1)
			_ = f.SetColWidth(sheet, col, col, w)
		}
		for k := range rows {
			_ = f.SetSheetRow(sheet, fmt.Sprintf("A%d", k+2), &rows[k])
		}
		if from, to, ok := strings.Cut(moneyCols, ":"); ok && len(rows) > 0 {
			_ = f.SetCellStyle(sheet, from+"2", fmt.Sprintf("%s%d", to, len(rows)+1), money)
		}
	}
	_ = f.SetSheetName("Sheet1", "Payroll")
	rows, total := [][]interface{}{}, 0.0
	for _, x := range periodPayouts(p.ID) {
		target, base, pct := x.Target, x.PersonalBase, x.AchievementPct
		if x.Level != models.SalesLevelSales {
			target, base, pct = x.TeamTarget, x.TeamBase, x.TeamPct
		}
		pay := math.Max(x.TotalAmount, 0)
		total += pay
		rows = append(rows, []interface{}{x.Code, x.Name, salesLevelLabel[normSalesLevel(x.Level)], x.ParentName, pct, x.OutletCount + x.TeamOutletCount, target, base,
			x.SalesAmount + x.OverrideAmount, x.BonusAmount, x.OutletAmount, x.ReturnAmount, x.OverdueAmount + x.RefundAmount, x.CarryAmount, x.TotalAmount, pay, x.PaymentNo})
	}
	rows = append(rows, []interface{}{"", "TOTAL", "", "", "", "", "", "", "", "", "", "", "", "", "", round2(total), ""})
	fill("Payroll", []float64{11, 24, 10, 20, 13, 11, 16, 16, 16, 14, 16, 14, 18, 16, 16, 16, 18}, "G:P",
		[]interface{}{"Kode", "Nama", "Jabatan", "Atasan", "Pencapaian (%)", "Outlet Baru", "Target", "Omzet Lunas", "Insentif Sistem", "Bonus Omzet", "Bonus Outlet", "Retur", "Penggantian Faktur", "Minus Bulan Lalu", "Total", "Dibayarkan", "No. Pembayaran"}, rows)

	var lines []struct {
		models.IncentiveLine
		Name       string
		SourceName string
	}
	database.DB.Raw(`SELECT l.*, COALESCE(r.name, '') AS name, COALESCE(x.name, '') AS source_name FROM incentive_lines l
		LEFT JOIN sales_representatives r ON r.id = l.sales_rep_id LEFT JOIN sales_representatives x ON x.id = l.source_rep_id
		WHERE l.period_id = ? AND l.deleted_at IS NULL ORDER BY r.name, l.kind, l.date`, p.ID).Scan(&lines)
	detail := [][]interface{}{}
	for _, l := range lines {
		detail = append(detail, []interface{}{l.Name, l.Kind, l.Date.In(time.Local).Format("02/01/2006"), l.RefNo, l.Customer, l.SourceName, l.Rate, l.BonusRate, l.Base, l.Amount, l.Note})
	}
	_, _ = f.NewSheet("Rincian")
	fill("Rincian", []float64{24, 14, 12, 24, 28, 22, 12, 11, 16, 16, 50}, "I:J",
		[]interface{}{"Penerima", "Jenis", "Tanggal", "Dokumen", "Pelanggan", "Penjual", "Insentif (%)", "Bonus (%)", "Omzet", "Insentif (Rp)", "Keterangan"}, detail)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat berkas Excel", err.Error())
		return
	}
	c.Header("Content-Disposition", `attachment; filename="Payroll_Insentif_`+p.Period+`.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// POST /sales-incentive/periods/:id/pay {payment_method, account_id, date, rep_ids (opsional: sebagian)}
func (h *SalesHandler) PayIncentivePeriod(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	var req struct {
		PaymentMethod string      `json:"payment_method"`
		AccountID     *uuid.UUID  `json:"account_id"`
		Date          string      `json:"date"`
		RepIDs        []uuid.UUID `json:"rep_ids"`
	}
	_ = c.ShouldBindJSON(&req)
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	if p.Status != models.IncentiveApproved {
		utils.SendError(c, http.StatusBadRequest, "Insentif harus dikunci dulu sebelum dibayar", nil)
		return
	}
	payDate := time.Now()
	if t, err := time.ParseInLocation("2006-01-02", req.Date, time.Local); err == nil {
		payDate = t.Add(12 * time.Hour)
	}
	method := strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "KAS"
	}
	creditCode := "1-1121"
	if strings.Contains(method, "BANK") || strings.Contains(method, "TRANSFER") {
		creditCode = "1-1120"
	}
	if req.AccountID != nil && *req.AccountID != uuid.Nil {
		var acc models.Account
		if database.DB.Where("id = ? AND company_id = ?", *req.AccountID, companyID).First(&acc).Error != nil || acc.Code == "" {
			utils.SendError(c, http.StatusBadRequest, "Akun kas/bank tidak ditemukan", nil)
			return
		}
		creditCode = acc.Code
	}
	only := map[uuid.UUID]bool{}
	for _, id := range req.RepIDs {
		only[id] = true
	}
	paidCount, paidTotal := 0, 0.0
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		var pays []models.IncentivePayout
		tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("SalesRep").
			Where("period_id = ? AND commission_pay_id IS NULL AND total_amount > 0", p.ID).Find(&pays)
		expenseCode := services.ResolveSettingAccountCode(tx, companyID, "sales_commission_expense", "6-3020", "BIAYA KOMISI", "EXPENSE", "OPERATING_EXPENSE", "DEBIT")
		for i := range pays {
			po := &pays[i]
			if len(only) > 0 && !only[po.SalesRepID] {
				continue
			}
			name := ""
			if po.SalesRep != nil {
				name = po.SalesRep.Name
			}
			payNo, err := services.GenerateDocNumber(tx, companyID, "KOM")
			if err != nil {
				return err
			}
			comm := models.SalesCommissionPayment{CompanyID: companyID, BranchID: branchID, SalesRepID: po.SalesRepID, PaymentNo: payNo, Date: payDate,
				PaymentMethod: method, TotalAmount: po.TotalAmount, Notes: "Insentif sales periode " + p.Period, CreatedBy: userID}
			if err := tx.Create(&comm).Error; err != nil {
				return err
			}
			if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
				CompanyID: companyID, BranchID: branchID, Date: payDate, RefType: "SALES_COMMISSION", RefNo: payNo,
				Description: fmt.Sprintf("Insentif Sales %s periode %s (%s)", name, p.Period, payNo), CreatedBy: userID,
				Entries: []services.JournalEntryParam{
					{AccountCode: expenseCode, Debit: po.TotalAmount, Description: "Biaya Insentif Sales " + name + " " + p.Period},
					{AccountCode: creditCode, Credit: po.TotalAmount, Description: "Pembayaran Insentif " + payNo},
				},
			}); err != nil {
				return fmt.Errorf("jurnal %s: %v", name, err)
			}
			if err := tx.Model(po).Updates(map[string]interface{}{"commission_pay_id": comm.ID, "payment_no": payNo}).Error; err != nil {
				return err
			}
			paidCount++
			paidTotal += po.TotalAmount
		}
		if paidCount == 0 {
			return fmt.Errorf("tidak ada insentif yang perlu dibayar")
		}
		var left int64
		tx.Model(&models.IncentivePayout{}).Where("period_id = ? AND commission_pay_id IS NULL AND total_amount > 0", p.ID).Count(&left)
		if left == 0 {
			now := time.Now()
			return tx.Model(&models.IncentivePeriod{}).Where("id = ?", p.ID).Updates(map[string]interface{}{"status": models.IncentivePaid, "paid_at": now, "paid_by": userID}).Error
		}
		return nil
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal membayar insentif: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d insentif dibayar, total %s. Jurnal Biaya Komisi dibuat.", paidCount, formatRp(paidTotal)), nil)
}
