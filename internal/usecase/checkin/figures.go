package checkin

import (
	"fmt"

	"github.com/schadokar/munshiji/internal/models"
)

// Figures are the numbers one check-in implies against the previous one (D-025, D-033, D-035, D-057).
// They are computed on read and never stored. A baseline check-in has none.
type Figures struct {
	Baseline        bool
	MoneyLent       models.Money // closing total of receivable accounts, base currency (set for baselines too)
	Assets          models.Money // all asset balances at this check-in, base currency (set for baselines too)
	Liabilities     models.Money // all amounts owed at this check-in, base currency (positive)
	OpeningNetWorth models.Money // assets - liabilities at the previous check-in; zero for a baseline
	PrevOn          string       // date of the previous check-in; "" for a baseline
	Income          models.Money
	CashOpening     models.Money // cash + receivable, base currency
	CashClosing     models.Money
	AddedToCash     models.Money // closing - opening
	Invested        models.Money // contributions to investment accounts
	LoanInterest    models.Money
	PrincipalRepaid models.Money // contributions to loans - interest
	Withdrawals     models.Money
	EMIPaid         models.Money // loan EMIs paid, base currency (D-113)
	CardOwed        models.Money // credit card balances owed at this check-in, positive (D-113)
	Spending        models.Money // includes loan interest
	Tracked         models.Money // expense transactions
	Untracked       models.Money // spending - loan interest - tracked (D-058)
	Warning         bool         // spending or untracked is negative: "unrecorded withdrawal or income?"
	// Loans has an entry for each loan that also had a balance on the previous check-in.
	// A loan without one is at its own baseline (D-043).
	Loans map[models.ID]LoanFigures
}

// LoanFigures are one loan's month, in the loan's own currency.
type LoanFigures struct {
	EMIPaid   int64
	Interest  int64
	Principal int64 // EMI paid - interest
}

// sum accumulates Money and remembers the first error (currency mismatch or overflow).
type sum struct {
	m   models.Money
	err error
}

func newSum(c models.Currency) *sum { return &sum{m: models.Money{Currency: c}} }

func (s *sum) add(m models.Money) {
	if s.err == nil {
		s.m, s.err = s.m.Add(m)
	}
}

func (s *sum) sub(m models.Money) {
	if s.err == nil {
		s.m, s.err = s.m.Sub(m)
	}
}

// Compute works out check-in cur against prev (nil = first check-in = baseline).
// accounts must hold every account that appears in either check-in. Each check-in is
// converted to base with its own FX rates.
func Compute(base models.Currency, accounts map[models.ID]models.Account, prev *models.Checkin, cur models.Checkin) (Figures, error) {
	toBase := func(ck *models.Checkin, id models.ID, amount int64) (models.Money, error) {
		a, ok := accounts[id]
		if !ok {
			return models.Money{}, fmt.Errorf("unknown account %q: %w", id, models.ErrNotFound)
		}
		m := models.Money{Minor: amount, Currency: a.Currency}
		if a.Currency == base {
			return m, nil
		}
		for _, r := range ck.FXRates {
			if r.Currency == a.Currency {
				return m.Convert(base, r.RateMicros)
			}
		}
		return models.Money{}, fmt.Errorf("no %s rate on the %s check-in: %w", a.Currency, ck.CheckedOn, models.ErrInvalid)
	}
	// balances adds up the accounts `want` selects; liabilities count negative.
	balances := func(ck *models.Checkin, want func(models.Account) bool) (models.Money, error) {
		s := newSum(base)
		for _, b := range ck.Balances {
			a := accounts[b.AccountID]
			if !want(a) {
				continue
			}
			v, err := toBase(ck, b.AccountID, b.Amount)
			if err != nil {
				return v, err
			}
			if a.Nature == "liability" {
				s.sub(v) // a card balance is money owed
			} else {
				s.add(v)
			}
		}
		return s.m, s.err
	}

	isCash := func(a models.Account) bool { return a.Class == "cash" || a.Class == "receivable" }
	var f Figures
	var err error
	if f.CashClosing, err = balances(&cur, isCash); err != nil {
		return f, err
	}
	if f.MoneyLent, err = balances(&cur, func(a models.Account) bool { return a.Class == "receivable" }); err != nil {
		return f, err
	}
	netWorth := func(ck *models.Checkin) (assets, owed models.Money, err error) {
		if assets, err = balances(ck, func(a models.Account) bool { return a.Nature != "liability" }); err != nil {
			return
		}
		neg, err := balances(ck, func(a models.Account) bool { return a.Nature == "liability" })
		return assets, models.Money{Minor: -neg.Minor, Currency: base}, err
	}
	if f.Assets, f.Liabilities, err = netWorth(&cur); err != nil {
		return f, err
	}
	if prev == nil { // a baseline carries balances only, no flows
		f.Baseline = true
		return f, nil
	}
	if f.CashOpening, err = balances(prev, isCash); err != nil {
		return f, err
	}
	pa, pl, err := netWorth(prev)
	if err != nil {
		return f, err
	}
	cards, err := balances(&cur, func(a models.Account) bool { return a.Nature == "liability" && a.Class == "cash" })
	if err != nil {
		return f, err
	}
	f.OpeningNetWorth = models.Money{Minor: pa.Minor - pl.Minor, Currency: base}
	f.PrevOn = prev.CheckedOn

	income, invested, loanPaid := newSum(base), newSum(base), newSum(base)
	for _, l := range cur.Income {
		income.add(models.Money{Minor: l.Amount, Currency: base})
	}
	emi := map[models.ID]int64{}
	for _, c := range cur.Contributions {
		v, err := toBase(&cur, c.AccountID, c.Amount)
		if err != nil {
			return f, err
		}
		if accounts[c.AccountID].Class == "loan" {
			loanPaid.add(v)
			emi[c.AccountID] += c.Amount // an account's entries add up (D-084)
		} else {
			invested.add(v)
		}
	}

	// Loan interest = EMI paid - drop in outstanding. A loan with no earlier balance is its own
	// baseline (D-043): interest 0 for that period.
	interest := newSum(base)
	f.Loans = map[models.ID]LoanFigures{}
	before := map[models.ID]int64{}
	for _, b := range prev.Balances {
		before[b.AccountID] = b.Amount
	}
	for _, b := range cur.Balances {
		open, had := before[b.AccountID]
		if accounts[b.AccountID].Class != "loan" || !had {
			continue
		}
		loanCur := accounts[b.AccountID].Currency
		i := newSum(loanCur)
		i.add(models.Money{Minor: emi[b.AccountID], Currency: loanCur})
		i.sub(models.Money{Minor: open, Currency: loanCur})
		i.add(models.Money{Minor: b.Amount, Currency: loanCur})
		if i.err != nil {
			return f, i.err
		}
		v, err := toBase(&cur, b.AccountID, i.m.Minor)
		if err != nil {
			return f, err
		}
		interest.add(v)
		f.Loans[b.AccountID] = LoanFigures{EMIPaid: emi[b.AccountID], Interest: i.m.Minor, Principal: emi[b.AccountID] - i.m.Minor}
	}

	tracked, withdrawn := newSum(base), newSum(base)
	for _, t := range cur.Transactions {
		if t.ToAccountID == "" { // expense
			v, err := toBase(&cur, t.FromAccountID, t.FromAmount)
			if err != nil {
				return f, err
			}
			tracked.add(v)
		} else { // withdrawal: what arrived in the cash account
			v, err := toBase(&cur, t.ToAccountID, t.ToAmount)
			if err != nil {
				return f, err
			}
			withdrawn.add(v)
		}
	}

	// spending = income + cash(open) - cash(close) - contributions + loan interest + withdrawals
	spending := newSum(base)
	spending.add(income.m)
	spending.add(f.CashOpening)
	spending.sub(f.CashClosing)
	spending.sub(invested.m)
	spending.sub(loanPaid.m)
	spending.add(interest.m)
	spending.add(withdrawn.m)

	principal := newSum(base)
	principal.add(loanPaid.m)
	principal.sub(interest.m)
	added := newSum(base)
	added.add(f.CashClosing)
	added.sub(f.CashOpening)
	untracked := newSum(base)
	untracked.add(spending.m)
	untracked.sub(interest.m) // interest is known, never untracked (D-058)
	untracked.sub(tracked.m)

	for _, s := range []*sum{income, invested, loanPaid, interest, tracked, withdrawn, spending, principal, added, untracked} {
		if s.err != nil {
			return f, fmt.Errorf("check-in %s: %w", cur.CheckedOn, models.ErrInvalid)
		}
	}
	f.Income, f.Invested, f.LoanInterest, f.Withdrawals = income.m, invested.m, interest.m, withdrawn.m
	f.EMIPaid = loanPaid.m
	f.CardOwed = models.Money{Minor: -cards.Minor, Currency: base}
	f.Spending, f.Tracked, f.Untracked = spending.m, tracked.m, untracked.m
	f.PrincipalRepaid, f.AddedToCash = principal.m, added.m
	f.Warning = f.Spending.Minor < 0 || f.Untracked.Minor < 0
	return f, nil
}
