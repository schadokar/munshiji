// Package report reads the check-in tables across time: the monthly summary and account timelines (D-053, D-057).
package report

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
	"github.com/schadokar/munshiji/internal/usecase/loan"
)

// maxMonths bounds a summary range.
const maxMonths = 240

// Checkins gives each check-in with its figures (checkin.Service); this package never redoes the formula.
type Checkins interface {
	List(ctx context.Context, scope models.Scope, from, to string) ([]checkin.View, error)
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

// Loans supplies the loan rows (loan.Service): EMI, interest, principal and the rate in effect.
type Loans interface {
	GetLoan(ctx context.Context, id models.ID) (loan.Detail, error)
}

type Packs interface{ Pack() models.Pack }

type Service struct {
	checkins Checkins
	accounts AccountReader
	profiles ProfileReader
	loans    Loans
	packs    Packs
}

func New(c Checkins, a AccountReader, p ProfileReader, l Loans, packs Packs) *Service {
	return &Service{c, a, p, l, packs}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Missing is a profile with no check-in in a month. It is shown as missing, never as zero.
type Missing struct {
	ProfileID models.ID
	Name      string
}

// Month holds the summed figures of the in-scope profiles' check-ins in one month.
// Percentages are basis points of income (10000 = 100%); with no income they are 0 and NoIncome is set.
type Month struct {
	Month           string // YYYY-MM
	Income          models.Money
	Spent           models.Money // includes loan interest
	Expenses        models.Money // tracked + untracked, excludes loan interest (D-113)
	EMIPaid         models.Money
	CardOwed        models.Money // card balances owed at the check-ins; a balance, not a payment
	Bills           models.Money // EMI paid + card owed
	Tracked         models.Money
	LoanInterest    models.Money
	Untracked       models.Money
	Invested        models.Money
	PrincipalRepaid models.Money
	AddedToCash     models.Money
	Withdrawals     models.Money
	MoneyLent       models.Money // closing total of receivable accounts
	SpentBP         int64
	ExpensesBP      int64
	BillsBP         int64
	InvestedBP      int64
	PrincipalBP     int64
	SavingsRateBP   int64 // (invested + principal repaid + added to cash) / income
	NoIncome        bool
	Checkins        int
	Baselines       []models.ID // profiles whose check-in this month is a baseline: balances only, no flows
	Missing         []Missing
	Warning         bool // some check-in has negative spending or untracked
}

// HasBaseline reports whether any check-in in the month is a baseline.
func (m Month) HasBaseline() bool { return len(m.Baselines) > 0 }

type Summary struct {
	Months []Month
	// Total sums the flows over the range. MoneyLent is a balance, so it is the last month's.
	Total Month
}

// sums adds Money values and keeps the first overflow error.
type sums struct{ err error }

func (s *sums) add(dst *models.Money, v models.Money) {
	if s.err == nil {
		*dst, s.err = dst.Add(v)
	}
}

// bp returns part/whole in basis points, rounded half away from zero.
func bp(part, whole int64) (int64, error) {
	x := new(big.Int).Mul(big.NewInt(part), big.NewInt(10000))
	neg := x.Sign() < 0
	x.Abs(x)
	q, r := new(big.Int).QuoRem(x, big.NewInt(whole), new(big.Int))
	if r.Lsh(r, 1).Cmp(big.NewInt(whole)) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	if !q.IsInt64() {
		return 0, invalid("percentage overflow")
	}
	return q.Int64(), nil
}

func (s *Service) newMonth(label string) Month {
	z := models.Money{Currency: s.packs.Pack().BaseCurrency}
	return Month{Month: label, Income: z, Spent: z, Expenses: z, EMIPaid: z, CardOwed: z, Bills: z, Tracked: z, LoanInterest: z, Untracked: z, Invested: z,
		PrincipalRepaid: z, AddedToCash: z, Withdrawals: z, MoneyLent: z}
}

// addFlows adds one check-in's figures into m. A baseline adds only its balances (money lent).
func addFlows(acc *sums, m *Month, f checkin.Figures) {
	acc.add(&m.MoneyLent, f.MoneyLent)
	if f.Baseline {
		return
	}
	acc.add(&m.Income, f.Income)
	acc.add(&m.Spent, f.Spending)
	acc.add(&m.Tracked, f.Tracked)
	acc.add(&m.Expenses, f.Tracked)
	acc.add(&m.Expenses, f.Untracked)
	acc.add(&m.EMIPaid, f.EMIPaid)
	acc.add(&m.CardOwed, f.CardOwed)
	acc.add(&m.Bills, f.EMIPaid)
	acc.add(&m.Bills, f.CardOwed)
	acc.add(&m.LoanInterest, f.LoanInterest)
	acc.add(&m.Untracked, f.Untracked)
	acc.add(&m.Invested, f.Invested)
	acc.add(&m.PrincipalRepaid, f.PrincipalRepaid)
	acc.add(&m.AddedToCash, f.AddedToCash)
	acc.add(&m.Withdrawals, f.Withdrawals)
	m.Warning = m.Warning || f.Warning
}

// percentages fills the basis-point fields from the summed money.
func percentages(m *Month) error {
	if m.Income.Minor <= 0 {
		m.NoIncome = true
		return nil
	}
	cash := models.Money{Currency: m.Income.Currency}
	var err error
	if cash, err = cash.Add(m.Invested); err != nil {
		return err
	}
	if cash, err = cash.Add(m.PrincipalRepaid); err != nil {
		return err
	}
	if cash, err = cash.Add(m.AddedToCash); err != nil {
		return err
	}
	for _, p := range []struct {
		dst *int64
		v   int64
	}{{&m.SpentBP, m.Spent.Minor}, {&m.ExpensesBP, m.Expenses.Minor}, {&m.BillsBP, m.Bills.Minor}, {&m.InvestedBP, m.Invested.Minor}, {&m.PrincipalBP, m.PrincipalRepaid.Minor}, {&m.SavingsRateBP, cash.Minor}} {
		if *p.dst, err = bp(p.v, m.Income.Minor); err != nil {
			return err
		}
	}
	return nil
}

func parseMonth(m string) (time.Time, error) {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return t, invalid("month must be YYYY-MM")
	}
	return t, nil
}

// MonthlySummary returns one entry per month from fromMonth to toMonth (YYYY-MM, inclusive) for the Scope.
func (s *Service) MonthlySummary(ctx context.Context, scope models.Scope, fromMonth, toMonth string) (Summary, error) {
	from, err := parseMonth(fromMonth)
	if err != nil {
		return Summary{}, err
	}
	to, err := parseMonth(toMonth)
	if err != nil {
		return Summary{}, err
	}
	if to.Before(from) || (to.Year()-from.Year())*12+int(to.Month()-from.Month()) >= maxMonths {
		return Summary{}, invalid("range must run forward and span at most %d months", maxMonths)
	}
	views, err := s.checkins.List(ctx, scope, fromMonth+"-01", toMonth+"-31")
	if err != nil {
		return Summary{}, err
	}
	names := map[models.ID]string{}
	for _, id := range scope.IDs() {
		p, err := s.profiles.GetProfile(ctx, id)
		if err != nil {
			return Summary{}, err
		}
		names[id] = p.Name
	}

	out := Summary{Total: s.newMonth("total")}
	for t := from; !t.After(to); t = t.AddDate(0, 1, 0) {
		m := s.newMonth(t.Format("2006-01"))
		acc := &sums{}
		has := map[models.ID]bool{}
		for _, v := range views {
			if v.CheckedOn[:7] != m.Month {
				continue
			}
			has[v.ProfileID] = true
			m.Checkins++
			if v.Figures.Baseline {
				m.Baselines = append(m.Baselines, v.ProfileID)
			}
			addFlows(acc, &m, v.Figures)
		}
		for _, id := range scope.IDs() {
			if !has[id] {
				m.Missing = append(m.Missing, Missing{ProfileID: id, Name: names[id]})
			}
		}
		if acc.err != nil {
			return Summary{}, invalid("month %s: %v", m.Month, acc.err)
		}
		if err := percentages(&m); err != nil {
			return Summary{}, err
		}
		out.Months = append(out.Months, m)
	}

	tot := &sums{}
	for _, m := range out.Months {
		for _, p := range []struct {
			dst *models.Money
			v   models.Money
		}{
			{&out.Total.Income, m.Income}, {&out.Total.Spent, m.Spent}, {&out.Total.Expenses, m.Expenses}, {&out.Total.EMIPaid, m.EMIPaid},
			{&out.Total.CardOwed, m.CardOwed}, {&out.Total.Bills, m.Bills}, {&out.Total.Tracked, m.Tracked},
			{&out.Total.LoanInterest, m.LoanInterest}, {&out.Total.Untracked, m.Untracked}, {&out.Total.Invested, m.Invested},
			{&out.Total.PrincipalRepaid, m.PrincipalRepaid}, {&out.Total.AddedToCash, m.AddedToCash}, {&out.Total.Withdrawals, m.Withdrawals},
		} {
			tot.add(p.dst, p.v)
		}
		out.Total.Checkins += m.Checkins
		out.Total.Warning = out.Total.Warning || m.Warning
	}
	out.Total.MoneyLent = out.Months[len(out.Months)-1].MoneyLent
	if tot.err != nil {
		return Summary{}, invalid("totals: %v", tot.err)
	}
	return out, percentages(&out.Total)
}

// TimelineRow is one check-in of an account's history. Amounts are in the account's own currency.
type TimelineRow struct {
	CheckedOn      string
	Baseline       bool  // the first value for this account: nothing to compare with
	Value          int64 // balance (amount owed for a liability)
	Change         int64 // value - previous value
	Contributions  int64
	Expenses       int64 // expense transactions paid from this account
	WithdrawalsOut int64 // withdrawals taken out of it
	WithdrawalsIn  int64 // withdrawals paid into it
	// Loans only (the same figures as the Loans page):
	IsLoan    bool
	EMIPaid   int64
	Interest  int64
	Principal int64
	RatePPM   int64
}

// AccountTimeline lists an account's value at each of its owner's check-ins. The account must be in the Scope.
func (s *Service) AccountTimeline(ctx context.Context, scope models.Scope, accountID models.ID) ([]TimelineRow, error) {
	a, err := s.accounts.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	inScope := false
	for _, id := range scope.IDs() {
		inScope = inScope || id == a.ProfileID
	}
	if !inScope {
		return nil, fmt.Errorf("account: %w", models.ErrNotFound)
	}
	owner, err := models.NewScope(a.ProfileID)
	if err != nil {
		return nil, err
	}
	views, err := s.checkins.List(ctx, owner, "", "")
	if err != nil {
		return nil, err
	}
	loanRows := map[string]loan.Row{}
	if a.Class == "loan" {
		d, err := s.loans.GetLoan(ctx, accountID)
		if err != nil && !errors.Is(err, models.ErrNotFound) {
			return nil, err
		}
		for _, r := range d.Rows {
			loanRows[r.CheckedOn] = r
		}
	}

	var rows []TimelineRow
	var prev int64
	for _, v := range views {
		var row TimelineRow
		found := false
		for _, b := range v.Balances {
			if b.AccountID == accountID {
				row.Value, found = b.Amount, true
			}
		}
		if !found {
			continue
		}
		row.CheckedOn = v.CheckedOn
		row.Baseline = len(rows) == 0
		if !row.Baseline {
			row.Change = row.Value - prev
		}
		prev = row.Value
		for _, c := range v.Contributions {
			if c.AccountID == accountID {
				row.Contributions += c.Amount
			}
		}
		for _, t := range v.Transactions {
			switch {
			case t.FromAccountID == accountID && t.ToAccountID == "":
				row.Expenses += t.FromAmount
			case t.FromAccountID == accountID:
				row.WithdrawalsOut += t.FromAmount
			case t.ToAccountID == accountID:
				row.WithdrawalsIn += t.ToAmount
			}
		}
		if lr, ok := loanRows[v.CheckedOn]; ok {
			row.IsLoan, row.EMIPaid, row.Interest, row.Principal, row.RatePPM = true, lr.EMIPaid, lr.Interest, lr.Principal, lr.RatePPM
		} else if a.Class == "loan" {
			row.IsLoan = true
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// NetWorthPoint is the Scope's assets and liabilities (base currency) at the end of a month,
// each profile counted at its latest check-in up to then.
type NetWorthPoint struct {
	Month       string // YYYY-MM
	Assets      int64
	Liabilities int64
}

// NetWorthSeries returns `months` points ending at endMonth (YYYY-MM), oldest first. A profile
// with no check-in yet contributes nothing.
func (s *Service) NetWorthSeries(ctx context.Context, scope models.Scope, endMonth string, months int) ([]NetWorthPoint, error) {
	end, err := parseMonth(endMonth)
	if err != nil {
		return nil, err
	}
	if months < 1 || months > maxMonths {
		return nil, invalid("months must be 1-%d", maxMonths)
	}
	views, err := s.checkins.List(ctx, scope, "", end.Format("2006-01")+"-31")
	if err != nil {
		return nil, err
	}
	out := make([]NetWorthPoint, months)
	for i := range out {
		m := end.AddDate(0, i-(months-1), 0).Format("2006-01")
		latest := map[models.ID]checkin.Figures{}
		for _, v := range views { // date order, so the last one wins
			if v.CheckedOn[:7] <= m {
				latest[v.ProfileID] = v.Figures
			}
		}
		out[i].Month = m
		for _, f := range latest {
			out[i].Assets += f.Assets.Minor
			out[i].Liabilities += f.Liabilities.Minor
		}
	}
	return out, nil
}

// AccountValue is an account's balance at its owner's latest check-in and the one before, in base currency.
type AccountValue struct {
	Value, Prev       int64
	HasValue, HasPrev bool
	Invested          *int64 // latest check-in's cost basis in base currency; nil = not tracked (D-064)
	RateMicros        int64  // the latest check-in's rate for the account's currency; 0 for base
}

type AccountValues struct {
	ByAccount map[models.ID]AccountValue
	AsOf      map[models.ID]string // profile -> date of its latest check-in
}

// AccountValues reads every in-scope account's latest balances.
func (s *Service) AccountValues(ctx context.Context, scope models.Scope) (AccountValues, error) {
	views, err := s.checkins.List(ctx, scope, "", "")
	if err != nil {
		return AccountValues{}, err
	}
	base := s.packs.Pack().BaseCurrency
	out := AccountValues{ByAccount: map[models.ID]AccountValue{}, AsOf: map[models.ID]string{}}
	for _, v := range views {
		out.AsOf[v.ProfileID] = v.CheckedOn
		for _, b := range v.Balances {
			a, err := s.accounts.GetAccount(ctx, b.AccountID)
			if err != nil {
				return out, err
			}
			m, inv := models.Money{Minor: b.Amount, Currency: a.Currency}, models.Money{Currency: a.Currency}
			var rate int64
			if b.Invested != nil {
				inv.Minor = *b.Invested
			}
			if a.Currency != base {
				for _, r := range v.FXRates {
					if r.Currency == a.Currency {
						rate = r.RateMicros
					}
				}
				if m, err = m.Convert(base, rate); err != nil {
					return out, err
				}
				if inv, err = inv.Convert(base, rate); err != nil {
					return out, err
				}
			}
			cur := out.ByAccount[b.AccountID]
			cur.Prev, cur.HasPrev = cur.Value, cur.HasValue
			cur.Value, cur.HasValue, cur.RateMicros = m.Minor, true, rate
			cur.Invested = nil
			if b.Invested != nil {
				cur.Invested = &inv.Minor
			}
			out.ByAccount[b.AccountID] = cur
		}
	}
	return out, nil
}
