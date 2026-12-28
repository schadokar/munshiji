// Package loan shows loans: terms, rate history, the per-check-in table and projections (D-033, D-044, D-050, D-057).
package loan

import (
	"context"
	"fmt"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

type Store interface {
	GetLoan(ctx context.Context, id models.ID) (models.Loan, error) // ErrNotFound unless the account is a loan
	LoanIDs(ctx context.Context, scope models.Scope) ([]models.ID, error)
	AddRate(ctx context.Context, id models.ID, from string, ppm int64, now time.Time) error // ErrConflict for the same date
	UpdateTerms(ctx context.Context, id models.ID, principal int64, tenure int, startOn string, emi int64, now time.Time) error
}

// Checkins gives each check-in with its figures; the loan page reuses them instead of redoing the formula.
type Checkins interface {
	List(ctx context.Context, scope models.Scope, from, to string) ([]checkin.View, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type Service struct {
	store    Store
	checkins Checkins
	profiles ProfileReader
	clock    models.Clock
}

func New(s Store, c Checkins, p ProfileReader, clk models.Clock) *Service {
	return &Service{s, c, p, clk}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Row is one check-in of the loan table. Amounts are in the loan's currency.
type Row struct {
	CheckedOn   string
	Baseline    bool // no earlier balance for this loan: no EMI split
	EMIPaid     int64
	Interest    int64
	Principal   int64
	Outstanding int64
	RatePPM     int64 // rate in effect on that date
}

type Detail struct {
	models.Loan
	CurrentRatePPM int64
	Rows           []Row
	HasOutstanding bool
	Outstanding    int64 // at the latest check-in that has a balance for the loan
	OutstandingOn  string
	Projection     *Projection
	ProjectionErr  error // e.g. "EMI does not cover interest"; the rest of the detail is still valid
}

func ratePoints(rs []models.LoanRate) []RatePoint {
	out := make([]RatePoint, len(rs))
	for i, r := range rs {
		out[i] = RatePoint{From: r.EffectiveFrom, PPM: r.AnnualRatePPM}
	}
	return out
}

// views returns the owner's check-ins in date order.
func (s *Service) views(ctx context.Context, scope models.Scope) ([]checkin.View, error) {
	return s.checkins.List(ctx, scope, "", "")
}

func balanceOf(v checkin.View, id models.ID) (int64, bool) {
	for _, b := range v.Balances {
		if b.AccountID == id {
			return b.Amount, true
		}
	}
	return 0, false
}

// GetLoan returns one loan with its table, rate history and projection.
func (s *Service) GetLoan(ctx context.Context, id models.ID) (Detail, error) {
	l, err := s.store.GetLoan(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	scope, err := models.NewScope(l.Account.ProfileID)
	if err != nil {
		return Detail{}, err
	}
	views, err := s.views(ctx, scope)
	if err != nil {
		return Detail{}, err
	}
	return s.detail(l, views), nil
}

func (s *Service) detail(l models.Loan, views []checkin.View) Detail {
	rates := ratePoints(l.Rates)
	d := Detail{Loan: l}
	if len(rates) > 0 {
		d.CurrentRatePPM = rates[len(rates)-1].PPM // rows are ordered by effective_from
	}
	for _, v := range views {
		bal, ok := balanceOf(v, l.Account.ID)
		if !ok {
			continue
		}
		row := Row{CheckedOn: v.CheckedOn, Outstanding: bal, Baseline: true}
		if len(rates) > 0 {
			row.RatePPM = rateAt(rates, v.CheckedOn)
		}
		if f, ok := v.Figures.Loans[l.Account.ID]; ok {
			row.Baseline, row.EMIPaid, row.Interest, row.Principal = false, f.EMIPaid, f.Interest, f.Principal
		}
		d.Rows = append(d.Rows, row)
		d.HasOutstanding, d.Outstanding, d.OutstandingOn = true, bal, v.CheckedOn
	}
	if d.HasOutstanding {
		// The schedule is read at the check-in date, so the gap compares like with like.
		p, err := Project(Terms{Principal: l.Principal, EMI: l.EMI, TenureMonths: l.TenureMonths, StartOn: l.StartOn}, rates, d.Outstanding, d.OutstandingOn)
		if err != nil {
			d.ProjectionErr = err
		} else {
			d.Projection = &p
		}
	}
	return d
}

// ListRow is one line of the Loans list.
type ListRow struct {
	AccountID      models.ID
	Name           string
	Kind           string // account kind id, for the icon
	ProfileID      models.ID
	OwnerName      string
	Principal      int64
	EMI            int64
	Currency       models.Currency // Principal, EMI and Outstanding are in this currency
	HasOutstanding bool
	Outstanding    int64
	RepaidBP       int64 // share of the principal repaid, in basis points, kept between 0 and 10000
}

// ListLoans returns the Scope's active loans with their latest outstanding.
func (s *Service) ListLoans(ctx context.Context, scope models.Scope) ([]ListRow, error) {
	ids, err := s.store.LoanIDs(ctx, scope)
	if err != nil {
		return nil, err
	}
	views, err := s.views(ctx, scope)
	if err != nil {
		return nil, err
	}
	owners := map[models.ID]string{}
	var out []ListRow
	for _, id := range ids {
		l, err := s.store.GetLoan(ctx, id)
		if err != nil {
			return nil, err
		}
		pid := l.Account.ProfileID
		if _, ok := owners[pid]; !ok {
			p, err := s.profiles.GetProfile(ctx, pid)
			if err != nil {
				return nil, err
			}
			owners[pid] = p.Name
		}
		var mine []checkin.View
		for _, v := range views {
			if v.ProfileID == pid {
				mine = append(mine, v)
			}
		}
		d := s.detail(l, mine)
		r := ListRow{AccountID: id, Name: l.Account.Name, Kind: l.Account.Kind, Principal: l.Principal, EMI: l.EMI, Currency: l.Account.Currency, ProfileID: pid, OwnerName: owners[pid], HasOutstanding: d.HasOutstanding, Outstanding: d.Outstanding}
		if d.HasOutstanding && l.Principal > 0 {
			r.RepaidBP = max(0, min(10000, (l.Principal-d.Outstanding)*10000/l.Principal))
		}
		out = append(out, r)
	}
	return out, nil
}

// ChangeRate adds a rate effective from a date. Rows are never edited; the same date twice is ErrConflict.
func (s *Service) ChangeRate(ctx context.Context, id models.ID, effectiveFrom string, annualRatePPM int64) error {
	if _, err := time.Parse("2006-01-02", effectiveFrom); err != nil {
		return invalid("effective date must be YYYY-MM-DD")
	}
	if annualRatePPM < 0 {
		return invalid("rate cannot be negative")
	}
	if _, err := s.store.GetLoan(ctx, id); err != nil {
		return err
	}
	return s.store.AddRate(ctx, id, effectiveFrom, annualRatePPM, s.clock.Now())
}

type TermsInput struct {
	Principal    int64
	TenureMonths int
	StartOn      string
	EMI          int64
}

// EditTerms changes principal, tenure, first EMI date and EMI. The rate changes only through ChangeRate.
func (s *Service) EditTerms(ctx context.Context, id models.ID, in TermsInput) error {
	if _, err := time.Parse("2006-01-02", in.StartOn); err != nil {
		return invalid("start date must be YYYY-MM-DD")
	}
	if in.Principal <= 0 || in.EMI <= 0 || in.TenureMonths <= 0 {
		return invalid("principal, EMI and tenure must be positive")
	}
	if _, err := s.store.GetLoan(ctx, id); err != nil {
		return err
	}
	return s.store.UpdateTerms(ctx, id, in.Principal, in.TenureMonths, in.StartOn, in.EMI, s.clock.Now())
}
