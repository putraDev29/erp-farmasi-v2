package handlers

// Mesin hitung insentif sales multi level.
//
// Omzet = nilai barang (total − PPN − ongkir) dari faktur yang sudah LUNAS, seluruhnya masuk di bulan lunasnya
// (bukan bulan faktur; faktur yang dicicil menunggu cicilan terakhir). BG / cek dianggap dibayar saat cair.
// Retur mengurangi omzet di bulan retur, atau di bulan lunas bila fakturnya baru lunas setelah diretur.
//
//   Sales         : (insentif sistem + bonus omzet) × omzet sendiri, menurut pencapaian target pribadi
//   SPV / Manager : (insentif sistem + bonus omzet) × omzet tim, menurut pencapaian target tim (jumlah target bawahan)
//   Outlet baru   : sales menurut jumlahnya; SPV / Manager per outlet baru bawahannya
//   Faktur macet  : diganti sales lewat potongan yang dicatat Keuangan (incentive_deductions)
//
// Penjual = sales di faktur → sales pelanggan → satu-satunya sales di wilayah pelanggan.
// Atasan & level = yang berlaku di akhir bulan itu (riwayat struktur); bulan berjalan memakai struktur sekarang.

import (
	"encoding/json"
	"fmt"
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

// positionIn: atasan & level untuk ditampilkan pada periode ini. Bulan yang sudah lewat memakai posisi di akhir bulan itu.
func (ctx *incCtx) positionIn(r *incRep) (parent *uuid.UUID, level string) {
	if ctx.end.After(time.Now()) {
		return r.ParentID, normSalesLevel(r.Level)
	}
	return r.positionAt(ctx.end.Add(-time.Second))
}

type incEvent struct {
	Kind       string // LUNAS, RETUR
	SaleID     *uuid.UUID
	RefNo      string
	CustomerID uuid.UUID
	Customer   string
	RepID      *uuid.UUID // sales di dokumen
	Date       time.Time
	Base       float64 // nilai barang (negatif untuk retur)
	Note       string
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
	CreatorRepID *uuid.UUID // sales pembuat pesanan; hanya diisi openInvoices
}

type incCustomer struct {
	ID          uuid.UUID
	SalesRepID  *uuid.UUID
	TerritoryID *uuid.UUID
	Released    bool // dilepas otomatis: bebas, tidak kembali ke sales wilayah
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
	targets   map[uuid.UUID]models.SalesTarget // target khusus bulan ini
}

// targetOf: target omzet & outlet baru bulan ini (target bulanan → target tetap di Master Sales).
func (ctx *incCtx) targetOf(r *incRep) (omzet float64, outlet int) {
	if t, ok := ctx.targets[r.ID]; ok {
		return t.TargetOmzet, t.TargetOutlet
	}
	if normSalesLevel(r.Level) == models.SalesLevelSales {
		outlet = ctx.scheme.OutletTarget
	}
	return r.MonthlyTarget, outlet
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
		reps: map[uuid.UUID]*incRep{}, customers: map[uuid.UUID]incCustomer{}, terrSales: map[uuid.UUID]*uuid.UUID{},
		targets: map[uuid.UUID]models.SalesTarget{}}
	var targets []models.SalesTarget
	db.Where("company_id = ? AND period = ?", companyID, start.Format("2006-01")).Find(&targets)
	for _, t := range targets {
		ctx.targets[t.SalesRepID] = t
	}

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
	db.Raw("SELECT id, sales_rep_id, territory_id, sales_released_at IS NOT NULL AS released FROM customers WHERE company_id = ?", companyID).Scan(&custs)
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
		if c.TerritoryID != nil && !c.Released {
			return ctx.terrSales[*c.TerritoryID]
		}
	}
	return nil
}

// chainOf: penjual lalu atasan-atasannya pada periode ini, beserta level masing-masing. Satu struktur untuk sebulan penuh
// (pindah atasan di tengah bulan = sebulan itu ikut atasan baru), supaya omzet tim dan target tim memakai anggota yang sama.
type chainNode struct {
	ID    uuid.UUID
	Level string
}

func (ctx *incCtx) chainOf(seller uuid.UUID) []chainNode {
	out := []chainNode{}
	seen := map[uuid.UUID]bool{}
	for cur := &seller; cur != nil; {
		r := ctx.reps[*cur]
		if r == nil || seen[r.ID] {
			break
		}
		seen[r.ID] = true
		parent, level := ctx.positionIn(r)
		out = append(out, chainNode{ID: r.ID, Level: level})
		cur = parent
	}
	return out
}

const salesStatusExcluded = "('CANCELLED', 'DRAFT', 'VOID', 'BATAL')"

// payDateSQL: tanggal uang diterima (BG / cek = tanggal cair).
const payDateSQL = "(CASE WHEN UPPER(p.payment_method) ~ '(BG|CEK|GIRO|CHEQUE)' THEN COALESCE(p.cleared_date, p.date) ELSE p.date END)"

const returnCounted = "('DISETUJUI_ADMIN', 'BARANG_DITERIMA', 'SELESAI')"

// paidSalesSQL: faktur lunas beserta tanggal lunasnya (parameter: company_id).
// Tanggal lunas = pembayaran terakhir; bila pembayaran saja belum menutup total (sisanya diretur), tanggal retur ikut dihitung.
const paidSalesSQL = `SELECT s.id, s.invoice_no, s.customer_id, s.sales_rep_id, s.date AS sale_date,
		GREATEST(LEAST(s.total_amount - s.tax_amount - s.shipping_fee, s.total_amount), 0) AS goods,
		GREATEST(s.date, pd.pay_date, CASE WHEN s.paid_amount + COALESCE(pd.cut, 0) < s.total_amount - 0.5 THEN rt.ret_date END) AS paid_date
	FROM sales s
	LEFT JOIN LATERAL (SELECT MAX(` + payDateSQL + `) AS pay_date, SUM(d.discount + d.return_amount) AS cut,
			BOOL_OR(UPPER(p.payment_method) ~ '(BG|CEK|GIRO|CHEQUE)' AND NOT p.is_cleared) AS pending
		FROM customer_payment_details d JOIN customer_payments p ON p.id = d.customer_payment_id AND p.deleted_at IS NULL AND UPPER(COALESCE(p.check_status, '')) <> 'BATAL'
		WHERE d.sale_id = s.id AND d.deleted_at IS NULL) pd ON true
	LEFT JOIN LATERAL (SELECT MAX(r.date) AS ret_date FROM sales_returns r
		WHERE r.sale_id = s.id AND r.deleted_at IS NULL AND r.status IN ` + returnCounted + `) rt ON true
	WHERE s.company_id = ? AND s.deleted_at IS NULL AND NOT s.is_opening AND UPPER(COALESCE(s.status, '')) NOT IN ` + salesStatusExcluded + `
		AND s.total_amount > 0.5 AND s.remaining_amount <= 0.5 AND NOT COALESCE(pd.pending, false)`

// events: faktur yang lunas & retur di [from, to).
func (ctx *incCtx) events(from, to time.Time) []incEvent {
	evs := []incEvent{}
	var paid []struct {
		ID         uuid.UUID
		InvoiceNo  string
		CustomerID uuid.UUID
		Customer   string
		SalesRepID *uuid.UUID
		SaleDate   time.Time
		PaidDate   time.Time
		Goods      float64
	}
	ctx.db.Raw("SELECT l.*, COALESCE(c.name, '') AS customer FROM ("+paidSalesSQL+") l LEFT JOIN customers c ON c.id = l.customer_id WHERE l.paid_date >= ? AND l.paid_date < ?",
		ctx.companyID, from, to).Scan(&paid)
	for _, s := range paid {
		id, note := s.ID, ""
		if s.SaleDate.Before(from) {
			note = "Faktur " + s.SaleDate.Format("02/01/2006") + ", lunas " + s.PaidDate.Format("02/01/2006")
		}
		evs = append(evs, incEvent{Kind: "LUNAS", SaleID: &id, RefNo: s.InvoiceNo, CustomerID: s.CustomerID, Customer: s.Customer, RepID: s.SalesRepID,
			Date: s.PaidDate, Base: round2(s.Goods), Note: note})
	}
	// Retur: hanya dari faktur yang sudah lunas (yang belum lunas belum pernah menambah omzet), total maksimal nilai barang fakturnya
	var rets []struct {
		ReturnNo   string
		SaleID     *uuid.UUID
		CustomerID uuid.UUID
		Customer   string
		SalesRepID *uuid.UUID
		EffDate    time.Time
		Goods      float64
	}
	ctx.db.Raw(`WITH lunas AS (`+paidSalesSQL+`), ret AS (
			SELECT r.id, r.return_no, r.sale_id, r.customer_id, r.sales_rep_id, r.date,
				GREATEST(r.total_amount - COALESCE(r.other_cost, 0), 0) /
					(CASE WHEN UPPER(COALESCE(r.tax_type, 'NON')) <> 'NON' AND r.tax_percent > 0 THEN 1 + r.tax_percent / 100 ELSE 1 END) AS goods
			FROM sales_returns r WHERE r.company_id = ? AND r.deleted_at IS NULL AND r.status IN `+returnCounted+`
		), x AS (
			SELECT r.return_no, r.sale_id, r.customer_id, COALESCE(r.sales_rep_id, l.sales_rep_id) AS sales_rep_id, GREATEST(r.date, l.paid_date) AS eff_date,
				CASE WHEN l.id IS NULL THEN r.goods
					ELSE LEAST(r.goods, GREATEST(l.goods - COALESCE(SUM(r.goods) OVER (PARTITION BY r.sale_id ORDER BY r.date, r.id ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0), 0)) END AS goods
			FROM ret r LEFT JOIN lunas l ON l.id = r.sale_id WHERE r.sale_id IS NULL OR l.id IS NOT NULL
		)
		SELECT x.*, COALESCE(c.name, '') AS customer FROM x LEFT JOIN customers c ON c.id = x.customer_id WHERE x.eff_date >= ? AND x.eff_date < ?`,
		ctx.companyID, ctx.companyID, from, to).Scan(&rets)
	for _, r := range rets {
		if r.Goods <= 0.005 {
			continue
		}
		evs = append(evs, incEvent{Kind: "RETUR", SaleID: r.SaleID, RefNo: r.ReturnNo, CustomerID: r.CustomerID, Customer: r.Customer,
			RepID: r.SalesRepID, Date: r.EffDate, Base: -round2(r.Goods)})
	}
	return evs
}

// incOutlet: outlet baru yang faktur pertamanya lunas di periode ini.
type incOutlet struct {
	Customer  string
	InvoiceNo string
	RepID     *uuid.UUID
	ID        uuid.UUID `gorm:"column:customer_id"`
	PaidDate  time.Time
}

// newOutlets: faktur PERTAMA outlet lunas di periode ini, dan outletnya didaftarkan di bulan yang sama
// (boleh OutletWindow bulan sebelumnya). Pelanggan umum / kasir bukan outlet.
func (ctx *incCtx) newOutlets() []incOutlet {
	out := []incOutlet{}
	ctx.db.Raw(`SELECT DISTINCT ON (l.customer_id) l.customer_id, c.name AS customer, l.invoice_no, l.sales_rep_id AS rep_id, l.paid_date
		FROM (`+paidSalesSQL+`) l JOIN customers c ON c.id = l.customer_id AND c.deleted_at IS NULL
		WHERE c.created_at >= ? AND c.created_at < ? AND l.paid_date >= ? AND l.paid_date < ?
			AND UPPER(c.code) NOT IN ('KASIR', 'CASH', 'CUST-CASH', 'UMUM') AND c.name !~* '^(kasir|cash|umum|pelanggan (tunai|umum))'
			AND NOT EXISTS (SELECT 1 FROM sales e WHERE e.customer_id = l.customer_id AND e.deleted_at IS NULL AND e.total_amount > 0.5 AND e.id <> l.id
				AND UPPER(COALESCE(e.status, '')) NOT IN `+salesStatusExcluded+` AND (e.date, e.created_at) < (SELECT f.date, f.created_at FROM sales f WHERE f.id = l.id))
		ORDER BY l.customer_id, l.paid_date`,
		ctx.companyID, ctx.start.AddDate(0, -ctx.scheme.OutletWindow, 0), ctx.end, ctx.start, ctx.end).Scan(&out)
	return out
}

// incResult: hasil hitung satu periode (belum disimpan).
type incResult struct {
	Lines        []models.IncentiveLine
	Payouts      map[uuid.UUID]*models.IncentivePayout
	Outlets      map[uuid.UUID][]string // nama outlet baru per sales
	Unassigned   float64                // omzet tanpa sales
	UnassignedNo int
	NoTarget     []string // sales yang punya omzet tetapi targetnya belum diisi: tidak dapat insentif
}

// repRate: insentif sistem & bonus (%) untuk omzet base terhadap target.
// Tarif khusus orang itu menggantikan insentif sistem saja; bonus omzet tetap menurut tingkat.
func repRate(tiers []models.IncentiveTier, target, base float64, custom *float64) (rate, bonus, pct float64) {
	if target > 0 {
		pct = round2(base / target * 100)
	}
	rate, bonus = tierRate(tiers, target, base)
	if custom != nil {
		rate = *custom
	}
	return
}

func (ctx *incCtx) levelTiers(level string) []models.IncentiveTier {
	switch level {
	case models.SalesLevelManager:
		return ctx.scheme.ManagerTiers
	case models.SalesLevelSPV:
		return ctx.scheme.SpvTiers
	}
	return ctx.scheme.Tiers
}

// subordinates: bawahan (semua tingkat) tiap orang menurut struktur periode ini.
func (ctx *incCtx) subordinates() map[uuid.UUID][]uuid.UUID {
	out := map[uuid.UUID][]uuid.UUID{}
	for id, r := range ctx.reps {
		if r.DeletedAt.Valid {
			continue
		}
		seen := map[uuid.UUID]bool{id: true}
		for parent, _ := ctx.positionIn(r); parent != nil && ctx.reps[*parent] != nil && !seen[*parent]; parent, _ = ctx.positionIn(ctx.reps[*parent]) {
			seen[*parent] = true
			out[*parent] = append(out[*parent], id)
		}
	}
	return out
}

// compute: hitung insentif periode. excludePeriodID = periode yang sedang dihitung ulang (barisnya diganti).
func (ctx *incCtx) compute(excludePeriodID uuid.UUID) incResult {
	var ded []models.IncentiveDeduction
	ctx.db.Where("company_id = ? AND period = ? AND cancelled_at IS NULL", ctx.companyID, ctx.start.Format("2006-01")).Order("created_at").Find(&ded)
	// Saldo minus periode sebelumnya (insentif minus tidak dibayar, dipotong dari periode berikutnya)
	var carries []incCarry
	ctx.db.Raw(`SELECT DISTINCT ON (x.sales_rep_id) x.sales_rep_id, x.total_amount, p.period
		FROM incentive_payouts x JOIN incentive_periods p ON p.id = x.period_id AND p.deleted_at IS NULL
		WHERE p.company_id = ? AND p.status <> ? AND p.period < ? AND p.id <> ? AND x.deleted_at IS NULL
		ORDER BY x.sales_rep_id, p.period DESC`, ctx.companyID, models.IncentiveDraft, ctx.start.Format("2006-01"), excludePeriodID).Scan(&carries)
	return ctx.calculate(ctx.events(ctx.start, ctx.end), ctx.newOutlets(), ded, carries)
}

type incCarry struct {
	SalesRepID  uuid.UUID
	TotalAmount float64
	Period      string
}

// calculate: rumusnya saja, tanpa membaca database.
func (ctx *incCtx) calculate(evs []incEvent, outlets []incOutlet, ded []models.IncentiveDeduction, carries []incCarry) incResult {
	res := incResult{Payouts: map[uuid.UUID]*models.IncentivePayout{}, Outlets: map[uuid.UUID][]string{}}
	payout := func(id uuid.UUID) *models.IncentivePayout {
		p := res.Payouts[id]
		if p == nil {
			r := ctx.reps[id]
			_, level := ctx.positionIn(r)
			omzet, outlet := ctx.targetOf(r)
			p = &models.IncentivePayout{CompanyID: ctx.companyID, SalesRepID: id, Level: level, Target: omzet, OutletTarget: outlet}
			res.Payouts[id] = p
		}
		return p
	}
	add := func(l models.IncentiveLine) {
		l.CompanyID = ctx.companyID
		res.Lines = append(res.Lines, l)
	}
	for id, r := range ctx.reps {
		if r.IsActive && !r.DeletedAt.Valid {
			payout(id)
		}
	}

	// 1) Omzet pribadi & omzet tim
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].Date.Before(evs[j].Date) })
	type resolved struct {
		ev    incEvent
		chain []chainNode
	}
	var list []resolved
	for _, e := range evs {
		s := ctx.sellerOf(e.RepID, e.CustomerID)
		if s == nil {
			res.Unassigned += e.Base
			res.UnassignedNo++
			continue
		}
		it := resolved{e, ctx.chainOf(*s)}
		payout(*s).PersonalBase += e.Base
		for _, n := range it.chain {
			if n.Level != models.SalesLevelSales {
				payout(n.ID).TeamBase += e.Base
			}
		}
		list = append(list, it)
	}

	// 2) Outlet baru
	for _, o := range outlets {
		s := ctx.sellerOf(o.RepID, o.ID)
		if s == nil {
			continue
		}
		payout(*s).OutletCount++
		res.Outlets[*s] = append(res.Outlets[*s], o.Customer)
		for i, n := range ctx.chainOf(*s) {
			if i > 0 && n.Level != models.SalesLevelSales {
				payout(n.ID).TeamOutletCount++
			}
		}
	}

	// 3) Target tim = jumlah target bawahan (+ target pribadinya sendiri bila ada)
	for id, kids := range ctx.subordinates() {
		p := payout(id)
		if p.Level == models.SalesLevelSales {
			continue
		}
		p.TeamTarget = p.Target
		for _, k := range kids {
			r := ctx.reps[k]
			_, explicit := ctx.targets[k]
			if kp := res.Payouts[k]; r.IsActive || explicit || (kp != nil && kp.PersonalBase != 0) { // yang sudah resign hanya dihitung bila masih ada omzetnya
				t, _ := ctx.targetOf(r)
				p.TeamTarget += t
			}
		}
	}

	// 4) Tarif tiap orang
	for id, p := range res.Payouts {
		r := ctx.reps[id]
		var own, team *float64
		if r.CustomRate {
			own, team = &r.CommissionRate, &r.OverrideRate
		}
		p.PersonalBase, p.TeamBase = round2(p.PersonalBase), round2(p.TeamBase)
		p.SalesRate, p.SalesBonusRate, p.AchievementPct = repRate(ctx.scheme.Tiers, p.Target, p.PersonalBase, own)
		if p.Level != models.SalesLevelSales {
			if p.Target <= 0 && own == nil { // SPV / Manager yang menjual sendiri tanpa target pribadi
				p.SalesRate = ctx.scheme.SalesRate
			}
			p.TeamRate, p.TeamBonusRate, p.TeamPct = repRate(ctx.levelTiers(p.Level), p.TeamTarget, p.TeamBase, team)
			if p.TeamTarget <= 0 && p.TeamBase > 0 && team == nil {
				res.NoTarget = append(res.NoTarget, r.Name+" (tim)")
			}
		} else if p.Target <= 0 && p.PersonalBase > 0 && own == nil {
			res.NoTarget = append(res.NoTarget, r.Name)
		}
	}
	sort.Strings(res.NoTarget)

	// 5) Rincian per faktur / retur
	for _, it := range list {
		seller := it.chain[0].ID
		for i, n := range it.chain {
			p := payout(n.ID)
			line := models.IncentiveLine{SalesRepID: n.ID, SourceRepID: seller, SaleID: it.ev.SaleID, RefNo: it.ev.RefNo, Customer: it.ev.Customer, Date: it.ev.Date, Base: it.ev.Base, Note: it.ev.Note}
			push := func(kind, level string, rate, bonus float64) {
				if it.ev.Kind == "RETUR" {
					kind = models.IncentiveKindReturn
				}
				l := line
				l.Kind, l.Level, l.Rate, l.BonusRate, l.Amount = kind, level, rate, bonus, round2(it.ev.Base*(rate+bonus)/100)
				add(l)
			}
			if i == 0 { // faktur tetap tampil walau tarifnya 0, supaya jelas sudah ikut menambah omzet
				push(models.IncentiveKindSales, models.SalesLevelSales, p.SalesRate, p.SalesBonusRate)
			}
			if n.Level != models.SalesLevelSales && p.TeamRate+p.TeamBonusRate != 0 {
				push(models.IncentiveKindOverride, n.Level, p.TeamRate, p.TeamBonusRate)
			}
		}
	}

	// 6) Bonus outlet baru
	last := ctx.end.Add(-time.Second)
	for id, p := range res.Payouts {
		if p.OutletCount > 0 {
			if amt := outletBonus(ctx.scheme, p.OutletCount); amt > 0 {
				add(models.IncentiveLine{SalesRepID: id, SourceRepID: id, RefNo: fmt.Sprintf("%d outlet baru", p.OutletCount), Kind: models.IncentiveKindOutlet,
					Level: models.SalesLevelSales, Date: last, Amount: amt, Note: clip(strings.Join(res.Outlets[id], ", "), 200)})
			}
		}
		perOutlet := 0.0
		switch p.Level {
		case models.SalesLevelSPV:
			perOutlet = ctx.scheme.OutletSpvRate
		case models.SalesLevelManager:
			perOutlet = ctx.scheme.OutletManagerRate
		}
		if amt := round2(perOutlet * float64(p.TeamOutletCount)); amt > 0 {
			add(models.IncentiveLine{SalesRepID: id, SourceRepID: id, RefNo: fmt.Sprintf("%d outlet baru tim", p.TeamOutletCount), Kind: models.IncentiveKindOutlet,
				Level: p.Level, Date: last, Amount: amt, Note: formatRp(perOutlet) + " per outlet baru bawahan"})
		}
	}

	// 7) Penggantian faktur macet & saldo minus
	for _, d := range ded {
		if ctx.reps[d.SalesRepID] == nil {
			continue
		}
		saleID, kind, note := d.SaleID, models.IncentiveKindOverdue, "Sales mengganti faktur yang belum lunas"
		if d.Amount < 0 {
			kind, note = models.IncentiveKindRefund, "Penggantian faktur dikembalikan"
		}
		if d.Note != "" {
			note += ": " + d.Note
		}
		add(models.IncentiveLine{SalesRepID: d.SalesRepID, SourceRepID: d.SalesRepID, SaleID: &saleID, RefNo: d.InvoiceNo, Customer: d.Customer,
			Kind: kind, Level: payout(d.SalesRepID).Level, Date: d.CreatedAt, Amount: -round2(d.Amount), Note: clip(note, 200)})
	}
	for _, cr := range carries {
		if cr.TotalAmount >= -0.005 || ctx.reps[cr.SalesRepID] == nil {
			continue
		}
		add(models.IncentiveLine{SalesRepID: cr.SalesRepID, SourceRepID: cr.SalesRepID, RefNo: "Periode " + cr.Period,
			Kind: models.IncentiveKindCarry, Level: payout(cr.SalesRepID).Level, Date: ctx.start, Amount: round2(cr.TotalAmount),
			Note: "Saldo minus periode " + cr.Period + " (tidak dibayar) dipotong di periode ini"})
	}

	// 8) Rekap per penerima
	for _, l := range res.Lines {
		p := payout(l.SalesRepID)
		system := round2(l.Base * l.Rate / 100)
		switch l.Kind {
		case models.IncentiveKindSales:
			p.SalesAmount += system
			p.BonusAmount += l.Amount - system
		case models.IncentiveKindOverride:
			p.OverrideAmount += system
			p.BonusAmount += l.Amount - system
		case models.IncentiveKindReturn:
			p.ReturnAmount += l.Amount
		case models.IncentiveKindOutlet:
			p.OutletAmount += l.Amount
		case models.IncentiveKindOverdue:
			p.OverdueAmount += l.Amount
		case models.IncentiveKindRefund:
			p.RefundAmount += l.Amount
		case models.IncentiveKindCarry:
			p.CarryAmount += l.Amount
		}
	}
	for _, p := range res.Payouts {
		p.SalesAmount, p.OverrideAmount, p.BonusAmount, p.ReturnAmount = round2(p.SalesAmount), round2(p.OverrideAmount), round2(p.BonusAmount), round2(p.ReturnAmount)
		p.OutletAmount, p.OverdueAmount, p.RefundAmount, p.CarryAmount = round2(p.OutletAmount), round2(p.OverdueAmount), round2(p.RefundAmount), round2(p.CarryAmount)
		p.TotalAmount = round2(p.SalesAmount + p.OverrideAmount + p.BonusAmount + p.ReturnAmount + p.OutletAmount + p.OverdueAmount + p.RefundAmount + p.CarryAmount)
	}
	return res
}

// outletBonus: bonus sales untuk n outlet baru.
func outletBonus(s models.IncentiveScheme, n int) (amt float64) {
	for _, b := range s.OutletBonus {
		if n >= b.Count {
			amt = b.Amount
		}
	}
	return
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-3]) + "..."
	}
	return s
}

func schemeSnapshot(s models.IncentiveScheme) string {
	b, _ := json.Marshal(s)
	return string(b)
}
