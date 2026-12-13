package handlers

import (
	"encoding/json"
	"testing"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
)

// Pindah dari satu atasan ke atasan lain harus terdeteksi (JSON tidak boleh menimpa atasan lama).
func TestSalesRepParentChangeDetected(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	old := models.SalesRepresentative{ParentID: &a}
	in := salesRepInput{SalesRepresentative: old}
	in.ParentID = copyUUID(old.ParentID)
	if err := json.Unmarshal([]byte(`{"parent_id":"`+b.String()+`"}`), &in); err != nil {
		t.Fatal(err)
	}
	if sameUUID(old.ParentID, in.ParentID) || *old.ParentID != a {
		t.Error("perubahan atasan tidak terdeteksi")
	}
}

func TestChainFollowsHistory(t *testing.T) {
	day := func(s string) time.Time { v, _ := time.ParseInLocation("2006-01-02", s, time.Local); return v }
	spv1, spv2, s := uuid.New(), uuid.New(), uuid.New()
	rep := func(id uuid.UUID, level string) *incRep {
		return &incRep{SalesRepresentative: models.SalesRepresentative{BaseModel: models.BaseModel{ID: id}, Level: level}}
	}
	r := rep(s, models.SalesLevelSales)
	r.ParentID = &spv2
	r.hist = []models.SalesRepHistory{{ParentID: &spv1, Level: "SALES", ValidFrom: day("2000-01-01")}, {ParentID: &spv2, Level: "SALES", ValidFrom: day("2026-03-01")}}
	ctx := &incCtx{reps: map[uuid.UUID]*incRep{s: r, spv1: rep(spv1, "SPV"), spv2: rep(spv2, "SPV")}}
	for period, want := range map[string]uuid.UUID{"2026-02": spv1, "2026-03": spv2} {
		ctx.start, ctx.end, _ = parsePeriod(period)
		if c := ctx.chainOf(s); len(c) != 2 || c[1].ID != want {
			t.Errorf("%s: atasan salah %v", period, c)
		}
	}
}

// ---------- Aturan komisi ----------

const jt = 1_000_000.0

// tim: 1 Manager → 1 SPV → n sales, dengan target masing-masing.
func incTestCtx(targets ...float64) (*incCtx, uuid.UUID, uuid.UUID, []uuid.UUID) {
	mgr, spv := uuid.New(), uuid.New()
	ctx := &incCtx{companyID: uuid.New(), reps: map[uuid.UUID]*incRep{}, customers: map[uuid.UUID]incCustomer{}, terrSales: map[uuid.UUID]*uuid.UUID{}, targets: map[uuid.UUID]models.SalesTarget{},
		scheme: models.IncentiveScheme{SalesRate: 2, Tiers: defaultIncentiveTiers, SpvTiers: teamTiers(1, bonusSpv), ManagerTiers: teamTiers(0.5, bonusManager),
			OutletBonus: defaultOutletBonus, OutletTarget: 3, OutletSpvRate: 50000, OutletManagerRate: 25000}}
	ctx.start, ctx.end, _ = parsePeriod("2026-11")
	put := func(id uuid.UUID, name, level string, parent *uuid.UUID, target float64) {
		ctx.reps[id] = &incRep{SalesRepresentative: models.SalesRepresentative{BaseModel: models.BaseModel{ID: id}, Name: name, Level: level, ParentID: parent, MonthlyTarget: target, IsActive: true}}
	}
	put(mgr, "KACAB", "MANAGER", nil, 0)
	put(spv, "SPV", "SPV", &mgr, 0)
	ids := []uuid.UUID{}
	for _, t := range targets {
		id := uuid.New()
		put(id, "SALES", "SALES", &spv, t)
		ids = append(ids, id)
	}
	return ctx, mgr, spv, ids
}

func lunas(rep uuid.UUID, base float64) incEvent {
	return incEvent{Kind: "LUNAS", RepID: &rep, Base: base, Date: time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)}
}

// Batas tingkat memakai "lebih dari": tepat 80% dan tepat 100% masih di tingkat bawahnya.
func TestTierBoundaries(t *testing.T) {
	const target = 580 * jt
	for _, c := range []struct{ omzet, rate, bonus float64 }{
		{0, 0, 0}, {348 * jt, 0, 0}, {348*jt + 1, 1, 0}, {450450450, 1, 0}, {464 * jt, 1, 0}, {464*jt + 1, 2, 0.1},
		{493 * jt, 2, 0.1}, {493*jt + 1, 2, 0.2}, {580 * jt, 2, 0.2}, {580*jt + 1, 2.5, 0.35}, {900 * jt, 3, 0.35},
	} {
		if r, b := tierRate(defaultIncentiveTiers, target, c.omzet); r != c.rate || b != c.bonus {
			t.Errorf("omzet %.0f: dapat %v + %v, seharusnya %v + %v", c.omzet, r, b, c.rate, c.bonus)
		}
	}
}

func TestUpgradeSalesTiersKeepsRates(t *testing.T) {
	got := upgradeSalesTiers([]models.IncentiveTier{{MinPct: 0, Rate: 1}, {MinPct: 80, Rate: 2}, {MinPct: 100, Rate: 2.5}, {MinPct: 120, Rate: 3}})
	if a, b := tiersJSON(got), tiersJSON(defaultIncentiveTiers); a != b {
		t.Errorf("%s\n%s", a, b)
	}
}

// Contoh PRD: Windi 500 jt termasuk PPN 11% = 450,45 jt dari target 580 jt → 77,7%, belum dapat bonus omzet.
func TestWindiNetOfTax(t *testing.T) {
	ctx, _, _, s := incTestCtx(580 * jt)
	p := ctx.calculate([]incEvent{lunas(s[0], round2(500*jt/1.11))}, nil, nil, nil).Payouts[s[0]]
	if p.AchievementPct != 77.66 || p.SalesRate != 1 || p.BonusAmount != 0 || p.SalesAmount != 4504504.5 {
		t.Errorf("%+v", p)
	}
}

// Contoh PRD: 5 sales @580 jt, tim tepat 2,9 M dari 2,9 M → bonus SPV 0,1%, Kacab 0,05%.
func TestTeamExactly100(t *testing.T) {
	ctx, mgr, spv, s := incTestCtx(580*jt, 580*jt, 580*jt, 580*jt, 580*jt)
	evs := []incEvent{}
	for _, id := range s {
		evs = append(evs, lunas(id, 580*jt))
	}
	res := ctx.calculate(evs, nil, nil, nil)
	if p := res.Payouts[spv]; p.TeamTarget != 2900*jt || p.TeamBase != 2900*jt || p.TeamPct != 100 || p.TeamBonusRate != 0.1 || p.BonusAmount != 2.9*jt || p.OverrideAmount != 29*jt {
		t.Errorf("SPV %+v", p)
	}
	if p := res.Payouts[mgr]; p.TeamTarget != 2900*jt || p.TeamBonusRate != 0.05 || p.BonusAmount != 1.45*jt {
		t.Errorf("Manager %+v", p)
	}
}

// Outlet baru: 4 outlet = Rp 500.000; SPV & Manager per outlet, hanya dari bawahan.
func TestNewOutletBonus(t *testing.T) {
	ctx, mgr, spv, s := incTestCtx(580*jt, 580*jt)
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local)
	out := []incOutlet{{RepID: &s[0], PaidDate: day}, {RepID: &s[0], PaidDate: day}, {RepID: &s[0], PaidDate: day}, {RepID: &s[0], PaidDate: day}, {RepID: &s[1], PaidDate: day}, {RepID: &spv, PaidDate: day}}
	res := ctx.calculate(nil, out, nil, nil)
	for id, want := range map[uuid.UUID]float64{s[0]: 500000, s[1]: 0, spv: 5 * 50000, mgr: 6 * 25000} {
		if p := res.Payouts[id]; p.OutletAmount != want || p.TotalAmount != want {
			t.Errorf("%s: outlet %v, seharusnya %v", ctx.reps[id].Name, p.OutletAmount, want)
		}
	}
}

// Retur mengurangi omzet & insentif; penggantian faktur dipotong; minus bulan lalu ikut.
func TestReturnDeductionCarry(t *testing.T) {
	ctx, _, spv, s := incTestCtx(100 * jt)
	ret := lunas(s[0], -10*jt)
	ret.Kind = "RETUR"
	res := ctx.calculate([]incEvent{lunas(s[0], 100*jt), ret}, nil,
		[]models.IncentiveDeduction{{SalesRepID: s[0], SaleID: uuid.New(), Amount: 500000}, {SalesRepID: s[0], SaleID: uuid.New(), Amount: -200000}}, []incCarry{{SalesRepID: s[0], TotalAmount: -100000, Period: "2026-10"}})
	p := res.Payouts[s[0]]
	// 90% → 2% + 0,2% atas 90 jt = 1.980.000; − 500.000 + 200.000 − 100.000
	if p.PersonalBase != 90*jt || p.SalesRate != 2 || p.SalesBonusRate != 0.2 || p.OverdueAmount != -500000 || p.RefundAmount != 200000 || p.TotalAmount != 1580000 {
		t.Errorf("%+v", p)
	}
	sum := 0.0
	for _, l := range res.Lines {
		if l.SalesRepID == s[0] {
			sum += l.Amount
		}
	}
	if round2(sum) != p.TotalAmount || res.Payouts[spv].TeamBase != 90*jt {
		t.Errorf("rincian %v tidak sama dengan total %v", sum, p.TotalAmount)
	}
}

// Sales tanpa target: insentif omzet 0 dan diberi peringatan. SPV yang menjual sendiri tetap dapat tarif sales.
func TestNoTargetAndSpvOwnSales(t *testing.T) {
	ctx, _, spv, s := incTestCtx(0)
	res := ctx.calculate([]incEvent{lunas(s[0], 10*jt), lunas(spv, 5*jt)}, nil, nil, nil)
	if res.Payouts[s[0]].TotalAmount != 0 || res.Payouts[spv].SalesAmount != 100000 || len(res.NoTarget) != 3 {
		t.Errorf("%+v %+v %v", res.Payouts[s[0]], res.Payouts[spv], res.NoTarget)
	}
	ctx.targets[s[0]] = models.SalesTarget{TargetOmzet: 5 * jt, TargetOutlet: 2} // target khusus bulan ini
	if p := ctx.calculate([]incEvent{lunas(s[0], 10*jt)}, nil, nil, nil).Payouts[s[0]]; p.AchievementPct != 200 || p.OutletTarget != 2 {
		t.Errorf("%+v", p)
	}
}
