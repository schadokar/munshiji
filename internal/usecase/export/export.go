// Package export writes check-in data as CSV for spreadsheets, tax filing or a CA (D-019).
// Backup is for restoring; export is for reading.
//
// Amounts are plain decimals ("-1234.50": two places, dot, no grouping), dates are
// YYYY-MM-DD, and text cells that start with = + - @ get a leading apostrophe so a
// spreadsheet never runs them as formulas. Amount columns are never prefixed.
package export

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

type Checkins interface {
	List(ctx context.Context, scope models.Scope, from, to string) ([]checkin.View, error)
	Transactions(ctx context.Context, scope models.Scope) ([]models.Transaction, error)
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
}

type CategoryReader interface {
	ListCategories(ctx context.Context, typ string, includeArchived bool) ([]models.Category, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type Packs interface{ Pack() models.Pack }

// Encoder turns a header and rows into a file (CSV today; xlsx or JSON later, D-024).
type Encoder interface {
	Write(w io.Writer, header []string, rows [][]string) error
}

type Service struct {
	checkins   Checkins
	accounts   AccountReader
	categories CategoryReader
	profiles   ProfileReader
	packs      Packs
	enc        Encoder
}

func New(c Checkins, a AccountReader, cat CategoryReader, p ProfileReader, packs Packs, enc Encoder) *Service {
	return &Service{c, a, cat, p, packs, enc}
}

var (
	transactionsHeader = []string{"date", "profile", "kind", "from_account", "to_account", "from_amount", "from_currency", "to_amount", "to_currency", "category", "note"}
	flowsHeader        = []string{"checkin_date", "profile", "line_type", "account_or_category", "amount", "currency", "paid_on"}
)

// amount formats minor units as a plain decimal.
func amount(minor int64) string {
	u := uint64(minor)
	sign := ""
	if minor < 0 {
		u, sign = -u, "-" // also right for the most negative value
	}
	return fmt.Sprintf("%s%d.%02d", sign, u/100, u%100)
}

// text guards a free-text cell against spreadsheet formula injection.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func checkRange(from, to string) error {
	for _, d := range []string{from, to} {
		if d == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fmt.Errorf("dates must be YYYY-MM-DD: %w", models.ErrInvalid)
		}
	}
	if from != "" && to != "" && from > to {
		return fmt.Errorf("the start date is after the end date: %w", models.ErrInvalid)
	}
	return nil
}

// lookups resolves names once per export.
type lookups struct {
	s        *Service
	ctx      context.Context
	profiles map[models.ID]string
	accounts map[models.ID]models.Account
	cats     map[models.ID]string
}

func (s *Service) lookups(ctx context.Context) (*lookups, error) {
	cats, err := s.categories.ListCategories(ctx, "", true)
	if err != nil {
		return nil, err
	}
	l := &lookups{s: s, ctx: ctx, profiles: map[models.ID]string{}, accounts: map[models.ID]models.Account{}, cats: map[models.ID]string{}}
	for _, c := range cats {
		l.cats[c.ID] = c.Name
	}
	return l, nil
}

func (l *lookups) profile(id models.ID) (string, error) {
	if n, ok := l.profiles[id]; ok {
		return n, nil
	}
	p, err := l.s.profiles.GetProfile(l.ctx, id)
	l.profiles[id] = p.Name
	return p.Name, err
}

func (l *lookups) account(id models.ID) (models.Account, error) {
	if a, ok := l.accounts[id]; ok || id == "" {
		return a, nil
	}
	a, err := l.s.accounts.GetAccount(l.ctx, id)
	l.accounts[id] = a
	return a, err
}

func (s *Service) views(ctx context.Context, scope models.Scope, from, to string) ([]checkin.View, *lookups, error) {
	if err := checkRange(from, to); err != nil {
		return nil, nil, err
	}
	v, err := s.checkins.List(ctx, scope, from, to)
	if err != nil {
		return nil, nil, err
	}
	l, err := s.lookups(ctx)
	return v, l, err
}

// WriteTransactions writes transactions.csv: every expense and withdrawal of the Scope dated
// from..to (inclusive; "" = open) by its own date, baseline and pending ones included (D-083).
func (s *Service) WriteTransactions(ctx context.Context, scope models.Scope, from, to string, w io.Writer) error {
	all, err := s.checkins.Transactions(ctx, scope)
	if err != nil {
		return err
	}
	l, err := s.lookups(ctx)
	if err != nil {
		return err
	}
	rows := [][]string{}
	for _, t := range all {
		if (from != "" && t.OccurredOn < from) || (to != "" && t.OccurredOn > to) {
			continue
		}
		prof, err := l.profile(t.ProfileID)
		if err != nil {
			return err
		}
		fa, err := l.account(t.FromAccountID)
		if err != nil {
			return err
		}
		ta, err := l.account(t.ToAccountID)
		if err != nil {
			return err
		}
		kind, toAmt, toCur := "expense", "", ""
		if t.ToAccountID != "" {
			kind, toAmt, toCur = "withdrawal", amount(t.ToAmount), string(ta.Currency)
		}
		rows = append(rows, []string{t.OccurredOn, text(prof), kind, text(fa.Name), text(ta.Name), amount(t.FromAmount), string(fa.Currency),
			toAmt, toCur, text(l.cats[t.CategoryID]), text(t.Note)})
	}
	return s.enc.Write(w, transactionsHeader, rows)
}

// WriteFlows writes checkin_flows.csv: each check-in's balances, income, contributions and FX
// rates, then its computed figures in base currency. An FX rate row reads
// "1 <currency> = <amount> <base>". A baseline check-in has no figure rows.
func (s *Service) WriteFlows(ctx context.Context, scope models.Scope, from, to string, w io.Writer) error {
	views, l, err := s.views(ctx, scope, from, to)
	if err != nil {
		return err
	}
	base := string(s.packs.Pack().BaseCurrency)
	rows := [][]string{}
	for _, v := range views {
		prof, err := l.profile(v.ProfileID)
		if err != nil {
			return err
		}
		addOn := func(kind, name, amt, cur, paidOn string) { // paid_on is set on contribution entries only (D-084)
			rows = append(rows, []string{v.CheckedOn, text(prof), kind, text(name), amt, cur, paidOn})
		}
		add := func(kind, name, amt, cur string) { addOn(kind, name, amt, cur, "") }
		for _, b := range v.Balances {
			a, err := l.account(b.AccountID)
			if err != nil {
				return err
			}
			add("balance", a.Name, amount(b.Amount), string(a.Currency))
		}
		for _, in := range v.Income {
			add("income", l.cats[in.CategoryID], amount(in.Amount), base)
		}
		for _, c := range v.Contributions {
			a, err := l.account(c.AccountID)
			if err != nil {
				return err
			}
			addOn("contribution", a.Name, amount(c.Amount), string(a.Currency), c.PaidOn)
		}
		for _, r := range v.FXRates {
			add("fx_rate", string(r.Currency), fmt.Sprintf("%d.%06d", r.RateMicros/1_000_000, r.RateMicros%1_000_000), base)
		}
		if f := v.Figures; !f.Baseline {
			for _, fig := range []struct {
				name string
				m    models.Money
			}{{"spending", f.Spending}, {"loan_interest", f.LoanInterest}, {"untracked", f.Untracked}, {"invested", f.Invested},
				{"principal_repaid", f.PrincipalRepaid}, {"added_to_cash", f.AddedToCash}, {"withdrawals", f.Withdrawals}} {
				add("figure", fig.name, amount(fig.m.Minor), base)
			}
		}
	}
	return s.enc.Write(w, flowsHeader, rows)
}

// ZipBoth writes both files into one zip (export.zip) for a single download.
func (s *Service) ZipBoth(ctx context.Context, scope models.Scope, from, to string, w io.Writer) error {
	zw := zip.NewWriter(w)
	for _, f := range []struct {
		name  string
		write func(io.Writer) error
	}{
		{"transactions.csv", func(w io.Writer) error { return s.WriteTransactions(ctx, scope, from, to, w) }},
		{"checkin_flows.csv", func(w io.Writer) error { return s.WriteFlows(ctx, scope, from, to, w) }},
	} {
		fw, err := zw.Create(f.name)
		if err != nil {
			return err
		}
		if err := f.write(fw); err != nil {
			return err
		}
	}
	return zw.Close()
}
