package handlers

// Insentif untuk aplikasi HP Sales: pencapaian sendiri, tim (SPV/Manager), pelanggan, tagihan, slip.

import (
	"net/http"
	"sort"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// myRep: master sales milik akun login; nil (dan respons 404) bila belum dihubungkan.
func myRep(c *gin.Context) *uuid.UUID {
	id := salesRepOfUser(c.MustGet("company_id").(uuid.UUID), c.MustGet("user_id").(uuid.UUID))
	if id == nil {
		utils.SendError(c, http.StatusNotFound, "Akun ini belum dihubungkan ke master Sales. Minta admin menghubungkannya di Master > Sales.", nil)
	}
	return id
}

// subtreeIDs: diri sendiri + seluruh bawahan (struktur saat ini).
func subtreeIDs(ctx *incCtx, root uuid.UUID) map[uuid.UUID]bool {
	kids := map[uuid.UUID][]uuid.UUID{}
	for _, r := range ctx.reps {
		if r.ParentID != nil && !r.DeletedAt.Valid {
			kids[*r.ParentID] = append(kids[*r.ParentID], r.ID)
		}
	}
	out := map[uuid.UUID]bool{}
	var walk func(id uuid.UUID)
	walk = func(id uuid.UUID) {
		if out[id] {
			return
		}
		out[id] = true
		for _, k := range kids[id] {
			walk(k)
		}
	}
	walk(root)
	return out
}

// fillVisibleCustomers: jumlah pelanggan tiap anggota sama dengan yang tampil di daftar pelanggannya.
func fillVisibleCustomers(companyID uuid.UUID, n *repNode) {
	var cnt int64
	database.DB.Raw("SELECT COUNT(*) FROM customers x WHERE x.company_id = ? AND x.deleted_at IS NULL AND x.is_active = true AND ?",
		companyID, repScope(companyID, n.ID).customer("x")).Scan(&cnt)
	n.Customers = int(cnt)
	for _, k := range n.Children {
		fillVisibleCustomers(companyID, k)
	}
}

// GET /sales-incentive/me?period=
func (h *SalesHandler) MyIncentive(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id := myRep(c)
	if id == nil {
		return
	}
	f, err := loadPeriodFigures(companyID, defaultPeriod(c))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	out := repLinesPayload(f, *id)
	_, byID := buildRepTree(companyID, f, false)
	if n := byID[*id]; n != nil {
		fillVisibleCustomers(companyID, n)
		out["team"] = n // pohon diri sendiri + bawahan
	}
	if r := f.ctx.reps[*id]; r != nil {
		if parent, _ := f.ctx.positionIn(r); parent != nil && f.ctx.reps[*parent] != nil {
			out["parent_name"] = f.ctx.reps[*parent].Name
		}
	}
	goal := f.goalOf(*id)
	out["goal"] = goal
	// tren 6 bulan terakhir: omzet lunas pribadi, atau omzet tim untuk SPV / Manager
	mine := map[uuid.UUID]bool{*id: true}
	if goal.Team {
		mine = subtreeIDs(f.ctx, *id)
	}
	type trend struct {
		Period string  `json:"period"`
		Base   float64 `json:"base"`
	}
	trends := []trend{}
	if ps, _, err := parsePeriod(f.Period); err == nil {
		evs := f.ctx.events(ps.AddDate(0, -5, 0), ps.AddDate(0, 1, 0))
		sum := map[string]float64{}
		for _, e := range evs {
			if s := f.ctx.sellerOf(e.RepID, e.CustomerID); s != nil && mine[*s] {
				sum[e.Date.In(ps.Location()).Format("2006-01")] += e.Base
			}
		}
		for i := 5; i >= 0; i-- {
			k := ps.AddDate(0, -i, 0).Format("2006-01")
			trends = append(trends, trend{Period: k, Base: round2(sum[k])})
		}
	}
	out["trend"] = trends
	out["month_ended"] = !f.ctx.end.After(time.Now())
	utils.SendSuccess(c, "Insentif saya", out)
}

// GET /sales-incentive/me/customers?scope=team
func (h *SalesHandler) MyIncentiveCustomers(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id := myRep(c)
	if id == nil {
		return
	}
	ctx, err := newIncCtx(database.DB, companyID, defaultPeriod(c))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	scope := newSalesScope(companyID, c.MustGet("user_id").(uuid.UUID), c.Query("scope") == "team")
	recv := map[uuid.UUID][2]float64{} // pelanggan → [piutang, lewat batas]
	for _, inv := range openInvoices(ctx) {
		if inv.SellerID == nil || !scope.hasRep(*inv.SellerID) { // tagihan sales lain untuk pelanggan yang sama
			continue
		}
		v := recv[inv.CustomerID]
		v[0] += inv.Remaining
		if inv.Overdue {
			v[1] += inv.Remaining
		}
		recv[inv.CustomerID] = v
	}
	type row struct {
		ID          uuid.UUID `json:"id"`
		Code        string    `json:"code"`
		Name        string    `json:"name"`
		Address     string    `json:"address"`
		City        string    `json:"city"`
		Phone       string    `json:"phone"`
		Territory   string    `json:"territory"`
		SalesName   string    `json:"sales_name"`
		Outstanding float64   `json:"outstanding"`
		Overdue     float64   `json:"overdue"`
		Owned       bool      `json:"-"`
		CustomerCare
	}
	var all []row
	database.DB.Raw(`SELECT c.id, c.code, c.name, COALESCE(c.address, '') AS address, COALESCE(c.city, '') AS city, COALESCE(c.phone, '') AS phone,
			COALESCE(t.name, '') AS territory, c.sales_rep_id IS NOT NULL AS owned, `+customerCareCols+`
		FROM customers c LEFT JOIN territories t ON t.id = c.territory_id
		WHERE c.company_id = ? AND c.deleted_at IS NULL AND c.is_active = true AND ? ORDER BY c.name`, companyID, scope.customer("c")).Scan(&all)
	out := []row{}
	for _, r := range all {
		if s := ctx.sellerOf(nil, r.ID); s != nil {
			r.SalesName = ctx.reps[*s].Name
		}
		v := recv[r.ID]
		r.Outstanding, r.Overdue = round2(v[0]), round2(v[1])
		r.fill(ctx.scheme, r.Owned)
		out = append(out, r)
	}
	utils.SendSuccess(c, "Pelanggan saya", out)
}

// GET /sales-incentive/me/receivables?scope=team
func (h *SalesHandler) MyIncentiveReceivables(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	id := myRep(c)
	if id == nil {
		return
	}
	ctx, err := newIncCtx(database.DB, companyID, defaultPeriod(c))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	scope := map[uuid.UUID]bool{*id: true}
	if c.Query("scope") == "team" {
		scope = subtreeIDs(ctx, *id)
	}
	type row struct {
		recvInvoice
		SalesName string `json:"sales_name"`
	}
	out := []row{}
	var total, overdue float64
	var buckets [5]float64
	for _, inv := range openInvoices(ctx) {
		if inv.SellerID == nil || !scope[*inv.SellerID] {
			continue
		}
		out = append(out, row{recvInvoice: inv, SalesName: ctx.reps[*inv.SellerID].Name})
		total += inv.Remaining
		buckets[ageBucket(inv.AgeDays)] += inv.Remaining
		if inv.Overdue {
			overdue += inv.Remaining
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AgeDays > out[j].AgeDays })
	utils.SendSuccess(c, "Tagihan", gin.H{"invoices": out, "total": round2(total), "overdue": round2(overdue), "buckets": buckets,
		"overdue_months": ctx.scheme.OverdueMonths, "overdue_enabled": ctx.scheme.OverdueEnabled})
}

// GET /sales-incentive/me/slips — slip periode yang sudah disetujui / dibayar.
func (h *SalesHandler) MyIncentiveSlips(c *gin.Context) {
	id := myRep(c)
	if id == nil {
		return
	}
	type row struct {
		PeriodID    uuid.UUID `json:"period_id"`
		Period      string    `json:"period"`
		Status      string    `json:"status"`
		TotalAmount float64   `json:"total_amount"`
		PaymentNo   string    `json:"payment_no"`
	}
	var rows []row
	database.DB.Raw(`SELECT p.id AS period_id, p.period, p.status, x.total_amount, COALESCE(x.payment_no, '') AS payment_no
		FROM incentive_payouts x JOIN incentive_periods p ON p.id = x.period_id AND p.deleted_at IS NULL
		WHERE x.sales_rep_id = ? AND x.deleted_at IS NULL AND p.status <> ? AND (x.total_amount <> 0 OR x.personal_base <> 0 OR x.team_base <> 0) ORDER BY p.period DESC`, *id, models.IncentiveDraft).Scan(&rows)
	if rows == nil {
		rows = []row{}
	}
	utils.SendSuccess(c, "Slip insentif", rows)
}

// GET /sales-incentive/me/slips/:id
func (h *SalesHandler) MyIncentiveSlip(c *gin.Context) {
	id := myRep(c)
	if id == nil {
		return
	}
	p := loadIncentivePeriod(c)
	if p == nil {
		return
	}
	if p.Status == models.IncentiveDraft {
		utils.SendError(c, http.StatusBadRequest, "Slip tersedia setelah insentif dikunci", nil)
		return
	}
	utils.SendSuccess(c, "Slip insentif", slipPayload(p, *id))
}
