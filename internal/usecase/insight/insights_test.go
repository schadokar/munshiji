package insight

import (
	"context"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/loan"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

const (
	A, B = models.ID("A"), models.ID("B")
	inr  = models.Currency("INR")
)

func rs(rupees int64) int64 { return rupees * 100 }

// fakes answer per profile; the Scope picks which profiles are summed.
type fakes struct {
	picks    map[models.ID][]models.ID
	commits  map[models.ID][]models.Commitment
	loans    map[models.ID][]loan.ListRow
	emi      map[models.ID]int64 // by loan account
	income   map[models.ID]map[string]int64
	saved    map[models.ID]map[string]int64
	cashLeft map[models.ID]map[string]int64 // optional: counts as saved too (D-139)
	net      map[models.ID]map[string]report.NetWorthPoint
	balance  map[models.ID]int64 // by account
	usd      map[models.ID]bool  // accounts in USD, at ₹80
	a        models.Assumptions
}

func (f *fakes) Assumptions(context.Context) (models.Assumptions, error)  { return f.a, nil }
func (f *fakes) SetAssumptions(context.Context, models.Assumptions) error { return nil }
func (f *fakes) ReplaceEmergencyAccounts(context.Context, models.Scope, []models.ID) error {
	return nil
}
func (f *fakes) EmergencyAccounts(_ context.Context, sc models.Scope) (out []models.ID, _ error) {
	for _, p := range sc.IDs() {
		out = append(out, f.picks[p]...)
	}
	return
}
func (f *fakes) List(_ context.Context, sc models.Scope, _ string) (out []models.Commitment, _ error) {
	for _, p := range sc.IDs() {
		out = append(out, f.commits[p]...)
	}
	return
}
func (f *fakes) ListAccounts(context.Context, models.Scope, bool) (out []models.AccountRow, _ error) {
	for id := range f.usd {
		out = append(out, models.AccountRow{Account: models.Account{ID: id, Currency: "USD"}})
	}
	return
}
func (f *fakes) ListLoans(_ context.Context, sc models.Scope) (out []loan.ListRow, _ error) {
	for _, p := range sc.IDs() {
		out = append(out, f.loans[p]...)
	}
	return
}
func (f *fakes) GetLoan(_ context.Context, id models.ID) (loan.Detail, error) {
	return loan.Detail{Loan: models.Loan{EMI: f.emi[id]}}, nil
}
func (f *fakes) MonthlySummary(_ context.Context, sc models.Scope, from, to string) (report.Summary, error) {
	var s report.Summary
	for t, _ := time.Parse("2006-01", from); t.Format("2006-01") <= to; t = t.AddDate(0, 1, 0) {
		m := report.Month{Month: t.Format("2006-01")}
		for _, p := range sc.IDs() {
			if inc, ok := f.income[p][m.Month]; ok {
				m.Checkins++
				m.Income.Minor += inc
				m.MoneyIn.Minor += inc
				m.Invested.Minor += f.saved[p][m.Month]
				m.CashLeft.Minor += f.cashLeft[p][m.Month]
			}
		}
		s.Months = append(s.Months, m)
	}
	return s, nil
}
func (f *fakes) NetWorthSeries(_ context.Context, sc models.Scope, end string, months int) (out []report.NetWorthPoint, _ error) {
	e, _ := time.Parse("2006-01", end)
	last := map[models.ID]report.NetWorthPoint{} // like the real series, a month without a check-in carries the last one forward
	for i := range months {
		m := e.AddDate(0, i-(months-1), 0).Format("2006-01")
		pt := report.NetWorthPoint{Month: m}
		for _, p := range sc.IDs() {
			if v, ok := f.net[p][m]; ok {
				last[p] = v
			}
			pt.Assets += last[p].Assets
			pt.Liabilities += last[p].Liabilities
		}
		out = append(out, pt)
	}
	return
}
func (f *fakes) AccountValues(_ context.Context, sc models.Scope) (report.AccountValues, error) {
	av := report.AccountValues{ByAccount: map[models.ID]report.AccountValue{}, AsOf: map[models.ID]string{}}
	for _, p := range sc.IDs() { // latest check-in: the last month with a net worth point
		for m := range f.net[p] {
			av.AsOf[p] = max(av.AsOf[p], m+"-15")
		}
	}
	for id, v := range f.balance {
		av.ByAccount[id] = report.AccountValue{Value: v, HasValue: true}
	}
	for id := range f.usd {
		av.ByAccount[id] = report.AccountValue{RateMicros: 80_000_000}
	}
	return av, nil
}
func (f *fakes) Pack() models.Pack { return models.Pack{BaseCurrency: inr} }
func (f *fakes) Now() time.Time    { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) }

// setup is the T-79 data for profile A.
func setup() *fakes {
	f := &fakes{
		a:       models.Assumptions{EmergencyMonthsMin: 6, EmergencyMonthsIdeal: 12, EMIIncomeMaxBP: 3000, SavingsRateMinBP: 2000, DebtAssetsMaxBP: 4000},
		picks:   map[models.ID][]models.ID{A: {"fd"}},
		balance: map[models.ID]int64{"fd": rs(306000)},
		commits: map[models.ID][]models.Commitment{A: {
			{Amount: rs(20000), Payment: "fixed", Frequency: "monthly", Type: "bills", Active: true},
			{Amount: rs(30000), Payment: "fixed", Frequency: "monthly", Type: "debt", Active: true},
			{Amount: rs(12000), Payment: "fixed", Frequency: "yearly", Type: "bills", Active: true},
			{Amount: rs(5000), Payment: "fixed", Frequency: "monthly", Type: "sip", Active: true},
		}},
		loans:  map[models.ID][]loan.ListRow{A: {{AccountID: "home", HasOutstanding: true, Outstanding: rs(2000000)}}},
		emi:    map[models.ID]int64{"home": rs(30000)},
		income: map[models.ID]map[string]int64{A: {"2026-10": rs(100000), "2026-11": rs(100000), "2026-12": rs(100000)}},
		saved:  map[models.ID]map[string]int64{A: {"2026-10": rs(20000), "2026-11": rs(20000), "2026-12": rs(20000)}},
		net:    map[models.ID]map[string]report.NetWorthPoint{A: {}},
	}
	for i := range 13 { // Dec 2025 ... Dec 2026
		m := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC).AddDate(0, i, 0).Format("2006-01")
		f.net[A][m] = report.NetWorthPoint{Assets: rs(2000000)}
	}
	f.net[A]["2026-11"] = report.NetWorthPoint{Assets: rs(2500000)}
	f.net[A]["2026-12"] = report.NetWorthPoint{Assets: rs(5000000), Liabilities: rs(2000000)}
	return f
}

func (f *fakes) insights(t *testing.T, ids ...models.ID) models.Insights {
	t.Helper()
	sc, err := models.NewScope(ids...)
	if err != nil {
		t.Fatal(err)
	}
	in, err := New(f, f, f, f, f, f, f).Insights(context.Background(), sc)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestEmergencyCover_T79_1(t *testing.T) {
	f := setup()
	in := f.insights(t, A)
	if in.Essentials != rs(51000) { // 20,000 + 30,000 + 12,000/12; SIP left out
		t.Errorf("essentials = %d", in.Essentials)
	}
	if c := in.EmergencyCover; c.Value != 60 || !c.OK || c.Ideal || c.Target != 60 {
		t.Errorf("cover = %+v", c)
	}
	f.balance["fd"] = rs(612000) // 12 months
	if c := f.insights(t, A).EmergencyCover; !c.OK || !c.Ideal {
		t.Errorf("12 months = %+v", c)
	}
	f.balance["fd"] = rs(255000) // 5 months
	if c := f.insights(t, A).EmergencyCover; c.OK || c.Value != 50 {
		t.Errorf("5 months = %+v", c)
	}
	f.picks[A] = nil
	if c := f.insights(t, A).EmergencyCover; !c.Empty || c.Reason != "pick accounts" {
		t.Errorf("no picks = %+v", c)
	}
}

func TestEMIIncome_T79_2(t *testing.T) {
	f := setup()
	in := f.insights(t, A)
	if in.AvgIncome != rs(100000) || in.EMIIncome.Value != 3000 || !in.EMIIncome.OK {
		t.Errorf("30%% = avg %d %+v", in.AvgIncome, in.EMIIncome)
	}
	f.emi["home"] = rs(40000)
	if r := f.insights(t, A).EMIIncome; r.Value != 4000 || r.OK {
		t.Errorf("40%% = %+v", r)
	}
	f.loans[A][0].Outstanding = 0 // paid off: no EMI counted
	if r := f.insights(t, A).EMIIncome; r.Value != 0 || !r.OK {
		t.Errorf("paid off = %+v", r)
	}
	f.income[A] = nil
	if r := f.insights(t, A).EMIIncome; !r.Empty || r.Reason == "" {
		t.Errorf("no income = %+v", r)
	}
}

func TestSavingsAndDebt_T79_3(t *testing.T) {
	f := setup()
	in := f.insights(t, A)
	if in.SavingsRate.Value != 2000 || !in.SavingsRate.OK || in.DebtAssets.Value != 4000 || !in.DebtAssets.OK {
		t.Errorf("savings %+v debt %+v", in.SavingsRate, in.DebtAssets)
	}
	f.saved[A] = map[string]int64{"2026-10": rs(10000), "2026-11": rs(10000), "2026-12": rs(10000)}
	if r := f.insights(t, A).SavingsRate; r.Value != 1000 || r.OK {
		t.Errorf("10%% = %+v", r)
	}
	f.income[A]["2026-09"] = rs(900000) // only the last three check-in months count
	if r := f.insights(t, A).SavingsRate; r.Value != 1000 {
		t.Errorf("fourth month leaked in: %+v", r)
	}
}

// T-90.7: saved = invested + cash left, over money in.
func TestSavingsRate_T90_07(t *testing.T) {
	f := setup() // 1,00,000 in and 20,000 invested a month: 20%
	f.cashLeft = map[models.ID]map[string]int64{A: {"2026-10": rs(35000), "2026-11": rs(35000), "2026-12": rs(35000)}}
	if r := f.insights(t, A).SavingsRate; r.Value != 5500 || !r.OK { // (20,000 + 35,000) / 1,00,000
		t.Errorf("55%% = %+v", r)
	}
}

func TestGrowth_T79_4(t *testing.T) {
	g := setup().insights(t, A).Growth
	// 10 L / 12 = 83,333.33 (odd value: rounds to the rupee)
	if g.MoM != (models.Change{Minor: rs(500000), BP: 2000, OK: true}) || g.YoY != (models.Change{Minor: rs(1000000), BP: 5000, OK: true}) {
		t.Errorf("MoM %+v YoY %+v", g.MoM, g.YoY)
	}
	if !g.HasCAGR || g.CAGR < 0.4999999 || g.CAGR > 0.5000001 || g.AvgMonthlyGain != rs(83333) {
		t.Errorf("growth = %+v", g)
	}
}

func TestShortHistory_T79_5(t *testing.T) {
	f := setup()
	f.net[A] = map[string]report.NetWorthPoint{}
	for i := range 7 { // Jun - Dec 2026
		f.net[A][time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).AddDate(0, i, 0).Format("2006-01")] = report.NetWorthPoint{Assets: rs(2000000)}
	}
	f.net[A]["2026-12"] = report.NetWorthPoint{Assets: rs(2500000)}
	g := f.insights(t, A).Growth
	if g.HasCAGR || g.YoY.OK { // T-83.1: under 12 months there is no CAGR
		t.Errorf("short = %+v", g)
	}
	if pr := f.insights(t, A).Projection; pr.Basis != models.BasisSavings {
		t.Errorf("basis = %q", pr.Basis)
	}
	if g.AvgMonthlyGain != rs(83333) { // 5 L over the 6 months of history
		t.Errorf("gain = %d", g.AvgMonthlyGain)
	}
	f.net[A] = map[string]report.NetWorthPoint{"2026-12": {Assets: rs(2500000)}} // one point
	if g := f.insights(t, A).Growth; g.HasCAGR || g.MoM.OK {
		t.Errorf("one point = %+v", g)
	}
	f.net[A] = map[string]report.NetWorthPoint{"2026-11": {Liabilities: rs(100000)}, "2026-12": {Assets: rs(100000)}} // first below zero
	if g := f.insights(t, A).Growth; g.HasCAGR {
		t.Errorf("first <= 0 = %+v", g)
	}
}

func TestScope_T79_6(t *testing.T) {
	f := setup()
	// B: rent 10,000, income 50,000, EMI 5,000, own pick of 1,20,000, own net worth
	f.commits[B] = []models.Commitment{{Amount: rs(10000), Payment: "fixed", Frequency: "monthly", Type: "bills", Active: true}}
	f.picks[B] = []models.ID{"bfd"}
	f.balance["bfd"] = rs(120000)
	f.loans[B] = []loan.ListRow{{AccountID: "bloan", HasOutstanding: true, Outstanding: rs(100)}}
	f.emi["bloan"] = rs(5000)
	f.income[B] = map[string]int64{"2026-10": rs(50000), "2026-11": rs(50000), "2026-12": rs(50000)}
	f.net[B] = map[string]report.NetWorthPoint{"2026-12": {Assets: rs(1000000)}}

	a := f.insights(t, A)
	if a.Essentials != rs(51000) || a.AvgIncome != rs(100000) || a.EmergencyCover.Value != 60 {
		t.Errorf("A = %+v", a)
	}
	h := f.insights(t, A, B)
	if h.Essentials != rs(61000) || h.AvgIncome != rs(150000) || h.EMIIncome.Value != 2333 { // 35,000 / 1,50,000 = 23.33%
		t.Errorf("household = %+v", h)
	}
	if h.EmergencyCover.Value != 70 { // 4,26,000 / 61,000 = 6.98 (tenths, rounded)
		t.Errorf("household cover = %+v", h.EmergencyCover)
	}
}

func TestNegativeNetWorth(t *testing.T) {
	f := setup()
	f.net[A]["2026-12"] = report.NetWorthPoint{Assets: rs(100000), Liabilities: rs(200000)} // ends at -1,00,000
	g := f.insights(t, A).Growth
	if g.HasCAGR || g.CAGR != 0 || g.MoM.Minor != rs(-2600000) {
		t.Errorf("negative end = %+v", g)
	}
}

func TestForeignEMI(t *testing.T) {
	f := setup()
	f.loans[A] = []loan.ListRow{{AccountID: "usdloan", HasOutstanding: true, Outstanding: 1}}
	f.emi["usdloan"] = 30000 // $300
	f.usd = map[models.ID]bool{"usdloan": true}
	if r := f.insights(t, A).EMIIncome; r.Value != 2400 { // ₹24,000 at ₹80 = 24% of ₹1,00,000
		t.Errorf("USD EMI = %+v", r)
	}
}

// flat sets profile A's net worth to rupees in Dec 2026 after a year at 0, so CAGR comes from the two points given.
func (f *fakes) growing(from, to int64) {
	f.net[A] = map[string]report.NetWorthPoint{"2025-12": {Assets: rs(from)}, "2026-12": {Assets: rs(to)}}
}

func TestProjectionETA_T80_1(t *testing.T) {
	f := setup()
	f.growing(2500000, 5000000) // odd: CAGR 100%, so ETAs are whole doublings
	p := f.insights(t, A).Projection
	want := []struct {
		months int
		month  string
	}{{12, "2027-12"}, {24, "2028-12"}, {40, "2030-04"}, {52, "2031-04"}}
	for i, w := range want {
		if m := p.Markers[i]; m.Reached || m.Months != w.months || m.Month != w.month {
			t.Errorf("marker %d = %+v, want %+v", i, m, w)
		}
	}
	if p.NoETA {
		t.Error("NoETA set")
	}
}

func TestProjectionReachedAndNoETA_T80_2(t *testing.T) {
	f := setup()
	f.growing(10000000, 15000000)
	p := f.insights(t, A).Projection
	if !p.Markers[0].Reached || p.Markers[1].Reached || p.Markers[1].Months == 0 {
		t.Errorf("markers = %+v", p.Markers)
	}
	for _, flat := range []int64{15000000, 20000000} { // CAGR 0, then negative
		f.growing(flat, 15000000)
		p = f.insights(t, A).Projection
		if !p.NoETA || len(p.Path) != 0 || len(p.History) != 13 || !p.Markers[0].Reached || p.Markers[1].Months != 0 {
			t.Errorf("from %d: %+v", flat, p)
		}
	}
}

func TestProjectionPath_T80_3(t *testing.T) {
	f := setup()
	f.growing(2500000, 5000000)
	p := f.insights(t, A).Projection
	first, last := p.Path[0], p.Path[len(p.Path)-1]
	if first.Month != "2026-12" || first.Minor != rs(5000000) || len(p.Path) != 53 || last.Month != "2031-04" || last.Minor < rs(10_00_00_000) {
		t.Errorf("path %+v ... %+v (%d points)", first, last, len(p.Path))
	}
	f.growing(1000000, 1010000) // odd: 1% a year never gets near 10 Cr, so the 50-year cap ends it
	if p = f.insights(t, A).Projection; len(p.Path) != 601 || p.Path[600].Month != "2076-12" {
		t.Errorf("capped path has %d points, ends %+v", len(p.Path), p.Path[len(p.Path)-1])
	}
}

func TestFutureNeeds_T80_4(t *testing.T) {
	f := setup()
	f.commits[A] = []models.Commitment{{Amount: rs(50000), Payment: "fixed", Frequency: "monthly", Type: "bills", Active: true}}
	f.a.InflationPPM = 60000 // odd: compounding at 6%
	want := []int64{50000, 66911, 89542, 160357}
	for i, fn := range f.insights(t, A).Future {
		if fn.Essentials != rs(want[i]) || fn.EmergencyMin != 6*rs(want[i]) || fn.EmergencyIdeal != 12*rs(want[i]) {
			t.Errorf("row %d = %+v", i, fn)
		}
	}
	f.a.InflationPPM = 0
	for _, fn := range f.insights(t, A).Future {
		if fn.Essentials != rs(50000) {
			t.Errorf("no inflation: %+v", fn)
		}
	}
}

func TestNoCheckinsProjection(t *testing.T) {
	f := setup()
	f.net[A] = map[string]report.NetWorthPoint{}
	if p := f.insights(t, A).Projection; len(p.History) != 0 || len(p.Markers) != 0 {
		t.Errorf("projection = %+v", p)
	}
}

// Part and Whole are the figures each ratio was worked out from (the page prints them).
func TestRatioParts_T81(t *testing.T) {
	f := setup()
	in := f.insights(t, A)
	if c := in.EmergencyCover; c.Part != rs(306000) || c.Whole != rs(51000) || c.Count != len(f.picks[A]) || c.Count == 0 {
		t.Errorf("cover = %+v", c)
	}
	if r := in.EMIIncome; r.Part != rs(30000) || r.Whole != rs(100000) {
		t.Errorf("emi = %+v", r)
	}
	if r := in.SavingsRate; r.Part != rs(60000) || r.Whole != rs(300000) {
		t.Errorf("savings = %+v", r)
	}
	if r := in.DebtAssets; r.Part != rs(2000000) || r.Whole != rs(5000000) {
		t.Errorf("debt = %+v", r)
	}
}

// short sets profile A's net worth to rupees at Dec 2026 after a flat start in Jun, with saved a month.
func (f *fakes) short(rupees, saved int64) {
	f.net[A] = map[string]report.NetWorthPoint{"2026-06": {Assets: rs(rupees)}, "2026-12": {Assets: rs(rupees)}}
	for m := range f.saved[A] {
		f.saved[A][m] = rs(saved)
	}
}

func eta(p models.Projection) (out []int) {
	for _, m := range p.Markers {
		out = append(out, m.Months)
	}
	return
}

func TestSavingsETA_T83_2(t *testing.T) {
	f := setup()
	f.short(5000000, 100000)
	in := f.insights(t, A)
	p := in.Projection
	if in.AvgSaved != rs(100000) || p.Basis != models.BasisSavings || p.NoETA {
		t.Errorf("saved %d, projection %+v", in.AvgSaved, p)
	}
	if got := eta(p); got[0] != 50 || got[1] != 150 || p.Markers[0].Month != "2031-02" {
		t.Errorf("etas %v, first %+v", got, p.Markers[0])
	}
	if p.Path[0].Minor != rs(5000000) || p.Path[1].Minor != rs(5100000) || p.Path[0].Month != "2026-12" {
		t.Errorf("path starts %+v", p.Path[:2])
	}
}

func TestSavingsReturn_T83_3(t *testing.T) {
	f := setup()
	f.short(5000000, 0)
	f.a.ExpectedReturnPPM = 120000 // odd: compounding; ceil(12·ln2 ÷ ln1.12) = 74, as the CAGR formula at 12%
	if m := f.insights(t, A).Projection.Markers[0]; m.Months != 74 {
		t.Errorf("1 Cr marker %+v", m)
	}
	f.a.ExpectedReturnPPM = 0
	if p := f.insights(t, A).Projection; !p.NoETA || len(p.Path) != 0 || p.Markers[0].Months != 0 {
		t.Errorf("no saving, no return: %+v", p)
	}
	f.short(-200000, 100000) // negative start: 2 L debt, 1 L a month
	if m := f.insights(t, A).Projection.Markers[0]; m.Months != 102 {
		t.Errorf("negative start: %+v", m)
	}
}

// netSeries sets a profile's net worth by month, in whole rupees of assets.
func (f *fakes) netSeries(p models.ID, from string, rupees ...int64) {
	f.net[p] = map[string]report.NetWorthPoint{}
	t, _ := time.Parse("2006-01", from)
	for i, v := range rupees {
		f.net[p][t.AddDate(0, i, 0).Format("2006-01")] = report.NetWorthPoint{Assets: rs(v)}
	}
}

// T-91.1, T-91.2: the clock says December but the last check-in is November: no flat December point.
func TestEndMonth_T91_1(t *testing.T) {
	f := setup()
	f.netSeries(A, "2026-09", 800000, 900000, 1000000) // Sep - Nov; the fake would carry Nov into Dec
	g := f.insights(t, A).Growth
	if g.MoM != (models.Change{Minor: rs(100000), BP: 1111, OK: true}) {
		t.Errorf("MoM = %+v", g.MoM)
	}
	if g.AvgMonthlyGain != rs(100000) { // (10,00,000 - 8,00,000) / 2, not / 3
		t.Errorf("gain = %d", g.AvgMonthlyGain)
	}
}

// T-91.3: Dec 2025 .. Nov 2026 is 11 months; a Dec 2026 check-in makes 12.
func TestCAGRGate_T91_3(t *testing.T) {
	f := setup()
	f.netSeries(A, "2025-12", 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 1000000)
	if g := f.insights(t, A).Growth; g.HasCAGR {
		t.Errorf("11 months = %+v", g)
	}
	f.net[A]["2026-12"] = report.NetWorthPoint{Assets: rs(1000000)}
	if g := f.insights(t, A).Growth; !g.HasCAGR {
		t.Errorf("12 months = %+v", g)
	}
}

// T-91.4: YoY compares with Nov 2025, and the projection history ends at Nov 2026.
func TestYoYAndProjection_T91_4(t *testing.T) {
	f := setup()
	f.netSeries(A, "2025-11", 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 500000, 1000000)
	in := f.insights(t, A)
	if in.Growth.YoY != (models.Change{Minor: rs(500000), BP: 10000, OK: true}) {
		t.Errorf("YoY = %+v", in.Growth.YoY)
	}
	if h := in.Projection.History; h[len(h)-1].Month != "2026-11" {
		t.Errorf("history ends %s", h[len(h)-1].Month)
	}
}

// T-91.5: Meera has no November check-in: the household ends at Nov with her October carried; her own Scope ends at Oct.
func TestStaggered_T91_5(t *testing.T) {
	f := setup()
	f.net[A] = map[string]report.NetWorthPoint{"2026-10": {Assets: rs(600000)}, "2026-11": {Assets: rs(700000)}}
	f.net[B] = map[string]report.NetWorthPoint{"2026-10": {Assets: rs(300000)}}
	g := f.insights(t, A, B).Growth
	if g.MoM != (models.Change{Minor: rs(100000), BP: 1111, OK: true}) {
		t.Errorf("household MoM = %+v", g.MoM)
	}
	h := f.insights(t, A, B).Projection.History
	if last := h[len(h)-1]; last.Month != "2026-11" || last.Minor != rs(1000000) {
		t.Errorf("household history ends %+v", last)
	}
	h = f.insights(t, B).Projection.History
	if h[len(h)-1].Month != "2026-10" {
		t.Errorf("Meera history ends %s", h[len(h)-1].Month)
	}
	f.net = map[models.ID]map[string]report.NetWorthPoint{}
	if in := f.insights(t, A); in.DebtAssets.Reason != "no check-ins" || len(in.Projection.History) != 0 {
		t.Errorf("no check-ins = %+v", in.DebtAssets)
	}
}
