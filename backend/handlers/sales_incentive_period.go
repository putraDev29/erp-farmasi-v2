package handlers

// Periode insentif: hitung (DRAFT, bisa diulang) → setujui → bayar (pembayaran komisi + jurnal Biaya Komisi / Kas-Bank).

import (
	"fmt"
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
		Receivers int     `json:"receivers"`
		Paid      float64 `json:"paid"`
	}
	var rows []row
	database.DB.Raw(`SELECT p.*, (SELECT COUNT(*) FROM incentive_payouts x WHERE x.period_id = p.id AND x.deleted_at IS NULL AND x.total_amount <> 0) AS receivers,
			(SELECT COALESCE(SUM(x.total_amount), 0) FROM incentive_payouts x WHERE x.period_id = p.id AND x.deleted_at IS NULL AND x.commission_pay_id IS NOT NULL) AS paid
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
			return fmt.Errorf("periode %s sudah %s; buka kembali dulu bila ingin menghitung ulang", req.Period, strings.ToLower(p.Status))
		}
		var later int64
		tx.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period > ? AND status <> ?", companyID, req.Period, models.IncentiveDraft).Count(&later)
		if later > 0 {
			return fmt.Errorf("periode sesudah %s sudah disetujui / dibayar; periode lama tidak bisa dihitung lagi", req.Period)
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
			if po.TotalAmount == 0 && po.PersonalBase == 0 && po.TeamBase == 0 {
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
		p.Notes = ""
		if res.UnassignedNo > 0 {
			p.Notes = fmt.Sprintf("%d pembayaran/retur (dasar %s) tanpa sales, tidak dihitung. Atur sales di faktur atau pelanggan.", res.UnassignedNo, formatRp(res.Unassigned))
		}
		return tx.Save(&p).Error
	})
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gagal menghitung insentif: "+err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Insentif "+req.Period+" dihitung", p)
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
		LEFT JOIN territories t ON t.id = r.territory_id LEFT JOIN sales_representatives pr ON pr.id = r.parent_id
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
		utils.SendError(c, http.StatusBadRequest, "Hanya periode DRAFT yang sudah dihitung yang bisa disetujui", nil)
		return
	}
	var earlier []string
	database.DB.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period < ? AND status = ?", p.CompanyID, p.Period, models.IncentiveDraft).Order("period").Pluck("period", &earlier)
	if len(earlier) > 0 {
		utils.SendError(c, http.StatusBadRequest, "Setujui dulu periode sebelumnya: "+strings.Join(earlier, ", ")+" (saldo & potongan dibawa berurutan)", nil)
		return
	}
	uid := c.MustGet("user_id").(uuid.UUID)
	now := time.Now()
	res := database.DB.Model(&models.IncentivePeriod{}).Where("id = ? AND status = ?", p.ID, models.IncentiveDraft).
		Updates(map[string]interface{}{"status": models.IncentiveApproved, "approved_at": now, "approved_by": uid})
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Status periode sudah berubah, muat ulang", nil)
		return
	}
	utils.SendSuccess(c, "Insentif "+p.Period+" disetujui", nil)
}

// POST /sales-incentive/periods/:id/reopen — DISETUJUI → DRAFT (belum ada yang dibayar).
func (h *SalesHandler) ReopenIncentivePeriod(c *gin.Context) {
	if denyIncentiveAdmin(c) {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	var paid int64
	database.DB.Model(&models.IncentivePayout{}).Where("period_id = ? AND commission_pay_id IS NOT NULL", p.ID).Count(&paid)
	if p.Status != models.IncentiveApproved || paid > 0 {
		utils.SendError(c, http.StatusBadRequest, "Hanya periode DISETUJUI yang belum dibayar yang bisa dibuka kembali", nil)
		return
	}
	// periode setelahnya yang sudah disetujui memakai potongan periode ini: jangan dibuka
	var later int64
	database.DB.Model(&models.IncentivePeriod{}).Where("company_id = ? AND period > ? AND status <> ?", p.CompanyID, p.Period, models.IncentiveDraft).Count(&later)
	if later > 0 {
		utils.SendError(c, http.StatusBadRequest, "Periode sesudahnya sudah disetujui / dibayar; periode ini tidak bisa dibuka kembali", nil)
		return
	}
	database.DB.Model(&models.IncentivePeriod{}).Where("id = ?", p.ID).Updates(map[string]interface{}{"status": models.IncentiveDraft, "approved_at": nil, "approved_by": nil})
	utils.SendSuccess(c, "Periode "+p.Period+" dibuka kembali (DRAFT)", nil)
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
		utils.SendError(c, http.StatusBadRequest, "Insentif harus disetujui dulu sebelum dibayar", nil)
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
