package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/loan"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

type reportEnv struct {
	*ckEnv
	svc *report.Service
}

func newReportEnv(t *testing.T) *reportEnv {
	t.Helper()
	c := newCkEnv(t)
	store := NewLedgerStore(c.db)
	loans := loan.New(NewLoanStore(c.db), c.svc, NewProfileStore(c.db), c.clk)
	return &reportEnv{c, report.New(c.svc, store, NewProfileStore(c.db), loans, c.packs)}
}

func (r *reportEnv) sirScope(t *testing.T) models.Scope {
	t.Helper()
	s, err := r.hh.Profile(context.Background(), r.sir.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (r *reportEnv) household(t *testing.T) models.Scope {
	t.Helper()
	s, err := r.hh.Household(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (r *reportEnv) month(t *testing.T, scope models.Scope, from, to string) report.Summary {
	t.Helper()
	s, err := r.svc.MonthlySummary(context.Background(), scope, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// identity checks D-139: money in = money out + invested + cash left.
func identity(t *testing.T, m report.Month) {
	t.Helper()
	rhs, _ := m.MoneyOut.Add(m.Invested)
	rhs, _ = rhs.Add(m.CashLeft)
	if m.MoneyIn != rhs {
		t.Errorf("%s: money in=%v, money out+invested+cash left=%v", m.Month, m.MoneyIn, rhs)
	}
}

func TestSummary_T10_01_T10_05_T10_07_FebruaryForShubham(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	r.create(t, r.feb())
	s := r.month(t, r.sirScope(t), "2027-01", "2027-02")
	if len(s.Months) != 2 {
		t.Fatalf("months = %d", len(s.Months))
	}
	jan, feb := s.Months[0], s.Months[1]
	if !jan.HasBaseline() || jan.MoneyIn.Minor != 0 || jan.MoneyOut.Minor != 0 {
		t.Errorf("january should be a baseline with no flows: %+v", jan)
	}
	want := map[string]struct{ got, want models.Money }{
		"money in":  {feb.MoneyIn, inrMoney(rupees(150000))},
		"money out": {feb.MoneyOut, inrMoney(rupees(50000))},
		"cash left": {feb.CashLeft, inrMoney(rupees(90000))}, // the card is not cash
		"invested":  {feb.Invested, inrMoney(rupees(10000))}, // T-10.5
		"emi":       {feb.EMIPaid, inrMoney(rupees(30000))},
		"card":      {feb.CardOwed, inrMoney(rupees(25000))},
	}
	for name, w := range want {
		if w.got != w.want {
			t.Errorf("%s = %v, want %v", name, w.got, w.want)
		}
	}
	identity(t, feb)
	// 50,000 / 1,50,000 = 33.33%; (10,000 + 90,000) / 1,50,000 = 66.67% (T-90.6)
	if feb.MoneyOutBP != 3333 || feb.InvestedBP != 667 || feb.CashLeftBP != 6000 || feb.SavingsRateBP != 6667 {
		t.Errorf("percentages = out %d invested %d cash left %d savings %d", feb.MoneyOutBP, feb.InvestedBP, feb.CashLeftBP, feb.SavingsRateBP)
	}
	if s.Total.MoneyIn != feb.MoneyIn || s.Total.MoneyOut != feb.MoneyOut || s.Total.CardOwed != feb.CardOwed { // January adds nothing
		t.Errorf("total = %+v", s.Total)
	}
}

func TestSummary_T10_02_HouseholdSumsProfiles(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	r.create(t, r.feb())
	r.create(t, models.Checkin{ProfileID: r.maya.ID, CheckedOn: "2027-01-31", Balances: r.bal("sbi", int64(100000))})
	r.create(t, models.Checkin{ProfileID: r.maya.ID, CheckedOn: "2027-02-28", Balances: r.bal("sbi", int64(130000)),
		Income: []models.IncomeLine{{CategoryID: r.cat["salary"], Amount: rupees(50000)}}}) // Maya: money out 20,000, cash left 30,000
	s := r.month(t, r.household(t), "2027-02", "2027-02")
	feb := s.Months[0]
	if feb.MoneyIn != inrMoney(rupees(200000)) || feb.MoneyOut != inrMoney(rupees(70000)) || feb.CashLeft != inrMoney(rupees(120000)) ||
		feb.Invested != inrMoney(rupees(10000)) || len(feb.Missing) != 0 || feb.Checkins != 2 {
		t.Fatalf("household february = %+v", feb)
	}
	identity(t, feb)
}

func TestSummary_T10_03_MissingIsMarkedNotZero(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	r.create(t, r.feb())
	s := r.month(t, r.household(t), "2027-02", "2027-03") // Maya never checked in; nobody did in March
	feb, mar := s.Months[0], s.Months[1]
	if len(feb.Missing) != 1 || feb.Missing[0].ProfileID != r.maya.ID || feb.Missing[0].Name != "Maya" || feb.Checkins != 1 {
		t.Errorf("february missing = %+v", feb.Missing)
	}
	if len(mar.Missing) != 2 || mar.Checkins != 0 {
		t.Errorf("march missing = %+v", mar.Missing)
	}
	// Sir alone: only March is missing
	s = r.month(t, r.sirScope(t), "2027-02", "2027-03")
	if len(s.Months[0].Missing) != 0 || len(s.Months[1].Missing) != 1 {
		t.Errorf("sir missing = %+v / %+v", s.Months[0].Missing, s.Months[1].Missing)
	}
}

func TestSummary_T10_04_MoneyLent(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	feb := r.feb()
	feb.Balances = r.bal("hdfc", int64(240000), "card", int64(25000), "fd1", int64(100000), "zer", int64(0),
		"ppfas", int64(61000), "loan", int64(2995000), "lent", int64(50000)) // lent 50,000 out of HDFC
	r.create(t, feb)
	s := r.month(t, r.sirScope(t), "2027-02", "2027-02")
	if got := s.Months[0].MoneyLent; got != inrMoney(rupees(50000)) {
		t.Fatalf("money lent = %v", got)
	}
	if got := s.Months[0].MoneyOut; got != inrMoney(rupees(100000)) { // lending is money out (D-139): 50,000 + 50,000 spent
		t.Fatalf("money out = %v", got)
	}
}

func TestSummary_T10_06_PrepaymentIsEMINotInvested(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	feb := r.feb()
	feb.Contributions = r.contrib("ppfas", int64(10000), "loan", int64(230000)) // EMI 30,000 + prepayment 2,00,000
	feb.Balances = r.bal("hdfc", int64(90000), "card", int64(25000), "fd1", int64(100000), "zer", int64(0),
		"ppfas", int64(61000), "loan", int64(2795000), "lent", int64(0))
	r.create(t, feb)
	m := r.month(t, r.sirScope(t), "2027-02", "2027-02").Months[0]
	if m.EMIPaid != inrMoney(rupees(230000)) || m.Invested != inrMoney(rupees(10000)) || m.MoneyOut != inrMoney(rupees(250000)) || m.CashLeft != inrMoney(-rupees(110000)) {
		t.Fatalf("month = %+v", m)
	}
	identity(t, m)
}

// T-90.6: flows add up over a range; the card owed in the total is the last month's balance, not a sum.
func TestSummary_T90_06_TotalCardOwedIsLastMonths(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	r.create(t, r.feb())
	mar := r.mar(true)
	mar.Balances = r.bal("hdfc", int64(475000), "card", int64(5000), "fd1", int64(0), "zer", int64(0), "ppfas", int64(61000), "loan", int64(2990000), "lent", int64(0))
	r.create(t, mar)
	s := r.month(t, r.sirScope(t), "2027-02", "2027-03")
	if s.Total.CardOwed != inrMoney(rupees(5000)) || s.Total.MoneyIn != inrMoney(rupees(400000)) {
		t.Fatalf("total card owed %v, money in %v", s.Total.CardOwed, s.Total.MoneyIn)
	}
	identity(t, s.Total)
}

// A month with an unrecorded withdrawal (money out below zero) is flagged; a normal month is not.
func TestSummary_NegativeMoneyOutIsFlagged(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	r.create(t, r.feb())
	r.create(t, r.mar(false)) // the FD matured and no withdrawal was recorded
	s := r.month(t, r.sirScope(t), "2027-02", "2027-03")
	if s.Months[0].Warning || !s.Months[1].Warning || !s.Total.Warning {
		t.Errorf("warnings = %v %v total %v", s.Months[0].Warning, s.Months[1].Warning, s.Total.Warning)
	}
}

func TestSummary_Validation(t *testing.T) {
	r := newReportEnv(t)
	for _, c := range [][2]string{{"2027-13", "2027-14"}, {"2027-03", "2027-01"}, {"27-01", "27-02"}, {"2000-01", "2100-01"}} {
		if _, err := r.svc.MonthlySummary(context.Background(), r.sirScope(t), c[0], c[1]); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

func TestSummary_ZeroIncomeHasNoPercentages(t *testing.T) {
	r := newReportEnv(t)
	r.create(t, r.jan())
	f := r.feb()
	f.Income = nil
	r.create(t, f)
	m := r.month(t, r.sirScope(t), "2027-02", "2027-02").Months[0]
	if !m.NoIncome || m.MoneyOutBP != 0 || m.SavingsRateBP != 0 {
		t.Fatalf("month = %+v", m)
	}
}

func TestTimeline_Accounts(t *testing.T) {
	r := newReportEnv(t)
	ctx := context.Background()
	r.create(t, r.jan())
	r.create(t, r.feb())
	r.create(t, r.mar(true))
	sir := r.sirScope(t)

	rows, err := r.svc.AccountTimeline(ctx, sir, r.acc["hdfc"])
	if err != nil || len(rows) != 3 {
		t.Fatalf("hdfc rows = %+v, %v", rows, err)
	}
	if !rows[0].Baseline || rows[0].Value != rupees(200000) {
		t.Errorf("january = %+v", rows[0])
	}
	if rows[1].Value != rupees(290000) || rows[1].Change != rupees(90000) || rows[1].Expenses != rupees(12000) {
		t.Errorf("february = %+v", rows[1])
	}
	if rows[2].WithdrawalsIn != rupees(100000) || rows[2].Change != rupees(185000) {
		t.Errorf("march = %+v", rows[2])
	}

	fd, _ := r.svc.AccountTimeline(ctx, sir, r.acc["fd1"])
	if fd[2].WithdrawalsOut != rupees(100000) || fd[2].Change != -rupees(100000) {
		t.Errorf("fd1 march = %+v", fd[2])
	}
	ppfas, _ := r.svc.AccountTimeline(ctx, sir, r.acc["ppfas"])
	if ppfas[1].Contributions != rupees(10000) || ppfas[1].Change != rupees(11000) {
		t.Errorf("ppfas february = %+v", ppfas[1])
	}
	card, _ := r.svc.AccountTimeline(ctx, sir, r.acc["card"])
	if card[1].Value != rupees(25000) || card[1].Expenses != rupees(5000) {
		t.Errorf("card february = %+v", card[1])
	}

	l, _ := r.svc.AccountTimeline(ctx, sir, r.acc["loan"])
	if !l[0].IsLoan || !l[0].Baseline {
		t.Errorf("loan january = %+v", l[0])
	}
	if l[1].EMIPaid != rupees(30000) || l[1].Interest != rupees(25000) || l[1].Principal != rupees(5000) || l[1].RatePPM != 85_000 || l[1].Value != rupees(2995000) {
		t.Errorf("loan february = %+v", l[1])
	}

	maya, _ := r.hh.Profile(ctx, r.maya.ID)
	if _, err := r.svc.AccountTimeline(ctx, maya, r.acc["hdfc"]); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("account outside the scope: %v", err)
	}
	if _, err := r.svc.AccountTimeline(ctx, sir, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
}

func TestNetWorthSeries(t *testing.T) {
	r := newReportEnv(t)
	ctx := context.Background()
	r.create(t, r.jan())
	r.create(t, r.feb())
	pts, err := r.svc.NetWorthSeries(ctx, r.household(t), "2027-02", 3)
	if err != nil || len(pts) != 3 {
		t.Fatalf("points = %+v, %v", pts, err)
	}
	if pts[0].Month != "2026-12" || pts[0].Assets != 0 || pts[0].Liabilities != 0 {
		t.Errorf("before any check-in: %+v", pts[0])
	}
	if pts[1].Month != "2027-01" || pts[1].Assets != rupees(350000) || pts[1].Liabilities != rupees(3020000) {
		t.Errorf("january: %+v", pts[1])
	}
	if pts[2].Assets != rupees(451000) || pts[2].Liabilities != rupees(3020000) {
		t.Errorf("february: %+v", pts[2])
	}
	if _, err := r.svc.NetWorthSeries(ctx, r.household(t), "bad", 3); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("bad month: %v", err)
	}
}

func TestAccountValues(t *testing.T) {
	r := newReportEnv(t)
	ctx := context.Background()
	r.create(t, r.jan())
	r.create(t, r.feb())
	vals, err := r.svc.AccountValues(ctx, r.household(t))
	if err != nil {
		t.Fatal(err)
	}
	h := vals.ByAccount[r.acc["hdfc"]]
	if !h.HasValue || h.Value != rupees(290000) || !h.HasPrev || h.Prev != rupees(200000) {
		t.Errorf("hdfc = %+v", h)
	}
	if vals.ByAccount[r.acc["sbi"]].HasValue {
		t.Error("an account without any check-in has a value")
	}
	if vals.AsOf[r.sir.ID] != "2027-02-28" {
		t.Errorf("as of = %v", vals.AsOf)
	}
}
