package handlers

// Laporan insentif sales: struktur tim (pohon), pencapaian per bulan, piutang per sales (umur).

import (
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

// periodFigures: angka insentif periode. Periode yang sudah disetujui / dibayar memakai hasil tersimpan;
// selain itu dihitung langsung (perkiraan berjalan).
type periodFigures struct {
	Period   string                                `json:"period"`
	Status   string                                `json:"status"` // PERKIRAAN, DRAFT, DISETUJUI, DIBAYAR
	PeriodID *uuid.UUID                            `json:"period_id"`
	Payouts  map[uuid.UUID]*models.IncentivePayout `json:"-"`
	Lines    []models.IncentiveLine                `json:"-"`
	Unassig  float64                               `json:"unassigned_base"`
	ctx      *incCtx
}

func loadPeriodFigures(companyID uuid.UUID, period string) (*periodFigures, error) {
	ctx, err := newIncCtx(database.DB, companyID, period)
	if err != nil {
		return nil, err
	}
	f := &periodFigures{Period: period, Status: "PERKIRAAN", ctx: ctx, Payouts: map[uuid.UUID]*models.IncentivePayout{}}
	var p models.IncentivePeriod
	if database.DB.Where("company_id = ? AND period = ?", companyID, period).First(&p).Error == nil {
		f.PeriodID = &p.ID
		f.Status = p.Status
		if p.Status != models.IncentiveDraft {
			var pays []models.IncentivePayout
			database.DB.Where("period_id = ?", p.ID).Find(&pays)
			for i := range pays {
				f.Payouts[pays[i].SalesRepID] = &pays[i]
			}
			database.DB.Where("period_id = ?", p.ID).Order("date ASC").Find(&f.Lines)
			return f, nil
		}
	}
	exclude := uuid.Nil
	if f.PeriodID != nil {
		exclude = *f.PeriodID
	}
	res := ctx.compute(exclude)
	f.Payouts, f.Lines, f.Unassig = res.Payouts, res.Lines, round2(res.Unassigned)
	return f, nil
}

func defaultPeriod(c *gin.Context) string {
	if p := strings.TrimSpace(c.Query("period")); p != "" {
		return p
	}
	return time.Now().Format("2006-01")
}

type repNode struct {
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Level          string     `json:"level"`
	ParentID       *uuid.UUID `json:"parent_id"`
	TerritoryID    *uuid.UUID `json:"territory_id"`
	TerritoryName  string     `json:"territory_name"`
	IsActive       bool       `json:"is_active"`
	HasLogin       bool       `json:"has_login"`
	Target         float64    `json:"target"`
	PersonalBase   float64    `json:"personal_base"`
	TeamBase       float64    `json:"team_base"` // total pembayaran masuk seluruh subtree (termasuk diri sendiri)
	TeamTarget     float64    `json:"team_target"`
	AchievementPct float64    `json:"achievement_pct"`
	SalesRate      float64    `json:"sales_rate"`
	Incentive      float64    `json:"incentive"`
	Customers      int        `json:"customers"`
	Outstanding    float64    `json:"outstanding"`
	Overdue        float64    `json:"overdue"` // piutang lewat batas potongan
	Members        int        `json:"members"` // jumlah bawahan (semua tingkat)
	Children       []*repNode `json:"children"`
}

// buildRepTree: pohon struktur saat ini lengkap dengan angka periode.
func buildRepTree(companyID uuid.UUID, f *periodFigures, includeInactive bool) (roots []*repNode, byID map[uuid.UUID]*repNode) {
	byID = map[uuid.UUID]*repNode{}
	// piutang per sales (penjual yang berlaku)
	recv := receivablesBySeller(f.ctx)
	custCount := map[uuid.UUID]int{}
	for _, cst := range f.ctx.customers {
		if s := f.ctx.sellerOf(nil, cst.ID); s != nil {
			custCount[*s]++
		}
	}
	for _, r := range f.ctx.reps {
		if r.DeletedAt.Valid || (!includeInactive && !r.IsActive) {
			continue
		}
		n := &repNode{ID: r.ID, Code: r.Code, Name: r.Name, Level: normSalesLevel(r.Level), ParentID: r.ParentID, TerritoryID: r.TerritoryID,
			TerritoryName: r.TerritoryName, IsActive: r.IsActive, HasLogin: r.UserID != nil, Target: r.MonthlyTarget, Customers: custCount[r.ID], Children: []*repNode{}}
		if p := f.Payouts[r.ID]; p != nil {
			n.PersonalBase, n.AchievementPct, n.SalesRate, n.Incentive = p.PersonalBase, p.AchievementPct, p.SalesRate, p.TotalAmount
		} else if !r.CustomRate {
			n.SalesRate, _ = tierRate(f.ctx.scheme, r.MonthlyTarget, 0)
		} else {
			n.SalesRate = r.CommissionRate
		}
		if a := recv[r.ID]; a != nil {
			n.Outstanding, n.Overdue = a.Total, a.Overdue
		}
		byID[r.ID] = n
	}
	for _, n := range byID {
		if n.ParentID != nil && byID[*n.ParentID] != nil {
			p := byID[*n.ParentID]
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	var fill func(n *repNode)
	fill = func(n *repNode) {
		sort.Slice(n.Children, func(i, j int) bool {
			if a, b := models.SalesLevelRank(n.Children[i].Level), models.SalesLevelRank(n.Children[j].Level); a != b {
				return a > b
			}
			return n.Children[i].Name < n.Children[j].Name
		})
		n.TeamBase, n.TeamTarget, n.Members = n.PersonalBase, n.Target, 0
		for _, c := range n.Children {
			fill(c)
			n.TeamBase += c.TeamBase
			n.TeamTarget += c.TeamTarget
			n.Members += 1 + c.Members
		}
		n.TeamBase = round2(n.TeamBase)
	}
	sort.Slice(roots, func(i, j int) bool {
		if a, b := models.SalesLevelRank(roots[i].Level), models.SalesLevelRank(roots[j].Level); a != b {
			return a > b
		}
		return roots[i].Name < roots[j].Name
	})
	for _, r := range roots {
		fill(r)
	}
	if roots == nil {
		roots = []*repNode{}
	}
	return
}

// GET /sales-incentive/structure?period=&inactive=1
func (h *SalesHandler) IncentiveStructure(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	f, err := loadPeriodFigures(companyID, defaultPeriod(c))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	roots, _ := buildRepTree(companyID, f, c.Query("inactive") == "1")
	utils.SendSuccess(c, "Struktur tim sales", gin.H{"period": f.Period, "status": f.Status, "roots": roots, "unassigned_base": f.Unassig})
}

// GET /sales-incentive/achievement?period=
func (h *SalesHandler) IncentiveAchievement(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	period := defaultPeriod(c)
	f, err := loadPeriodFigures(companyID, period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	_, byID := buildRepTree(companyID, f, true)
	type row struct {
		*repNode
		ParentName     string  `json:"parent_name"`
		SalesAmount    float64 `json:"sales_amount"`
		OverrideAmount float64 `json:"override_amount"`
		ReturnAmount   float64 `json:"return_amount"`
		OverdueAmount  float64 `json:"overdue_amount"`
		RefundAmount   float64 `json:"refund_amount"`
		ReturnBase     float64 `json:"return_base"`
		PrevBase       float64 `json:"prev_base"` // bulan sebelumnya (perbandingan)
	}
	// dasar retur per penjual
	retBase := map[uuid.UUID]float64{}
	for _, l := range f.Lines {
		if l.Kind == models.IncentiveKindReturn && l.SalesRepID == l.SourceRepID && l.Level == models.SalesLevelSales {
			retBase[l.SourceRepID] += l.Base
		}
	}
	// bulan sebelumnya: pembayaran masuk saja (tanpa menghitung insentif)
	prev := map[uuid.UUID]float64{}
	if ps, _, err := parsePeriod(period); err == nil {
		for _, e := range f.ctx.events(ps.AddDate(0, -1, 0), ps) {
			if s := f.ctx.sellerOf(e.RepID, e.CustomerID); s != nil {
				prev[*s] += e.Base
			}
		}
	}
	rows := []row{}
	for id, n := range byID {
		r := row{repNode: n, ReturnBase: round2(retBase[id]), PrevBase: round2(prev[id])}
		if n.ParentID != nil && byID[*n.ParentID] != nil {
			r.ParentName = byID[*n.ParentID].Name
		}
		if p := f.Payouts[id]; p != nil {
			r.SalesAmount, r.OverrideAmount, r.ReturnAmount, r.OverdueAmount, r.RefundAmount = p.SalesAmount, p.OverrideAmount, p.ReturnAmount, p.OverdueAmount, p.RefundAmount
		}
		r.Children = nil
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		if a, b := models.SalesLevelRank(rows[i].Level), models.SalesLevelRank(rows[j].Level); a != b {
			return a > b
		}
		return rows[i].PersonalBase > rows[j].PersonalBase
	})
	utils.SendSuccess(c, "Pencapaian sales", gin.H{"period": f.Period, "status": f.Status, "rows": rows, "unassigned_base": f.Unassig, "scheme": f.ctx.scheme})
}

// GET /sales-incentive/lines?period=&rep_id= — rincian insentif satu orang (perkiraan / tersimpan).
func (h *SalesHandler) IncentiveLines(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	repID, err := uuid.Parse(c.Query("rep_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "rep_id tidak valid", nil)
		return
	}
	f, err := loadPeriodFigures(companyID, defaultPeriod(c))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	utils.SendSuccess(c, "Rincian insentif", repLinesPayload(f, repID))
}

type lineOut struct {
	models.IncentiveLine
	SourceName string `json:"source_name"`
}

func repLinesPayload(f *periodFigures, repID uuid.UUID) gin.H {
	lines := []lineOut{}
	for _, l := range f.Lines {
		if l.SalesRepID != repID {
			continue
		}
		name := ""
		if r := f.ctx.reps[l.SourceRepID]; r != nil {
			name = r.Name
		}
		lines = append(lines, lineOut{IncentiveLine: l, SourceName: name})
	}
	var payout *models.IncentivePayout
	if p := f.Payouts[repID]; p != nil {
		payout = p
	}
	var rep gin.H
	if r := f.ctx.reps[repID]; r != nil {
		rep = gin.H{"id": r.ID, "code": r.Code, "name": r.Name, "level": normSalesLevel(r.Level), "territory_name": r.TerritoryName, "target": r.MonthlyTarget}
	}
	return gin.H{"period": f.Period, "status": f.Status, "rep": rep, "payout": payout, "lines": lines}
}

// ---------- Piutang per sales ----------

type recvAgg struct {
	Total   float64
	Overdue float64
	Buckets [5]float64 // 0-30, 31-60, 61-90, 91-180, >180 hari sejak tanggal faktur
	Count   int
}

type recvInvoice struct {
	SaleID      uuid.UUID  `json:"sale_id"`
	InvoiceNo   string     `json:"invoice_no"`
	Date        time.Time  `json:"date"`
	DueDate     time.Time  `json:"due_date"`
	CustomerID  uuid.UUID  `json:"customer_id"`
	Customer    string     `json:"customer"`
	Total       float64    `json:"total"`
	Remaining   float64    `json:"remaining"`
	AgeDays     int        `json:"age_days"`
	PastDueDays int        `json:"past_due_days"`
	Overdue     bool       `json:"overdue"` // lewat batas potongan insentif
	SellerID    *uuid.UUID `json:"seller_id"`
}

func openInvoices(ctx *incCtx) []recvInvoice {
	var rows []incSale
	ctx.db.Raw(`SELECT s.id, s.invoice_no, s.date, s.due_date, s.customer_id, COALESCE(c.name, '') AS customer_name, s.sales_rep_id,
			s.total_amount, s.tax_amount, s.shipping_fee, s.paid_amount, s.remaining_amount AS remaining, s.status, s.payment_status AS pay_status
		FROM sales s LEFT JOIN customers c ON c.id = s.customer_id
		WHERE s.company_id = ? AND s.deleted_at IS NULL AND UPPER(COALESCE(s.status, '')) NOT IN `+salesStatusExcluded+` AND s.remaining_amount > 0.5
		ORDER BY s.date`, ctx.companyID).Scan(&rows)
	now := time.Now()
	limit := now.AddDate(0, -ctx.scheme.OverdueMonths, 0)
	out := make([]recvInvoice, 0, len(rows))
	for _, s := range rows {
		inv := recvInvoice{SaleID: s.ID, InvoiceNo: s.InvoiceNo, Date: s.Date, DueDate: s.DueDate, CustomerID: s.CustomerID, Customer: s.CustomerName,
			Total: s.TotalAmount, Remaining: s.Remaining, AgeDays: int(now.Sub(s.Date).Hours() / 24), Overdue: s.Date.Before(limit),
			SellerID: ctx.sellerOf(s.SalesRepID, s.CustomerID)}
		if !s.DueDate.IsZero() && now.After(s.DueDate) {
			inv.PastDueDays = int(now.Sub(s.DueDate).Hours() / 24)
		}
		out = append(out, inv)
	}
	return out
}

func ageBucket(days int) int {
	switch {
	case days <= 30:
		return 0
	case days <= 60:
		return 1
	case days <= 90:
		return 2
	case days <= 180:
		return 3
	}
	return 4
}

func receivablesBySeller(ctx *incCtx) map[uuid.UUID]*recvAgg {
	m := map[uuid.UUID]*recvAgg{}
	for _, inv := range openInvoices(ctx) {
		if inv.SellerID == nil {
			continue
		}
		a := m[*inv.SellerID]
		if a == nil {
			a = &recvAgg{}
			m[*inv.SellerID] = a
		}
		a.Total += inv.Remaining
		a.Buckets[ageBucket(inv.AgeDays)] += inv.Remaining
		a.Count++
		if inv.Overdue {
			a.Overdue += inv.Remaining
		}
	}
	return m
}

// GET /sales-incentive/receivables?rep_id= — tanpa rep_id: ringkasan per sales; dengan rep_id: daftar faktur.
func (h *SalesHandler) IncentiveReceivables(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	if denyIncentiveAdmin(c) {
		return
	}
	ctx, _ := newIncCtx(database.DB, companyID, time.Now().Format("2006-01"))
	if v := c.Query("rep_id"); v != "" {
		var list []recvInvoice
		for _, inv := range openInvoices(ctx) {
			if (v == "none" && inv.SellerID == nil) || (inv.SellerID != nil && inv.SellerID.String() == v) {
				list = append(list, inv)
			}
		}
		if list == nil {
			list = []recvInvoice{}
		}
		utils.SendSuccess(c, "Faktur belum lunas", gin.H{"invoices": list, "overdue_months": ctx.scheme.OverdueMonths})
		return
	}
	type row struct {
		ID            *uuid.UUID `json:"id"`
		Code          string     `json:"code"`
		Name          string     `json:"name"`
		Level         string     `json:"level"`
		TerritoryName string     `json:"territory_name"`
		ParentName    string     `json:"parent_name"`
		Count         int        `json:"count"`
		Total         float64    `json:"total"`
		Overdue       float64    `json:"overdue"`
		Buckets       [5]float64 `json:"buckets"`
	}
	agg := map[string]*row{}
	for _, inv := range openInvoices(ctx) {
		key := "none"
		if inv.SellerID != nil {
			key = inv.SellerID.String()
		}
		r := agg[key]
		if r == nil {
			r = &row{Name: "(Tanpa sales)"}
			if inv.SellerID != nil {
				id := *inv.SellerID
				rep := ctx.reps[id]
				r.ID, r.Code, r.Name, r.Level, r.TerritoryName = &id, rep.Code, rep.Name, normSalesLevel(rep.Level), rep.TerritoryName
				if rep.ParentID != nil && ctx.reps[*rep.ParentID] != nil {
					r.ParentName = ctx.reps[*rep.ParentID].Name
				}
			}
			agg[key] = r
		}
		r.Count++
		r.Total += inv.Remaining
		r.Buckets[ageBucket(inv.AgeDays)] += inv.Remaining
		if inv.Overdue {
			r.Overdue += inv.Remaining
		}
	}
	rows := make([]*row, 0, len(agg))
	for _, r := range agg {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Total > rows[j].Total })
	utils.SendSuccess(c, "Piutang per sales", gin.H{"rows": rows, "overdue_months": ctx.scheme.OverdueMonths, "overdue_enabled": ctx.scheme.OverdueEnabled})
}
