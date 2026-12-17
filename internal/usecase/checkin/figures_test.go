package checkin

import (
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// rs converts whole rupees to paise (C-9: all fixture amounts are multiples of 100 rupees).
func rs(n int64) int64 { return n * 100 }

const base = models.Currency("INR")

func acct(id string, class, nature string, cur models.Currency) models.Account {
	return models.Account{ID: models.ID(id), Class: class, Nature: nature, Currency: cur}
}

// The "Shubham's February" accounts (plus Priya's USD brokerage).
var accounts = map[models.ID]models.Account{
	"hdfc":  acct("hdfc", "cash", "asset", base),
	"card":  acct("card", "cash", "liability", base),
	"fd1":   acct("fd1", "investment", "asset", base),
	"zer":   acct("zer", "cash", "asset", base),
	"ppfas": acct("ppfas", "investment", "asset", base),
	"loan":  acct("loan", "loan", "liability", base),
	"lent":  acct("lent", "receivable", "asset", base),
	"usd":   acct("usd", "cash", "asset", "USD"),
}

func bal(pairs ...any) (out []models.CheckinBalance) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, models.CheckinBalance{AccountID: models.ID(pairs[i].(string)), Amount: pairs[i+1].(int64)})
	}
	return out
}

func contrib(pairs ...any) (out []models.Contribution) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, models.Contribution{AccountID: models.ID(pairs[i].(string)), Amount: pairs[i+1].(int64), PaidOn: "2027-01-01"})
	}
	return out
}

func inr(minor int64) models.Money { return models.Money{Minor: minor, Currency: base} }

func ck1() *models.Checkin {
	return &models.Checkin{CheckedOn: "2027-01-31", Balances: bal(
		"hdfc", rs(200000), "card", rs(20000), "fd1", rs(100000), "zer", rs(0), "ppfas", rs(50000), "loan", rs(3000000), "lent", rs(0))}
}

func ck2() models.Checkin {
	return models.Checkin{
		CheckedOn:     "2027-02-28",
		Income:        []models.IncomeLine{{CategoryID: "salary", Amount: rs(150000)}},
		Contributions: contrib("ppfas", rs(10000), "loan", rs(30000)),
		Balances: bal("hdfc", rs(290000), "card", rs(25000), "fd1", rs(100000), "zer", rs(0),
			"ppfas", rs(61000), "loan", rs(2995000), "lent", rs(0)),
		Transactions: []models.Transaction{
			{FromAccountID: "hdfc", FromAmount: rs(12000), CategoryID: "groceries"},
			{FromAccountID: "card", FromAmount: rs(5000), CategoryID: "dining"},
		},
	}
}

func compute(t *testing.T, prev *models.Checkin, cur models.Checkin) Figures {
	t.Helper()
	f, err := Compute(base, accounts, prev, cur)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Baseline { // the monthly identity (D-057) must hold for every case
		lhs, _ := f.Income.Add(f.Withdrawals)
		rhs, _ := f.Spending.Add(f.Invested)
		rhs, _ = rhs.Add(f.PrincipalRepaid)
		rhs, _ = rhs.Add(f.AddedToCash)
		if lhs != rhs {
			t.Errorf("identity broken: income+withdrawals=%v, spent+invested+principal+cash=%v", lhs, rhs)
		}
	}
	return f
}

func TestCompute_T7_01_Baseline(t *testing.T) {
	f := compute(t, nil, *ck1())
	if !f.Baseline || f.Spending != (models.Money{}) || f.Warning {
		t.Fatalf("figures = %+v", f)
	}
}

func TestCompute_T7_03_to_05_February(t *testing.T) {
	f := compute(t, ck1(), ck2())
	checks := []struct {
		name      string
		got, want models.Money
	}{
		{"cash opening", f.CashOpening, inr(rs(180000))},
		{"cash closing", f.CashClosing, inr(rs(265000))},
		{"loan interest", f.LoanInterest, inr(rs(25000))}, // T-7.3
		{"spending", f.Spending, inr(rs(50000))},          // T-7.4
		{"tracked", f.Tracked, inr(rs(17000))},            // T-7.5
		{"untracked", f.Untracked, inr(rs(8000))},
		{"added to cash", f.AddedToCash, inr(rs(85000))},
		{"invested", f.Invested, inr(rs(10000))},
		{"principal repaid", f.PrincipalRepaid, inr(rs(5000))},
		{"income", f.Income, inr(rs(150000))},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if f.Warning {
		t.Error("unexpected warning")
	}
	// net worth: assets 2,90,000 + 1,00,000 + 61,000 = 4,51,000; owed 25,000 + 29,95,000
	if f.Assets != inr(rs(451000)) || f.Liabilities != inr(rs(3020000)) || f.OpeningNetWorth != inr(rs(350000-3020000)) || f.PrevOn != "2027-01-31" {
		t.Errorf("net worth figures: assets %v liabilities %v opening %v prev %s", f.Assets, f.Liabilities, f.OpeningNetWorth, f.PrevOn)
	}
	if f.MoneyLent != inr(0) {
		t.Errorf("money lent = %v", f.MoneyLent)
	}
	l, ok := f.Loans["loan"]
	if !ok || l.EMIPaid != 30000_00 || l.Interest != 25000_00 || l.Principal != 5000_00 {
		t.Errorf("per-loan figures = %+v", f.Loans)
	}
}

func TestCompute_T53_01_EMIPaidAndCardOwed(t *testing.T) {
	cur := ck2()
	cur.Contributions = contrib("ppfas", rs(10000), "loan", rs(50000))
	cur.Balances = bal("hdfc", rs(290000), "card", rs(12000), "fd1", rs(100000), "zer", rs(0), "ppfas", rs(61000), "loan", rs(2995000), "lent", rs(0))
	f := compute(t, ck1(), cur)
	if f.EMIPaid != inr(rs(50000)) || f.CardOwed != inr(rs(12000)) {
		t.Errorf("EMIPaid %v, CardOwed %v", f.EMIPaid, f.CardOwed)
	}
	if b := compute(t, nil, *ck1()); b.EMIPaid != (models.Money{}) || b.CardOwed != (models.Money{}) {
		t.Errorf("baseline EMIPaid %v, CardOwed %v", b.EMIPaid, b.CardOwed)
	}
}

func march(withWithdrawal bool) models.Checkin {
	c := models.Checkin{
		CheckedOn:     "2027-03-31",
		Income:        []models.IncomeLine{{CategoryID: "salary", Amount: rs(150000)}},
		Contributions: contrib("ppfas", rs(10000), "loan", rs(30000)),
		Balances: bal("hdfc", rs(475000), "card", rs(25000), "fd1", rs(0), "zer", rs(0),
			"ppfas", rs(61000), "loan", rs(2990000), "lent", rs(0)),
	}
	if withWithdrawal {
		c.Transactions = []models.Transaction{{FromAccountID: "fd1", FromAmount: rs(100000), ToAccountID: "hdfc", ToAmount: rs(100000)}}
	}
	return c
}

func feb() *models.Checkin { c := ck2(); return &c }

func TestCompute_T7_05b_RentMakesUntrackedNegative(t *testing.T) {
	c := ck2()
	c.Transactions = append(c.Transactions, models.Transaction{FromAccountID: "hdfc", FromAmount: rs(25000), CategoryID: "rent"})
	f := compute(t, ck1(), c)
	if f.Tracked != inr(rs(42000)) || f.Untracked != inr(-rs(17000)) || !f.Warning || f.Spending != inr(rs(50000)) {
		t.Fatalf("figures = %+v", f)
	}
}

func TestCompute_T7_06_T7_07_FDMaturity(t *testing.T) {
	f := compute(t, feb(), march(true))
	if f.Spending != inr(rs(50000)) || f.Warning {
		t.Fatalf("with withdrawal: spending=%v warning=%v", f.Spending, f.Warning)
	}
	f = compute(t, feb(), march(false))
	if f.Spending != inr(-rs(50000)) || !f.Warning {
		t.Fatalf("without withdrawal: spending=%v warning=%v", f.Spending, f.Warning)
	}
}

func TestCompute_T7_08_MarketGainIsNotSpending(t *testing.T) {
	withGain := ck2()
	noGain := ck2()
	noGain.Balances = bal("hdfc", rs(290000), "card", rs(25000), "fd1", rs(100000), "zer", rs(0),
		"ppfas", rs(60000), "loan", rs(2995000), "lent", rs(0)) // PPFAS = 50,000 + SIP only
	if a, b := compute(t, ck1(), withGain).Spending, compute(t, ck1(), noGain).Spending; a != b {
		t.Fatalf("gain changed spending: %v vs %v", a, b)
	}
}

// period builds a one-month step from a starting position with the given cash/lent balances.
func period(prevHdfc, prevLent, curHdfc, curLent int64) (*models.Checkin, models.Checkin) {
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(prevHdfc), "lent", rs(prevLent))}
	return p, models.Checkin{CheckedOn: "2027-02-28", Balances: bal("hdfc", rs(curHdfc), "lent", rs(curLent))}
}

func TestCompute_T7_09_to_12_MoneyMovesInsideTheHousehold(t *testing.T) {
	zero := models.Money{Minor: 0, Currency: base}
	p, c := period(200000, 0, 150000, 50000) // lend 50,000 from HDFC
	if f := compute(t, p, c); f.Spending != zero {
		t.Errorf("lending: spending = %v", f.Spending) // T-7.9
	}
	p, c = period(150000, 50000, 200000, 0) // Ramesh repays
	if f := compute(t, p, c); f.Spending != zero {
		t.Errorf("repayment: spending = %v", f.Spending) // T-7.10
	}
	p, c = period(150000, 50000, 150000, 0) // written off
	if f := compute(t, p, c); f.Spending != inr(rs(50000)) {
		t.Errorf("write-off: spending = %v", f.Spending) // T-7.11
	}
	p = &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(200000), "zer", rs(0))}
	c = models.Checkin{CheckedOn: "2027-02-28", Balances: bal("hdfc", rs(180000), "zer", rs(20000))}
	if f := compute(t, p, c); f.Spending != zero {
		t.Errorf("brokerage cash: spending = %v", f.Spending) // T-7.12
	}
}

func TestCompute_T7_13_MissedMonth(t *testing.T) {
	// January then March: the period is two months long, and that is not an error.
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(200000))}
	c := models.Checkin{CheckedOn: "2027-03-31", Balances: bal("hdfc", rs(250000)),
		Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(300000)}}}
	if f := compute(t, p, c); f.Spending != inr(rs(250000)) {
		t.Fatalf("spending = %v", f.Spending)
	}
}

func TestCompute_T7_14_ForeignCurrency(t *testing.T) {
	rate := []models.FXRate{{Currency: "USD", RateMicros: 84_000_000}}
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("usd", rs(1000)), FXRates: rate} // USD 1,000.00
	c := models.Checkin{CheckedOn: "2027-02-28", Balances: bal("usd", rs(1500)), FXRates: rate}  // USD 1,500.00
	f := compute(t, p, c)
	if f.AddedToCash != inr(rs(42000)) {
		t.Fatalf("added to cash = %v", f.AddedToCash)
	}
	c.FXRates = nil
	if _, err := Compute(base, accounts, p, c); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("missing rate: %v", err)
	}
}

func TestCompute_T7_20_NewLoanIsItsOwnBaseline(t *testing.T) {
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(200000))}
	c := models.Checkin{CheckedOn: "2027-02-28", Balances: bal("hdfc", rs(200000), "loan", rs(3000000))}
	f := compute(t, p, c)
	if f.LoanInterest != (models.Money{Minor: 0, Currency: base}) || f.Spending != (models.Money{Minor: 0, Currency: base}) {
		t.Fatalf("interest=%v spending=%v", f.LoanInterest, f.Spending)
	}
}

func TestCompute_Overflow(t *testing.T) {
	big := int64(1) << 62
	p := &models.Checkin{Balances: bal("hdfc", big)}
	c := models.Checkin{Balances: bal("hdfc", big, "zer", big, "lent", big)}
	if _, err := Compute(base, accounts, p, c); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

// T-22.6: invested is display only; February's figures do not move.
func TestCompute_T22_06_InvestedChangesNothing(t *testing.T) {
	plain := compute(t, ck1(), ck2())
	feb := ck2()
	for i, b := range feb.Balances {
		if accounts[b.AccountID].Nature == "asset" {
			feb.Balances[i].Invested = func(n int64) *int64 { return &n }(rs(12345600))
		}
	}
	got := compute(t, ck1(), feb)
	if got.Spending != plain.Spending || got.Untracked != plain.Untracked || got.Invested != plain.Invested || got.AddedToCash != plain.AddedToCash ||
		got.Assets != plain.Assets || got.Income != plain.Income {
		t.Errorf("figures moved: %+v vs %+v", got, plain)
	}
}
