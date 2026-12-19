package handlers

// Dashboard Sales / SPV / Manager. Satu sumber untuk web ERP dan aplikasi HP: GET /dashboard/summary?period=YYYY-MM&scope=me|team.
// Semua angka hanya dari pelanggan & penjualan di batas data akun (lihat sales_scope.go).

import (
	"net/http"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type dashAchievement struct {
	Target    float64 `json:"target"`
	Base      float64 `json:"base"` // omzet lunas (nilai barang, tanpa PPN & ongkir)
	Pct       float64 `json:"pct"`
	Remaining float64 `json:"remaining"` // kekurangan menuju target
}

func newDashAchievement(target, base float64) dashAchievement {
	a := dashAchievement{Target: target, Base: round2(base)}
	if target > 0 {
		a.Pct = round2(base / target * 100)
		if base < target {
			a.Remaining = round2(target - base)
		}
	}
	return a
}

type dashMember struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Level       string    `json:"level"`
	Depth       int       `json:"depth"`
	Target      float64   `json:"target"`
	Base        float64   `json:"base"`
	Pct         float64   `json:"pct"`
	TeamBase    float64   `json:"team_base"`
	SalesAmount float64   `json:"sales_amount"`
	SalesCount  int       `json:"sales_count"`
	Customers   int       `json:"customers"`
	Outstanding float64   `json:"outstanding"`
	Members     int       `json:"members"`
}

func salesDashboard(c *gin.Context, s *salesScope) {
	period := defaultPeriod(c)
	start, end, err := parsePeriod(period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	db, branches := database.DB, viewBranchIDs(c)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	const saleFrom = ` FROM sales x LEFT JOIN customers cu ON cu.id = x.customer_id
		WHERE x.company_id = ? AND x.branch_id IN ? AND x.deleted_at IS NULL AND UPPER(COALESCE(x.status, '')) NOT IN ` + salesStatusExcluded + ` AND ? `
	const soldFrom = saleFrom + "AND NOT x.is_opening " // penjualan sungguhan, tanpa saldo awal piutang

	out := gin.H{"mode": "SALES", "period": period, "scope": "team", "has_team": false, "rep": nil, "achievement": nil, "team_achievement": nil, "incentive": nil, "members": []dashMember{}}
	if c.Query("scope") == "me" {
		out["scope"] = "me"
	}

	// Penjualan & pesanan bulan ini
	type sum struct {
		Amount float64 `json:"amount"`
		Count  int     `json:"count"`
	}
	var sales, prevSales, orders sum
	sumSQL := "SELECT COALESCE(SUM(x.total_amount), 0) AS amount, COUNT(*) AS count" + soldFrom + "AND x.date >= ? AND x.date < ?"
	db.Raw(sumSQL, s.companyID, branches, s.sale("x"), start, end).Scan(&sales)
	db.Raw(sumSQL, s.companyID, branches, s.sale("x"), start.AddDate(0, -1, 0), start).Scan(&prevSales)
	db.Raw(`SELECT COALESCE(SUM(x.total_amount), 0) AS amount, COUNT(*) AS count FROM sales_orders x
		WHERE x.company_id = ? AND x.branch_id IN ? AND x.deleted_at IS NULL AND UPPER(x.status) NOT IN ('CANCELLED', 'BATAL') AND x.date >= ? AND x.date < ? AND ?`,
		s.companyID, branches, start, end, s.order("x")).Scan(&orders)
	out["sales"], out["prev_sales"], out["orders"] = sales, prevSales, orders

	// Pesanan yang masih berjalan (semua tanggal)
	var waiting, running int64
	db.Raw(`SELECT COUNT(*) FROM sales_orders x WHERE x.company_id = ? AND x.branch_id IN ? AND x.deleted_at IS NULL AND x.sale_invoice_id IS NULL AND x.status IN ('PENDING', 'DRAFT') AND ?`,
		s.companyID, branches, s.order("x")).Scan(&waiting)
	db.Raw("SELECT COUNT(*)"+saleFrom+"AND COALESCE(x.fulfillment_status, '') <> '' AND x.status NOT IN ('SELESAI', 'DITERIMA')", s.companyID, branches, s.sale("x")).Scan(&running)
	out["orders_waiting"], out["orders_running"] = waiting, running

	// Piutang
	var recv struct {
		Total        float64 `json:"total"`
		Count        int     `json:"count"`
		Overdue      float64 `json:"overdue"`
		OverdueCount int     `json:"overdue_count"`
	}
	db.Raw(`SELECT COALESCE(SUM(x.remaining_amount), 0) AS total, COUNT(*) AS count,
			COALESCE(SUM(x.remaining_amount) FILTER (WHERE x.due_date < ?), 0) AS overdue, COUNT(*) FILTER (WHERE x.due_date < ?) AS overdue_count`+saleFrom+"AND x.remaining_amount > 0.5",
		today, today, s.companyID, branches, s.sale("x")).Scan(&recv)
	out["receivables"] = recv

	type due struct {
		ID           uuid.UUID `json:"id"`
		InvoiceNo    string    `json:"invoice_no"`
		CustomerName string    `json:"customer_name"`
		SalesName    string    `json:"sales_name"`
		DueDate      time.Time `json:"due_date"`
		Remaining    float64   `json:"remaining"`
		Days         int       `json:"days"` // negatif = sudah lewat
	}
	dues := []due{}
	db.Raw(`SELECT x.id, x.invoice_no, COALESCE(cu.name, '') AS customer_name, x.due_date, x.remaining_amount AS remaining,
			COALESCE((SELECT r.name FROM sales_representatives r WHERE r.id = COALESCE(x.sales_rep_id, cu.sales_rep_id)), '') AS sales_name`+saleFrom+
		"AND x.remaining_amount > 0.5 AND x.due_date < ? ORDER BY x.due_date LIMIT 50", s.companyID, branches, s.sale("x"), today.AddDate(0, 0, 8)).Scan(&dues)
	for i := range dues {
		d := dues[i].DueDate.In(now.Location())
		dues[i].Days = int(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, now.Location()).Sub(today).Hours() / 24)
	}
	out["due_receivables"] = dues

	// Pelanggan
	var custTotal, custActive int64
	db.Raw("SELECT COUNT(*) FROM customers x WHERE x.company_id = ? AND x.deleted_at IS NULL AND x.is_active = true AND ?", s.companyID, s.customer("x")).Scan(&custTotal)
	db.Raw("SELECT COUNT(DISTINCT x.customer_id)"+soldFrom+"AND x.date >= ? AND x.date < ?", s.companyID, branches, s.sale("x"), start, end).Scan(&custActive)
	out["customers"] = gin.H{"total": custTotal, "active": custActive}

	// Terlaris bulan ini
	type top struct {
		Name   string  `json:"name"`
		Qty    float64 `json:"qty"`
		Amount float64 `json:"amount"`
	}
	topCust, topProd := []top{}, []top{}
	db.Raw("SELECT COALESCE(cu.name, '-') AS name, COUNT(*) AS qty, SUM(x.total_amount) AS amount"+soldFrom+"AND x.date >= ? AND x.date < ? GROUP BY cu.id, cu.name ORDER BY amount DESC LIMIT 5",
		s.companyID, branches, s.sale("x"), start, end).Scan(&topCust)
	db.Raw(`SELECT p.name, SUM(si.qty) AS qty, SUM(si.total_amount) AS amount FROM sale_items si JOIN products p ON p.id = si.product_id JOIN sales x ON x.id = si.sale_id
		WHERE si.deleted_at IS NULL AND x.company_id = ? AND x.branch_id IN ? AND x.deleted_at IS NULL AND UPPER(COALESCE(x.status, '')) NOT IN `+salesStatusExcluded+`
			AND x.date >= ? AND x.date < ? AND ? GROUP BY p.id, p.name ORDER BY amount DESC LIMIT 5`, s.companyID, branches, start, end, s.sale("x")).Scan(&topProd)
	out["top_customers"], out["top_products"] = topCust, topProd

	// Faktur terakhir
	type recent struct {
		ID            uuid.UUID `json:"id"`
		InvoiceNo     string    `json:"invoice_no"`
		Date          time.Time `json:"date"`
		CustomerName  string    `json:"customer_name"`
		SalesName     string    `json:"sales_name"`
		TotalAmount   float64   `json:"total_amount"`
		Status        string    `json:"status"`
		PaymentStatus string    `json:"payment_status"`
	}
	recents := []recent{}
	db.Raw(`SELECT x.id, x.invoice_no, x.date, COALESCE(cu.name, '') AS customer_name, x.total_amount, x.status, COALESCE(x.payment_status, '') AS payment_status,
			COALESCE((SELECT r.name FROM sales_representatives r WHERE r.id = COALESCE(x.sales_rep_id, cu.sales_rep_id)), '') AS sales_name`+soldFrom+
		"ORDER BY x.date DESC, x.created_at DESC LIMIT 8", s.companyID, branches, s.sale("x")).Scan(&recents)
	out["recent_sales"] = recents

	// Grafik 6 bulan: penjualan (faktur) & omzet lunas
	type point struct {
		Period string  `json:"period"`
		Sales  float64 `json:"sales"`
		Paid   float64 `json:"paid"`
	}
	from := start.AddDate(0, -5, 0)
	var monthly []struct {
		Period string
		Amount float64
	}
	db.Raw("SELECT TO_CHAR(x.date, 'YYYY-MM') AS period, SUM(x.total_amount) AS amount"+soldFrom+"AND x.date >= ? AND x.date < ? GROUP BY 1",
		s.companyID, branches, s.sale("x"), from, end).Scan(&monthly)
	sold, paid := map[string]float64{}, map[string]float64{}
	for _, m := range monthly {
		sold[m.Period] = m.Amount
	}

	if s.rep == nil { // akun belum dihubungkan ke Master Sales: belum ada pencapaian
		out["notice"] = "Akun ini belum dihubungkan ke Master Sales, jadi pelanggan dan pencapaian belum bisa ditampilkan. Minta Admin menghubungkannya di Master > Sales."
	} else {
		f, err := loadPeriodFigures(s.companyID, period)
		if err != nil {
			utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
			return
		}
		for _, e := range f.ctx.events(from, end) {
			if id := f.ctx.sellerOf(e.RepID, e.CustomerID); id != nil && s.hasRep(*id) {
				paid[e.Date.In(now.Location()).Format("2006-01")] += e.Base
			}
		}
		_, byID := buildRepTree(s.companyID, f, true)
		parentName := ""
		if me := byID[s.rep.ID]; me != nil {
			if me.ParentID != nil && byID[*me.ParentID] != nil {
				parentName = byID[*me.ParentID].Name
			}
			out["has_team"] = len(me.Children) > 0
			if len(me.Children) == 0 || me.Target > 0 || me.PersonalBase != 0 { // SPV / Manager yang tidak menjual sendiri cukup pencapaian tim
				out["achievement"] = newDashAchievement(me.Target, me.PersonalBase)
			}
			if len(me.Children) > 0 {
				out["team_achievement"] = newDashAchievement(me.TeamTarget, me.TeamBase)
			}
			out["incentive"] = gin.H{"amount": me.Incentive, "rate": me.SalesRate, "status": f.Status}

			// Rincian per anggota tim
			var bySeller []struct {
				SalesRepID *uuid.UUID
				CustomerID *uuid.UUID
				CreatorID  *uuid.UUID // sales pembuat pesanan, bila faktur & pelanggan belum punya sales
				Amount     float64
				Count      int
			}
			db.Raw(`SELECT x.sales_rep_id, x.customer_id, (SELECT r.id FROM sales_orders o JOIN sales_representatives r ON r.user_id = o.created_by AND r.company_id = x.company_id AND r.deleted_at IS NULL WHERE o.id = x.sales_order_id LIMIT 1) AS creator_id,
					SUM(x.total_amount) AS amount, COUNT(*) AS count`+saleFrom+"AND x.date >= ? AND x.date < ? GROUP BY 1, 2, 3", s.companyID, branches, s.sale("x"), start, end).Scan(&bySeller)
			amt := map[uuid.UUID]sum{}
			for _, b := range bySeller {
				id := b.SalesRepID
				if b.CustomerID != nil {
					if v := f.ctx.sellerOf(b.SalesRepID, *b.CustomerID); v != nil {
						id = v
					}
				}
				if id == nil {
					id = b.CreatorID
				}
				if id != nil {
					v := amt[*id]
					amt[*id] = sum{v.Amount + b.Amount, v.Count + b.Count}
				}
			}
			members := []dashMember{}
			var walk func(n *repNode, depth int)
			walk = func(n *repNode, depth int) {
				if !n.IsActive && n.PersonalBase == 0 && amt[n.ID].Count == 0 && len(n.Children) == 0 { // sudah nonaktif & tanpa kegiatan bulan ini
					return
				}
				a := newDashAchievement(n.Target, n.PersonalBase)
				members = append(members, dashMember{ID: n.ID, Name: n.Name, Level: n.Level, Depth: depth, Target: n.Target, Base: n.PersonalBase, Pct: a.Pct,
					TeamBase: n.TeamBase, SalesAmount: amt[n.ID].Amount, SalesCount: amt[n.ID].Count, Customers: n.Customers, Outstanding: n.Outstanding, Members: n.Members})
				for _, k := range n.Children {
					walk(k, depth+1)
				}
			}
			if len(me.Children) > 0 && out["scope"] == "team" {
				fillVisibleCustomers(s.companyID, me)
				walk(me, 0)
			}
			out["members"] = members
		}
		out["rep"] = gin.H{"id": s.rep.ID, "code": s.rep.Code, "name": s.rep.Name, "level": normSalesLevel(s.rep.Level), "parent_name": parentName}
	}
	chart := make([]point, 0, 6)
	for i := 5; i >= 0; i-- {
		k := start.AddDate(0, -i, 0).Format("2006-01")
		chart = append(chart, point{Period: k, Sales: round2(sold[k]), Paid: round2(paid[k])})
	}
	out["chart"] = chart
	utils.SendSuccess(c, "Dashboard sales", out)
}
