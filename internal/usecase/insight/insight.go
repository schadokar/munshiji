// Package insight holds the editable assumptions and emergency-fund picks behind the Insights page (D-130).
package insight

import (
	"context"
	"fmt"

	"github.com/schadokar/munshiji/internal/models"
)

type Store interface {
	Assumptions(ctx context.Context) (models.Assumptions, error)
	SetAssumptions(ctx context.Context, a models.Assumptions) error // all seven in one transaction
	// EmergencyAccounts returns the picked, non-archived accounts of the Scope's profiles.
	EmergencyAccounts(ctx context.Context, scope models.Scope) ([]models.ID, error)
	// ReplaceEmergencyAccounts swaps the picks of the Scope's profiles only.
	ReplaceEmergencyAccounts(ctx context.Context, scope models.Scope, ids []models.ID) error
}

type Service struct {
	store       Store
	commitments Commitments
	ledger      Ledger
	loans       Loans
	report      Report
	packs       Packs
	clock       models.Clock
}

func New(store Store, c Commitments, l Ledger, loans Loans, r Report, p Packs, clk models.Clock) *Service {
	return &Service{store, c, l, loans, r, p, clk}
}

// SetAssumptions validates the whole set (the page saves all seven together) and stores it.
func (s *Service) SetAssumptions(ctx context.Context, a models.Assumptions) error {
	for _, f := range []struct {
		name   string
		v      int64
		lo, hi int64
	}{
		{"emergency_months_min", a.EmergencyMonthsMin, 1, 60},
		{"emergency_months_ideal", a.EmergencyMonthsIdeal, 1, 60},
		{"emi_income_max_bp", a.EMIIncomeMaxBP, 0, 10000},
		{"savings_rate_min_bp", a.SavingsRateMinBP, 0, 10000},
		{"debt_assets_max_bp", a.DebtAssetsMaxBP, 0, 10000},
		{"inflation_ppm", a.InflationPPM, 0, 500000},
		{"expected_return_ppm", a.ExpectedReturnPPM, 0, 500000},
	} {
		if f.v < f.lo || f.v > f.hi {
			return fmt.Errorf("%s must be %d to %d: %w", f.name, f.lo, f.hi, models.ErrInvalid)
		}
	}
	if a.EmergencyMonthsIdeal < a.EmergencyMonthsMin {
		return fmt.Errorf("ideal months must be at least min months: %w", models.ErrInvalid)
	}
	return s.store.SetAssumptions(ctx, a)
}

func (s *Service) Assumptions(ctx context.Context) (models.Assumptions, error) {
	return s.store.Assumptions(ctx)
}

// EmergencyAccounts are the Scope's picked accounts.
func (s *Service) EmergencyAccounts(ctx context.Context, scope models.Scope) ([]models.ID, error) {
	return s.store.EmergencyAccounts(ctx, scope)
}

// SetEmergencyAccounts replaces the Scope's picks; an account that is not an active asset of the Scope is ErrInvalid.
func (s *Service) SetEmergencyAccounts(ctx context.Context, scope models.Scope, ids []models.ID) error {
	return s.store.ReplaceEmergencyAccounts(ctx, scope, ids)
}
