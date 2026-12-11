package handlers

// Mesin hitung insentif sales multi level.
//
// Sumber dasar (nilai barang = jumlah × (total − PPN − ongkir) / total):
//   - pembayaran saat faktur  : LEAST(paid_amount, total) − pelunasan piutang, tanggal faktur
//   - pelunasan piutang       : customer_payment_details.amount_paid (BG/cek baru dihitung saat cair, tanggal cair; BATAL diabaikan)
//   - retur                   : mengurangi dasar di bulan retur (status disetujui ke atas), dibatasi nilai yang sudah dibayar
// Penjual = sales di faktur → sales pelanggan → satu-satunya sales di wilayah pelanggan.
// Atasan & level = yang berlaku pada tanggal pembayaran (riwayat struktur).

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type incRep struct {
	models.SalesRepresentative
	TerritoryName string
	hist          []models.SalesRepHistory // urut ValidFrom naik
}

// positionAt: atasan & level pada tanggal t.
func (r *incRep) positionAt(t time.Time) (parent *uuid.UUID, level string) {
	parent, level = r.ParentID, normSalesLevel(r.Level)
	for i := len(r.hist) - 1; i >= 0; i-- {
		if !r.hist[i].ValidFrom.After(t) {
			return r.hist[i].ParentID, normSalesLevel(r.hist[i].Level)
		}
	}
	return
}

type incEvent struct {
	Kind       string // PAY, RETUR
	SaleID     *uuid.UUID
	RefNo      string
	CustomerID uuid.UUID
	Customer   string
	RepID      *uuid.UUID // sales di dokumen
	Date       time.Time
	Base       float64 // nilai barang (negatif untuk retur)
}

type incSale struct {
	ID           uuid.UUID
	InvoiceNo    string
	Date         time.Time
	DueDate      time.Time
	CustomerID   uuid.UUID
	CustomerName string
	SalesRepID   *uuid.UUID
	TotalAmount  float64
	TaxAmount    float64
	ShippingFee  float64
	PaidAmount   float64
	Remaining    float64
	Status       string
	PayStatus    string
}

func (s incSale) goodsRatio() float64 {
	if s.TotalAmount <= 0 {
		return 0
	}
	r := (s.TotalAmount - s.TaxAmount - s.ShippingFee) / s.TotalAmount
	return math.Max(0, math.Min(1, r))
}

type incCustomer struct {
	ID          uuid.UUID
	SalesRepID  *uuid.UUID
	TerritoryID *uuid.UUID
}

// incCtx: data satu unit usaha untuk satu periode.
type incCtx struct {
	db        *gorm.DB
	companyID uuid.UUID
	scheme    models.IncentiveScheme
	start     time.Time
	end       time.Time // eksklusif
	reps      map[uuid.UUID]*incRep
	customers map[uuid.UUID]incCustomer
	terrSales map[uuid.UUID]*uuid.UUID
}

func parsePeriod(p string) (time.Time, time.Time, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(p), time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("periode harus berformat YYYY-MM")
	}
	return t, t.AddDate(0, 1, 0), nil
}

func newIncCtx(db *gorm.DB, companyID uuid.UUID, period string) (*incCtx, error) {
	start, end, err := parsePeriod(period)
	if err != nil {
		return nil, err
	}
	ctx := &incCtx{db: db, companyID: companyID, scheme: loadIncentiveScheme(db, companyID), start: start, end: end,
		reps: map[uuid.UUID]*incRep{}, customers: map[uuid.UUID]incCustomer{}, terrSales: map[uuid.UUID]*uuid.UUID{}}

	var reps []models.SalesRepresentative
	db.Unscoped().Where("company_id = ?", companyID).Find(&reps)
	var terr []models.Territory
	db.Where("company_id = ?", companyID).Find(&terr)
	tname := map[uuid.UUID]string{}
	for _, t := range terr {
		tname[t.ID] = t.Name
	}
	for i := range reps {
		r := &incRep{SalesRepresentative: reps[i]}
		if r.TerritoryID != nil {
			r.TerritoryName = tname[*r.TerritoryID]
		}
		ctx.reps[r.ID] = r
	}
	var hist []models.SalesRepHistory
	db.Where("company_id = ?", companyID).Order("valid_from ASC, created_at ASC").Find(&hist)
	for _, h := range hist {
		if r := ctx.reps[h.SalesRepID]; r != nil {
			r.hist = append(r.hist, h)
		}
	}
	// Sales default per wilayah: tepat satu sales level SALES yang aktif
	count := map[uuid.UUID][]uuid.UUID{}
	for _, r := range ctx.reps {
		if r.DeletedAt.Valid || !r.IsActive || r.TerritoryID == nil || normSalesLevel(r.Level) != models.SalesLevelSales {
			continue
		}
		count[*r.TerritoryID] = append(count[*r.TerritoryID], r.ID)
	}
	for t, ids := range count {
		if len(ids) == 1 {
			id := ids[0]
			ctx.terrSales[t] = &id
		}
	}
	var custs []incCustomer
	db.Raw("SELECT id, sales_rep_id, territory_id FROM customers WHERE company_id = ?", companyID).Scan(&custs)
	for _, c := range custs {
		ctx.customers[c.ID] = c
	}
	return ctx, nil
}

// sellerOf: sales penjual faktur / retur.
func (ctx *incCtx) sellerOf(docRep *uuid.UUID, customerID uuid.UUID) *uuid.UUID {
	if docRep != nil && *docRep != uuid.Nil && ctx.reps[*docRep] != nil {
		return docRep
	}
	if c, ok := ctx.customers[customerID]; ok {
		if c.SalesRepID != nil && ctx.reps[*c.SalesRepID] != nil {
			return c.SalesRepID
		}
		if c.TerritoryID != nil {
			return ctx.terrSales[*c.TerritoryID]
		}
	}
	return nil
}

// chainAt: penjual lalu atasan-atasannya pada tanggal t, beserta level masing-masing.
type chainNode struct {
	ID    uuid.UUID
	Level string
}

func (ctx *incCtx) chainAt(seller uuid.UUID, t time.Time) []chainNode {
	out := []chainNode{}
	seen := map[uuid.UUID]bool{}
	cur := &seller
	for depth := 0; cur != nil && depth < 10; depth++ {
		r := ctx.reps[*cur]
		if r == nil || seen[r.ID] {
			break
		}
		seen[r.ID] = true
		parent, level := r.positionAt(t)
		out = append(out, chainNode{ID: r.ID, Level: level})
		cur = parent
	}
	return out
}

func (ctx *incCtx) levelRate(r *incRep, level string) float64 {
	if r.CustomRate {
		return r.OverrideRate
	}
	switch level {
	case models.SalesLevelManager:
		return ctx.scheme.ManagerRate
	case models.SalesLevelSPV:
		return ctx.scheme.SpvRate
	}
	return 0
}

const salesStatusExcluded = "('CANCELLED', 'DRAFT', 'VOID', 'BATAL')"

// loadSales: faktur berdasarkan id.
func (ctx *incCtx) loadSales(ids []uuid.UUID) map[uuid.UUID]incSale {
	out := map[uuid.UUID]incSale{}
	if len(ids) == 0 {
		return out
	}
	var rows []incSale
	ctx.db.Raw(`SELECT s.id, s.invoice_no, s.date, s.due_date, s.customer_id, COALESCE(c.name, '') AS customer_name, s.sales_rep_id,
			s.total_amount, s.tax_amount, s.shipping_fee, s.paid_amount, s.remaining_amount AS remaining, s.status, s.payment_status AS pay_status
		FROM sales s LEFT JOIN customers c ON c.id = s.customer_id WHERE s.id IN ?`, ids).Scan(&rows)
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

// events: pembayaran & retur di [from, to).
func (ctx *incCtx) events(from, to time.Time) []incEvent {
	evs := []incEvent{}
	// 1) Pembayaran saat faktur dibuat
	var atSale []struct {
		ID         uuid.UUID
		InvoiceNo  string
		CustomerID uuid.UUID
		Customer   string
		SalesRepID *uuid.UUID
		Date       time.Time
		Paid       float64
		Ratio      float64
	}
	ctx.db.Raw(`SELECT s.id, s.invoice_no, s.customer_id, COALESCE(c.name, '') AS customer, s.sales_rep_id, s.date,
			GREATEST(LEAST(s.paid_amount, s.total_amount) - COALESCE((SELECT SUM(d.amount_paid) FROM customer_payment_details d
				JOIN customer_payments p ON p.id = d.customer_payment_id AND p.deleted_at IS NULL
				WHERE d.sale_id = s.id AND d.deleted_at IS NULL), 0), 0) AS paid,
			CASE WHEN s.total_amount > 0 THEN GREATEST(LEAST((s.total_amount - s.tax_amount - s.shipping_fee) / s.total_amount, 1), 0) ELSE 0 END AS ratio
		FROM sales s LEFT JOIN customers c ON c.id = s.customer_id
		WHERE s.company_id = ? AND s.deleted_at IS NULL AND UPPER(COALESCE(s.status, '')) NOT IN `+salesStatusExcluded+`
			AND s.date >= ? AND s.date < ?`, ctx.companyID, from, to).Scan(&atSale)
	for _, s := range atSale {
		if s.Paid <= 0.005 {
			continue
		}
		id := s.ID
		evs = append(evs, incEvent{Kind: "PAY", SaleID: &id, RefNo: s.InvoiceNo, CustomerID: s.CustomerID, Customer: s.Customer, RepID: s.SalesRepID,
			Date: s.Date, Base: round2(s.Paid * s.Ratio)})
	}
	// 2) Pelunasan piutang (BG / cek dihitung saat cair)
	var pays []struct {
		SaleID     uuid.UUID
		InvoiceNo  string
		PaymentNo  string
		CustomerID uuid.UUID
		Customer   string
		SalesRepID *uuid.UUID
		PayDate    time.Time
		Amount     float64
		Ratio      float64
	}
	ctx.db.Raw(`SELECT * FROM (
			SELECT s.id AS sale_id, s.invoice_no, p.payment_no, s.customer_id, COALESCE(c.name, '') AS customer, s.sales_rep_id,
				CASE WHEN UPPER(p.payment_method) ~ '(BG|CEK|GIRO|CHEQUE)' THEN p.cleared_date ELSE p.date END AS pay_date,
				d.amount_paid AS amount,
				CASE WHEN s.total_amount > 0 THEN GREATEST(LEAST((s.total_amount - s.tax_amount - s.shipping_fee) / s.total_amount, 1), 0) ELSE 0 END AS ratio,
				(UPPER(p.payment_method) !~ '(BG|CEK|GIRO|CHEQUE)' OR p.is_cleared) AS ok
			FROM customer_payment_details d
			JOIN customer_payments p ON p.id = d.customer_payment_id AND p.deleted_at IS NULL AND UPPER(COALESCE(p.check_status, '')) <> 'BATAL'
			JOIN sales s ON s.id = d.sale_id AND s.deleted_at IS NULL
			LEFT JOIN customers c ON c.id = s.customer_id
			WHERE p.company_id = ? AND d.deleted_at IS NULL AND d.amount_paid > 0
		) x WHERE x.ok AND x.pay_date >= ? AND x.pay_date < ?`, ctx.companyID, from, to).Scan(&pays)
	for _, p := range pays {
		id := p.SaleID
		evs = append(evs, incEvent{Kind: "PAY", SaleID: &id, RefNo: p.InvoiceNo + " / " + p.PaymentNo, CustomerID: p.CustomerID, Customer: p.Customer,
			RepID: p.SalesRepID, Date: p.PayDate, Base: round2(p.Amount * p.Ratio)})
	}
	// 3) Retur (mengurangi di bulan retur)
	var rets []struct {
		ID         uuid.UUID
		ReturnNo   string
		SaleID     *uuid.UUID
		CustomerID uuid.UUID
		Customer   string
		SalesRepID *uuid.UUID
		Date       time.Time
		Goods      float64
	}
	ctx.db.Raw(`SELECT r.id, r.return_no, r.sale_id, r.customer_id, COALESCE(c.name, '') AS customer, COALESCE(r.sales_rep_id, s.sales_rep_id) AS sales_rep_id, r.date,
			GREATEST(r.total_amount - COALESCE(r.other_cost, 0), 0) /
				(CASE WHEN UPPER(COALESCE(r.tax_type, 'NON')) <> 'NON' AND r.tax_percent > 0 THEN 1 + r.tax_percent / 100 ELSE 1 END) AS goods
		FROM sales_returns r
		LEFT JOIN sales s ON s.id = r.sale_id
		LEFT JOIN customers c ON c.id = r.customer_id
		WHERE r.company_id = ? AND r.deleted_at IS NULL AND r.status IN ('DISETUJUI_ADMIN', 'BARANG_DITERIMA', 'SELESAI')
			AND r.date >= ? AND r.date < ?`, ctx.companyID, from, to).Scan(&rets)
	for _, r := range rets {
		goods := r.Goods
		if r.SaleID != nil {
			// dibatasi nilai barang yang sudah dibayar dari faktur tsb
			var paidGoods float64
			ctx.db.Raw(`SELECT CASE WHEN s.total_amount > 0 THEN LEAST(s.paid_amount, s.total_amount) * GREATEST(LEAST((s.total_amount - s.tax_amount - s.shipping_fee) / s.total_amount, 1), 0) ELSE 0 END
				FROM sales s WHERE s.id = ?`, *r.SaleID).Scan(&paidGoods)
			goods = math.Min(goods, paidGoods)
		}
		if goods <= 0.005 {
			continue
		}
		evs = append(evs, incEvent{Kind: "RETUR", SaleID: r.SaleID, RefNo: r.ReturnNo, CustomerID: r.CustomerID, Customer: r.Customer,
			RepID: r.SalesRepID, Date: r.Date, Base: -round2(goods)})
	}
	return evs
}

// incResult: hasil hitung satu periode (belum disimpan).
type incResult struct {
	Lines        []models.IncentiveLine
	Payouts      map[uuid.UUID]*models.IncentivePayout
	Unassigned   float64 // dasar pembayaran tanpa sales
	UnassignedNo int
}

type priorOverdue struct {
	SaleID     uuid.UUID
	SalesRepID uuid.UUID
	Kind       string
	Amount     float64
	Base       float64
	Rate       float64
	Level      string
	SourceRep  uuid.UUID
	PeriodID   uuid.UUID
}

// compute: hitung insentif periode. excludePeriodID = periode yang sedang dihitung ulang (barisnya diganti).
func (ctx *incCtx) compute(excludePeriodID uuid.UUID) incResult {
	res := incResult{Payouts: map[uuid.UUID]*models.IncentivePayout{}}
	payout := func(id uuid.UUID) *models.IncentivePayout {
		p := res.Payouts[id]
		if p == nil {
			r := ctx.reps[id]
			p = &models.IncentivePayout{CompanyID: ctx.companyID, SalesRepID: id, Level: normSalesLevel(r.Level), Target: r.MonthlyTarget}
			res.Payouts[id] = p
		}
		return p
	}

	evs := ctx.events(ctx.start, ctx.end)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].Date.Before(evs[j].Date) })

	type resolved struct {
		ev     incEvent
		seller uuid.UUID
	}
	var list []resolved
	for _, e := range evs {
		s := ctx.sellerOf(e.RepID, e.CustomerID)
		if s == nil {
			res.Unassigned += e.Base
			res.UnassignedNo++
			continue
		}
		list = append(list, resolved{e, *s})
		payout(*s).PersonalBase += e.Base
	}

	// Tarif sales per penjual dari pencapaian pribadi
	salesRate := map[uuid.UUID]float64{}
	rateOf := func(id uuid.UUID) float64 {
		if v, ok := salesRate[id]; ok {
			return v
		}
		r := ctx.reps[id]
		p := payout(id)
		var rate, pct float64
		if r.CustomRate {
			rate = r.CommissionRate
			if r.MonthlyTarget > 0 {
				pct = p.PersonalBase / r.MonthlyTarget * 100
			}
		} else {
			rate, pct = tierRate(ctx.scheme, r.MonthlyTarget, math.Max(p.PersonalBase, 0))
		}
		p.SalesRate, p.AchievementPct = rate, round2(pct)
		salesRate[id] = rate
		return rate
	}
	for id := range res.Payouts {
		rateOf(id)
	}

	addChain := func(kind string, saleID *uuid.UUID, ref, cust string, seller uuid.UUID, date time.Time, base float64, note string) {
		chain := ctx.chainAt(seller, date)
		for i, n := range chain {
			r := ctx.reps[n.ID]
			if i == 0 {
				rate := rateOf(n.ID)
				if rate != 0 {
					res.Lines = append(res.Lines, models.IncentiveLine{CompanyID: ctx.companyID, SalesRepID: n.ID, SourceRepID: seller, SaleID: saleID, RefNo: ref, Customer: cust,
						Kind: kind, Level: models.SalesLevelSales, Date: date, Base: base, Rate: rate, Amount: round2(base * rate / 100), Note: note})
				}
			}
			if n.Level == models.SalesLevelSales {
				continue
			}
			k := kind
			if kind == models.IncentiveKindSales {
				k = models.IncentiveKindOverride
			}
			rate := ctx.levelRate(r, n.Level)
			if rate == 0 {
				continue
			}
			if kind == models.IncentiveKindSales || kind == models.IncentiveKindReturn {
				payout(n.ID).TeamBase += base
			}
			res.Lines = append(res.Lines, models.IncentiveLine{CompanyID: ctx.companyID, SalesRepID: n.ID, SourceRepID: seller, SaleID: saleID, RefNo: ref, Customer: cust,
				Kind: k, Level: n.Level, Date: date, Base: base, Rate: rate, Amount: round2(base * rate / 100), Note: note})
		}
	}
	for _, it := range list {
		kind := models.IncentiveKindSales
		if it.ev.Kind == "RETUR" {
			kind = models.IncentiveKindReturn
		}
		addChain(kind, it.ev.SaleID, it.ev.RefNo, it.ev.Customer, it.seller, it.ev.Date, it.ev.Base, "")
	}

	// Potongan tagihan belum dibayar > N bulan, dan pengembaliannya saat lunas
	if ctx.scheme.OverdueEnabled {
		var prior []priorOverdue
		ctx.db.Raw(`SELECT l.sale_id, l.sales_rep_id, l.kind, l.amount, l.base, l.rate, l.level, l.source_rep_id, l.period_id
			FROM incentive_lines l JOIN incentive_periods p ON p.id = l.period_id AND p.deleted_at IS NULL
			WHERE l.company_id = ? AND l.deleted_at IS NULL AND l.kind IN ('POTONGAN', 'PENGEMBALIAN') AND l.period_id <> ? AND p.period < ?`,
			ctx.companyID, excludePeriodID, ctx.start.Format("2006-01")).Scan(&prior)
		// saldo potongan per faktur (potongan − pengembalian yang sudah dilakukan)
		open := map[uuid.UUID][]priorOverdue{}
		netCount := map[uuid.UUID]int{}
		for _, p := range prior {
			if p.Kind == models.IncentiveKindOverdue {
				open[p.SaleID] = append(open[p.SaleID], p)
				netCount[p.SaleID]++
			} else {
				netCount[p.SaleID]--
			}
		}
		// Faktur yang potongannya masih berjalan → kembalikan bila sudah lunas
		var refundIDs []uuid.UUID
		for id, n := range netCount {
			if n > 0 {
				refundIDs = append(refundIDs, id)
			}
		}
		sales := ctx.loadSales(refundIDs)
		for _, id := range refundIDs {
			s, ok := sales[id]
			if !ok || (s.Remaining > 0.5 && !strings.EqualFold(s.Status, "CANCELLED")) {
				continue
			}
			sid := id
			for _, p := range open[id] {
				res.Lines = append(res.Lines, models.IncentiveLine{CompanyID: ctx.companyID, SalesRepID: p.SalesRepID, SourceRepID: p.SourceRep, SaleID: &sid,
					RefNo: s.InvoiceNo, Customer: s.CustomerName, Kind: models.IncentiveKindRefund, Level: p.Level, Date: ctx.end.Add(-time.Second),
					Base: -p.Base, Rate: p.Rate, Amount: -p.Amount, Note: "Faktur sudah lunas, potongan dikembalikan"})
			}
		}
		// Potongan baru
		cutoff := ctx.end.AddDate(0, -ctx.scheme.OverdueMonths, 0)
		var overdue []incSale
		ctx.db.Raw(`SELECT s.id, s.invoice_no, s.date, s.due_date, s.customer_id, COALESCE(c.name, '') AS customer_name, s.sales_rep_id,
				s.total_amount, s.tax_amount, s.shipping_fee, s.paid_amount, s.remaining_amount AS remaining, s.status, s.payment_status AS pay_status
			FROM sales s LEFT JOIN customers c ON c.id = s.customer_id
			WHERE s.company_id = ? AND s.deleted_at IS NULL AND UPPER(COALESCE(s.status, '')) NOT IN `+salesStatusExcluded+`
				AND s.remaining_amount > 0.5 AND s.date < ?`, ctx.companyID, cutoff).Scan(&overdue)
		for _, s := range overdue {
			if netCount[s.ID] > 0 {
				continue // sudah dipotong dan belum lunas
			}
			seller := ctx.sellerOf(s.SalesRepID, s.CustomerID)
			if seller == nil {
				continue
			}
			sid := s.ID
			months := int(ctx.end.Sub(s.Date).Hours() / 24 / 30)
			addChain(models.IncentiveKindOverdue, &sid, s.InvoiceNo, s.CustomerName, *seller, ctx.end.Add(-time.Second),
				-round2(s.Remaining*s.goodsRatio()), fmt.Sprintf("Belum lunas ±%d bulan (faktur %s)", months, s.Date.Format("02/01/2006")))
		}
	}

	// Saldo minus periode sebelumnya (insentif minus tidak dibayar, dipotong dari periode berikutnya)
	var carries []struct {
		SalesRepID  uuid.UUID
		TotalAmount float64
		Period      string
	}
	ctx.db.Raw(`SELECT DISTINCT ON (x.sales_rep_id) x.sales_rep_id, x.total_amount, p.period
		FROM incentive_payouts x JOIN incentive_periods p ON p.id = x.period_id AND p.deleted_at IS NULL
		WHERE p.company_id = ? AND p.status <> ? AND p.period < ? AND p.id <> ? AND x.deleted_at IS NULL
		ORDER BY x.sales_rep_id, p.period DESC`, ctx.companyID, models.IncentiveDraft, ctx.start.Format("2006-01"), excludePeriodID).Scan(&carries)
	for _, cr := range carries {
		if cr.TotalAmount >= -0.005 || ctx.reps[cr.SalesRepID] == nil {
			continue
		}
		payout(cr.SalesRepID)
		res.Lines = append(res.Lines, models.IncentiveLine{CompanyID: ctx.companyID, SalesRepID: cr.SalesRepID, SourceRepID: cr.SalesRepID, RefNo: "Periode " + cr.Period,
			Kind: models.IncentiveKindCarry, Level: normSalesLevel(ctx.reps[cr.SalesRepID].Level), Date: ctx.start, Amount: round2(cr.TotalAmount),
			Note: "Saldo minus periode " + cr.Period + " (tidak dibayar) dipotong di periode ini"})
	}

	// Tarif & % pencapaian juga untuk penerima yang hanya mendapat override / potongan / saldo
	for id := range res.Payouts {
		rateOf(id)
	}

	// Rekap per penerima
	for _, l := range res.Lines {
		p := payout(l.SalesRepID)
		switch l.Kind {
		case models.IncentiveKindSales:
			p.SalesAmount += l.Amount
		case models.IncentiveKindOverride:
			p.OverrideAmount += l.Amount
		case models.IncentiveKindReturn:
			p.ReturnAmount += l.Amount
		case models.IncentiveKindOverdue:
			p.OverdueAmount += l.Amount
		case models.IncentiveKindRefund:
			p.RefundAmount += l.Amount
		case models.IncentiveKindCarry:
			p.CarryAmount += l.Amount
		}
	}
	for _, p := range res.Payouts {
		p.PersonalBase, p.TeamBase = round2(p.PersonalBase), round2(p.TeamBase)
		p.SalesAmount, p.OverrideAmount, p.ReturnAmount = round2(p.SalesAmount), round2(p.OverrideAmount), round2(p.ReturnAmount)
		p.OverdueAmount, p.RefundAmount, p.CarryAmount = round2(p.OverdueAmount), round2(p.RefundAmount), round2(p.CarryAmount)
		p.TotalAmount = round2(p.SalesAmount + p.OverrideAmount + p.ReturnAmount + p.OverdueAmount + p.RefundAmount + p.CarryAmount)
	}
	return res
}

func schemeSnapshot(s models.IncentiveScheme) string {
	b, _ := json.Marshal(s)
	return string(b)
}
