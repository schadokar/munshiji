package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/insight"
)

var _ insight.Store = (*InsightStore)(nil)

type InsightStore struct{ db *sql.DB }

func NewInsightStore(db *sql.DB) *InsightStore { return &InsightStore{db} }

// assumptionFields maps each stored key to its field.
func assumptionFields(a *models.Assumptions) map[string]*int64 {
	return map[string]*int64{
		"emergency_months_min": &a.EmergencyMonthsMin, "emergency_months_ideal": &a.EmergencyMonthsIdeal,
		"emi_income_max_bp": &a.EMIIncomeMaxBP, "savings_rate_min_bp": &a.SavingsRateMinBP,
		"debt_assets_max_bp": &a.DebtAssetsMaxBP, "inflation_ppm": &a.InflationPPM, "expected_return_ppm": &a.ExpectedReturnPPM,
	}
}

func (s *InsightStore) Assumptions(ctx context.Context) (models.Assumptions, error) {
	rows, err := gen.New(s.db).ListInsightAssumptions(ctx)
	if err != nil {
		return models.Assumptions{}, err
	}
	var a models.Assumptions
	dst := assumptionFields(&a)
	for _, r := range rows {
		if p, ok := dst[r.Key]; ok {
			*p = r.Value
		}
	}
	return a, nil
}

func (s *InsightStore) SetAssumptions(ctx context.Context, a models.Assumptions) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	for key, v := range assumptionFields(&a) {
		if err := q.SetInsightAssumption(ctx, gen.SetInsightAssumptionParams{Value: *v, Key: key}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func profileArgs(scope models.Scope) []string {
	ids := scope.IDs()
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func (s *InsightStore) EmergencyAccounts(ctx context.Context, scope models.Scope) ([]models.ID, error) {
	rows, err := gen.New(s.db).ListEmergencyAccounts(ctx, profileArgs(scope))
	if err != nil {
		return nil, err
	}
	out := make([]models.ID, len(rows))
	for i, r := range rows {
		out[i] = models.ID(r)
	}
	return out, nil
}

func (s *InsightStore) ReplaceEmergencyAccounts(ctx context.Context, scope models.Scope, ids []models.ID) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	if err := q.DeleteEmergencyAccounts(ctx, profileArgs(scope)); err != nil {
		return err
	}
	for _, id := range ids {
		n, err := q.InsertEmergencyAccount(ctx, gen.InsertEmergencyAccountParams{ID: string(id), ProfileIds: profileArgs(scope)})
		if err != nil {
			return err
		}
		if n == 0 { // not an active asset account of the Scope
			return fmt.Errorf("account %s cannot be an emergency account: %w", id, models.ErrInvalid)
		}
	}
	return tx.Commit()
}
