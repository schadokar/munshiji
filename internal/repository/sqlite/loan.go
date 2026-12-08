package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/loan"
)

var _ loan.Store = (*LoanStore)(nil)

type LoanStore struct{ db *sql.DB }

func NewLoanStore(db *sql.DB) *LoanStore { return &LoanStore{db} }

func (s *LoanStore) GetLoan(ctx context.Context, id models.ID) (models.Loan, error) {
	q := gen.New(s.db)
	d, err := q.GetLoanDetails(ctx, string(id))
	if err != nil {
		return models.Loan{}, notFound(err, "loan")
	}
	acc, err := (&LedgerStore{s.db}).GetAccount(ctx, id)
	if err != nil {
		return models.Loan{}, err
	}
	rates, err := q.ListLoanRates(ctx, string(id))
	if err != nil {
		return models.Loan{}, err
	}
	l := models.Loan{Account: acc, Principal: d.Principal, TenureMonths: int(d.TenureMonths), StartOn: d.StartOn, EMI: d.Emi}
	for _, r := range rates {
		l.Rates = append(l.Rates, models.LoanRate{EffectiveFrom: r.EffectiveFrom, AnnualRatePPM: r.AnnualRatePpm})
	}
	return l, nil
}

func (s *LoanStore) LoanIDs(ctx context.Context, scope models.Scope) ([]models.ID, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListLoanIDsByProfiles(ctx, args)
	out := make([]models.ID, len(rows))
	for i, r := range rows {
		out[i] = models.ID(r)
	}
	return out, err
}

func (s *LoanStore) AddRate(ctx context.Context, id models.ID, from string, ppm int64, now time.Time) error {
	err := gen.New(s.db).InsertLoanRate(ctx, gen.InsertLoanRateParams{AccountID: string(id), EffectiveFrom: from, AnnualRatePpm: ppm, CreatedAt: ts(now)})
	if isUnique(err) {
		return fmt.Errorf("a rate from %s already exists: %w", from, models.ErrConflict)
	}
	return err
}

func (s *LoanStore) UpdateTerms(ctx context.Context, id models.ID, principal int64, tenure int, startOn string, emi int64, now time.Time) error {
	n, err := gen.New(s.db).UpdateLoanDetails(ctx, gen.UpdateLoanDetailsParams{Principal: principal, TenureMonths: int64(tenure), StartOn: startOn, Emi: emi, UpdatedAt: ts(now), AccountID: string(id)})
	return one(n, err, "loan")
}
