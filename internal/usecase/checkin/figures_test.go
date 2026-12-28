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
	if !f.Baseline { // the monthly identity (D-139) must hold for every case
		rhs, _ := f.MoneyOut.Add(f.Invested)
		rhs, _ = rhs.Add(f.CashLeft)
		if f.MoneyIn != rhs {
			t.Errorf("identity broken: money in=%v, money out+invested+cash left=%v", f.MoneyIn, rhs)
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
		{"cash left", f.CashLeft, inr(rs(90000))}, // T-90.1: the card does not count as cash
		{"money in", f.MoneyIn, inr(rs(150000))},
		{"money out", f.MoneyOut, inr(rs(50000))},
		{"invested", f.Invested, inr(rs(10000))},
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
	if f.CashLeft != inr(rs(42000)) {
		t.Fatalf("cash left = %v", f.CashLeft)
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
	if got.Spending != plain.Spending || got.Untracked != plain.Untracked || got.Invested != plain.Invested || got.CashLeft != plain.CashLeft ||
		got.Assets != plain.Assets || got.Income != plain.Income {
		t.Errorf("figures moved: %+v vs %+v", got, plain)
	}
}

// step90 builds one month for the base case of T-90 (opening bank 1,00,000, card owed 0) with the closing
// bank, card and lent balances, an optional extra income line and an optional withdrawal.
func step90(income, closeBank, closeCard, prevLent, curLent int64) (*models.Checkin, models.Checkin) {
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(100000), "card", rs(0), "lent", rs(prevLent), "loan", rs(1000000))}
	c := models.Checkin{CheckedOn: "2027-02-28", Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(income)}},
		Contributions: contrib("fd1", rs(20000), "loan", rs(30000)),
		Balances:      bal("hdfc", rs(closeBank), "card", rs(closeCard), "lent", rs(curLent), "loan", rs(990000))}
	return p, c
}

func want90(t *testing.T, f Figures, in, out, invested, left, emi, card int64) {
	t.Helper()
	got := []models.Money{f.MoneyIn, f.MoneyOut, f.Invested, f.CashLeft, f.EMIPaid, f.CardOwed}
	for i, w := range []int64{in, out, invested, left, emi, card} {
		if got[i] != inr(rs(w)) {
			t.Errorf("figure %d = %v, want %v", i, got[i], inr(rs(w)))
		}
	}
}

// T-90.1, T-90.2, T-90.5: the base month, a card bill paid later, an overspend and a baseline.
func TestCompute_T90_01_CashFlow(t *testing.T) {
	p, c := step90(100000, 135000, 10000, 0, 0)
	f := compute(t, p, c)
	want90(t, f, 100000, 45000, 20000, 35000, 30000, 10000) // other = 15,000
	// T-90.5: per-loan interest and principal stay for the Loans page (EMI 30,000, outstanding 10,00,000 -> 9,90,000)
	if l := f.Loans["loan"]; l.Interest != rs(20000) || l.Principal != rs(10000) {
		t.Errorf("loan figures = %+v", l)
	}
	// T-90.2: the bill is paid out of the bank the next month
	p2 := &models.Checkin{CheckedOn: "2027-02-28", Balances: bal("hdfc", rs(135000), "card", rs(10000))}
	c2 := models.Checkin{CheckedOn: "2027-03-31", Income: c.Income, Contributions: contrib("fd1", rs(20000), "loan", rs(30000)),
		Balances: bal("hdfc", rs(170000), "card", rs(0))}
	want90(t, compute(t, p2, c2), 100000, 45000, 20000, 35000, 30000, 0)
	// T-90.5: overspend, cash left negative, no warning
	p, c = step90(100000, 80000, 0, 0, 0)
	c.Contributions = nil
	f = compute(t, p, c)
	if f.CashLeft != inr(-rs(20000)) || f.MoneyOut != inr(rs(120000)) || f.Warning {
		t.Errorf("overspend: %+v", f)
	}
	if b := compute(t, nil, *ck1()); b.MoneyIn != (models.Money{}) || b.MoneyOut != (models.Money{}) || b.CashLeft != (models.Money{}) {
		t.Errorf("baseline has flows: %+v", b)
	}
}

// T-90.3: money lent and repaid.
func TestCompute_T90_03_MoneyLent(t *testing.T) {
	lend := func(income, openBank, bank, prevLent, curLent int64) Figures {
		p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(openBank), "lent", rs(prevLent))}
		c := models.Checkin{CheckedOn: "2027-02-28", Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(income)}},
			Balances: bal("hdfc", rs(bank), "lent", rs(curLent))}
		return compute(t, p, c)
	}
	f := lend(100000, 100000, 190000, 0, 10000) // (a) lend 10,000 from the bank
	want90(t, f, 100000, 10000, 0, 90000, 0, 0)
	f = lend(100000, 190000, 300000, 10000, 0) // (b) repaid in full
	if f.LentRepaid != inr(rs(10000)) {
		t.Errorf("lent repaid = %v", f.LentRepaid)
	}
	want90(t, f, 110000, 0, 0, 110000, 0, 0)
	f = lend(100000, 100000, 200000, 10000, 0) // (c) written off, no cash arrives besides income
	want90(t, f, 110000, 10000, 0, 100000, 0, 0)
	// (d) two borrowers in one month: A borrows 5,000, B repays 5,000; each account's drop counts alone
	acc := map[models.ID]models.Account{"hdfc": accounts["hdfc"], "a": acct("a", "receivable", "asset", base), "b": acct("b", "receivable", "asset", base)}
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(100000), "a", rs(0), "b", rs(5000))}
	c := models.Checkin{CheckedOn: "2027-02-28", Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(100000)}}, Balances: bal("hdfc", rs(195000), "a", rs(5000), "b", rs(0))}
	f, err := Compute(base, acc, p, c)
	if err != nil || f.LentRepaid != inr(rs(5000)) || f.MoneyIn != inr(rs(105000)) || f.MoneyOut != inr(rs(10000)) {
		t.Errorf("same month: %+v %v", f, err)
	}
}

// T-90.4: a withdrawal from an investment is money in.
func TestCompute_T90_04_Withdrawal(t *testing.T) {
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(100000), "fd1", rs(100000))}
	c := models.Checkin{CheckedOn: "2027-02-28", Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(100000)}},
		Balances:     bal("hdfc", rs(220000), "fd1", rs(80000)),
		Transactions: []models.Transaction{{FromAccountID: "fd1", FromAmount: rs(20000), ToAccountID: "hdfc", ToAmount: rs(20000)}}}
	f := compute(t, p, c)
	if f.Withdrawals != inr(rs(20000)) {
		t.Errorf("withdrawals = %v", f.Withdrawals)
	}
	want90(t, f, 120000, 0, 0, 120000, 0, 0)
}

// Money out below zero means money arrived that was not recorded: it warns (D-139); negative cash left alone does not.
func TestCompute_T90_05_NegativeMoneyOutWarns(t *testing.T) {
	p := &models.Checkin{CheckedOn: "2027-01-31", Balances: bal("hdfc", rs(100000))}
	c := models.Checkin{CheckedOn: "2027-02-28", Income: []models.IncomeLine{{CategoryID: "salary", Amount: rs(100000)}}, Balances: bal("hdfc", rs(220000))}
	if f := compute(t, p, c); f.MoneyOut != inr(-rs(20000)) || !f.OutWarning {
		t.Errorf("unrecorded withdrawal: %+v", f)
	}
	c.Balances = bal("hdfc", rs(80000)) // overspend: cash left -20,000, money out 1,20,000
	if f := compute(t, p, c); f.OutWarning {
		t.Errorf("overspend warned: %+v", f)
	}
}
