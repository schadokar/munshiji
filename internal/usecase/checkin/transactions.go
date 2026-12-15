package checkin

import (
	"context"
	"fmt"
	"slices"

	"github.com/schadokar/munshiji/internal/models"
)

// categoryTypes maps every active category to its type, for the expense-category rule.
func (s *Service) categoryTypes(ctx context.Context) (map[models.ID]string, error) {
	cats, err := s.categories.ListCategories(ctx, "", false)
	if err != nil {
		return nil, err
	}
	out := map[models.ID]string{}
	for _, c := range cats {
		out[c.ID] = c.Type
	}
	return out, nil
}

// GetTransaction returns ErrNotFound for a transaction outside the Scope.
func (s *Service) GetTransaction(ctx context.Context, scope models.Scope, id models.ID) (models.Transaction, error) {
	t, err := s.store.GetTransaction(ctx, id)
	if err != nil {
		return t, err
	}
	if !slices.Contains(scope.IDs(), t.ProfileID) {
		return models.Transaction{}, fmt.Errorf("transaction: %w", models.ErrNotFound)
	}
	return t, nil
}

// AddTransaction saves a dated transaction of t.ProfileID on any day (D-083).
func (s *Service) AddTransaction(ctx context.Context, t models.Transaction) (models.Transaction, error) {
	t.ID = ""
	return s.saveTransaction(ctx, t)
}

// EditTransaction replaces a transaction's content; its profile never changes.
func (s *Service) EditTransaction(ctx context.Context, scope models.Scope, id models.ID, t models.Transaction) (models.Transaction, error) {
	old, err := s.GetTransaction(ctx, scope, id)
	if err != nil {
		return t, err
	}
	t.ID, t.ProfileID = id, old.ProfileID
	return s.saveTransaction(ctx, t)
}

func (s *Service) saveTransaction(ctx context.Context, t models.Transaction) (models.Transaction, error) {
	p, err := s.profiles.GetProfile(ctx, t.ProfileID)
	if err != nil {
		return t, err
	}
	if p.Archived {
		return t, invalid("profile %q is archived", p.Name)
	}
	catType, err := s.categoryTypes(ctx)
	if err != nil {
		return t, err
	}
	if err := s.checkTransaction(ctx, &t, catType); err != nil {
		return t, err
	}
	return t, s.store.SaveTransaction(ctx, t, s.clock.Now())
}

func (s *Service) DeleteTransaction(ctx context.Context, scope models.Scope, id models.ID) error {
	if _, err := s.GetTransaction(ctx, scope, id); err != nil {
		return err
	}
	return s.store.DeleteTransaction(ctx, id)
}

// Transactions lists the Scope's transactions by date, whatever check-in period they fall in.
func (s *Service) Transactions(ctx context.Context, scope models.Scope) ([]models.Transaction, error) {
	return s.store.ListTransactions(ctx, scope)
}
