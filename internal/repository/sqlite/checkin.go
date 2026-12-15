package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

var _ checkin.Store = (*CheckinStore)(nil)

type CheckinStore struct{ db *sql.DB }

func NewCheckinStore(db *sql.DB) *CheckinStore { return &CheckinStore{db} }

func nullInt(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v != 0} }

func nullPtr(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func ptr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

// insert writes the check-in row and its lines using q (a transaction's queries). Transactions are
// separate rows (D-083): see saveTransactions.
func insert(ctx context.Context, q *gen.Queries, c models.Checkin, createdAt, updatedAt string) error {
	err := q.InsertCheckin(ctx, gen.InsertCheckinParams{ID: string(c.ID), ProfileID: string(c.ProfileID), CheckedOn: c.CheckedOn,
		Note: nullable(c.Note), CreatedAt: createdAt, UpdatedAt: updatedAt})
	if isUnique(err) {
		return fmt.Errorf("profile already has a check-in in %s: %w", c.CheckedOn[:7], models.ErrConflict)
	} else if err != nil {
		return err
	}
	for _, b := range c.Balances {
		if err := q.InsertBalance(ctx, gen.InsertBalanceParams{CheckinID: string(c.ID), AccountID: string(b.AccountID), Balance: b.Amount, Invested: nullPtr(b.Invested)}); err != nil {
			return err
		}
	}
	for _, l := range c.Income {
		if err := q.InsertIncome(ctx, gen.InsertIncomeParams{CheckinID: string(c.ID), CategoryID: string(l.CategoryID), Amount: l.Amount}); err != nil {
			return err
		}
	}
	for _, x := range c.Contributions {
		if err := q.InsertContribution(ctx, gen.InsertContributionParams{ID: string(x.ID), CheckinID: string(c.ID), AccountID: string(x.AccountID), Amount: x.Amount, PaidOn: x.PaidOn}); err != nil {
			return err
		}
	}
	for _, r := range c.FXRates {
		if err := q.InsertFxRate(ctx, gen.InsertFxRateParams{CheckinID: string(c.ID), Currency: string(r.Currency), RateMicros: r.RateMicros}); err != nil {
			return err
		}
	}
	return nil
}

// saveTransactions deletes the dropped rows and writes the posted ones, in the same database transaction.
func saveTransactions(ctx context.Context, q *gen.Queries, c models.Checkin, drop []models.ID, now time.Time) error {
	for _, id := range drop {
		if _, err := q.DeleteTransaction(ctx, string(id)); err != nil {
			return err
		}
	}
	for _, t := range c.Transactions {
		if err := upsertTransaction(ctx, q, t, ts(now)); err != nil {
			return err
		}
	}
	return nil
}

func upsertTransaction(ctx context.Context, q *gen.Queries, t models.Transaction, at string) error {
	return q.UpsertTransaction(ctx, gen.UpsertTransactionParams{ID: string(t.ID), ProfileID: string(t.ProfileID), OccurredOn: t.OccurredOn,
		FromAccountID: nullable(string(t.FromAccountID)), ToAccountID: nullable(string(t.ToAccountID)),
		FromAmount: nullInt(t.FromAmount), ToAmount: nullInt(t.ToAmount), CategoryID: nullable(string(t.CategoryID)),
		Note: nullable(t.Note), CreatedAt: at, UpdatedAt: at})
}

func (s *CheckinStore) CreateCheckin(ctx context.Context, c models.Checkin, drop []models.ID, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	if err := insert(ctx, q, c, ts(now), ts(now)); err != nil {
		return err
	}
	if err := saveTransactions(ctx, q, c, drop, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *CheckinStore) ReplaceCheckin(ctx context.Context, c models.Checkin, drop []models.ID, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	old, err := q.GetCheckin(ctx, string(c.ID))
	if err != nil {
		return notFound(err, "check-in")
	}
	// Delete (lines cascade) and write again with the same id and created_at.
	if _, err := q.DeleteCheckin(ctx, string(c.ID)); err != nil {
		return err
	}
	if err := insert(ctx, q, c, old.CreatedAt, ts(now)); err != nil {
		return err
	}
	if err := saveTransactions(ctx, q, c, drop, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *CheckinStore) DeleteCheckin(ctx context.Context, id models.ID) error {
	n, err := gen.New(s.db).DeleteCheckin(ctx, string(id))
	return one(n, err, "check-in")
}

// load fills a check-in's lines.
func (s *CheckinStore) load(ctx context.Context, c models.Checkin) (models.Checkin, error) {
	q, id := gen.New(s.db), string(c.ID)
	bs, err := q.ListBalances(ctx, id)
	if err != nil {
		return c, err
	}
	for _, b := range bs {
		c.Balances = append(c.Balances, models.CheckinBalance{AccountID: models.ID(b.AccountID), Amount: b.Balance, Invested: ptr(b.Invested)})
	}
	is, err := q.ListIncome(ctx, id)
	if err != nil {
		return c, err
	}
	for _, l := range is {
		c.Income = append(c.Income, models.IncomeLine{CategoryID: models.ID(l.CategoryID), Amount: l.Amount})
	}
	cs, err := q.ListContributions(ctx, id)
	if err != nil {
		return c, err
	}
	for _, x := range cs {
		c.Contributions = append(c.Contributions, models.Contribution{ID: models.ID(x.ID), AccountID: models.ID(x.AccountID), Amount: x.Amount, PaidOn: x.PaidOn})
	}
	rs, err := q.ListFxRates(ctx, id)
	if err != nil {
		return c, err
	}
	for _, r := range rs {
		c.FXRates = append(c.FXRates, models.FXRate{Currency: models.Currency(r.Currency), RateMicros: r.RateMicros})
	}
	// Transactions: the profile's rows dated after the previous check-in, up to this one (D-083).
	// The first check-in is the baseline and counts none.
	prev, err := q.PreviousCheckin(ctx, gen.PreviousCheckinParams{ProfileID: string(c.ProfileID), CheckedOn: c.CheckedOn, ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	} else if err != nil {
		return c, err
	}
	rows, err := q.ListTransactionsBetween(ctx, gen.ListTransactionsBetweenParams{ProfileID: string(c.ProfileID), OccurredOn: prev.CheckedOn, OccurredOn_2: c.CheckedOn})
	if err != nil {
		return c, err
	}
	for _, r := range rows {
		c.Transactions = append(c.Transactions, txOf(gen.GetTransactionRow(r)))
	}
	return c, nil
}

func head(id, profile, on string, note sql.NullString) models.Checkin {
	return models.Checkin{ID: models.ID(id), ProfileID: models.ID(profile), CheckedOn: on, Note: note.String}
}

func (s *CheckinStore) GetCheckin(ctx context.Context, id models.ID) (models.Checkin, error) {
	r, err := gen.New(s.db).GetCheckin(ctx, string(id))
	if err != nil {
		return models.Checkin{}, notFound(err, "check-in")
	}
	return s.load(ctx, head(r.ID, r.ProfileID, r.CheckedOn, r.Note))
}

func (s *CheckinStore) ListCheckins(ctx context.Context, scope models.Scope, from, to string) ([]models.Checkin, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	if from == "" {
		from = "0000-01-01"
	}
	if to == "" {
		to = "9999-12-31"
	}
	rows, err := gen.New(s.db).ListCheckinsByProfiles(ctx, gen.ListCheckinsByProfilesParams{ProfileIds: args, CheckedOn: from, CheckedOn_2: to})
	if err != nil {
		return nil, err
	}
	out := make([]models.Checkin, len(rows))
	for i, r := range rows {
		if out[i], err = s.load(ctx, head(r.ID, r.ProfileID, r.CheckedOn, r.Note)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *CheckinStore) PreviousCheckin(ctx context.Context, profile models.ID, before string, excludeID models.ID) (models.Checkin, error) {
	r, err := gen.New(s.db).PreviousCheckin(ctx, gen.PreviousCheckinParams{ProfileID: string(profile), CheckedOn: before, ID: string(excludeID)})
	if err != nil {
		return models.Checkin{}, notFound(err, "previous check-in")
	}
	return s.load(ctx, head(r.ID, r.ProfileID, r.CheckedOn, r.Note))
}

func txOf(r gen.GetTransactionRow) models.Transaction {
	return models.Transaction{ID: models.ID(r.ID), ProfileID: models.ID(r.ProfileID), OccurredOn: r.OccurredOn,
		FromAccountID: models.ID(r.FromAccountID.String), ToAccountID: models.ID(r.ToAccountID.String),
		FromAmount: r.FromAmount.Int64, ToAmount: r.ToAmount.Int64, CategoryID: models.ID(r.CategoryID.String), Note: r.Note.String}
}

func (s *CheckinStore) GetTransaction(ctx context.Context, id models.ID) (models.Transaction, error) {
	r, err := gen.New(s.db).GetTransaction(ctx, string(id))
	if err != nil {
		return models.Transaction{}, notFound(err, "transaction")
	}
	return txOf(r), nil
}

func (s *CheckinStore) SaveTransaction(ctx context.Context, t models.Transaction, now time.Time) error {
	return upsertTransaction(ctx, gen.New(s.db), t, ts(now))
}

func (s *CheckinStore) DeleteTransaction(ctx context.Context, id models.ID) error {
	n, err := gen.New(s.db).DeleteTransaction(ctx, string(id))
	return one(n, err, "transaction")
}

func (s *CheckinStore) ListTransactions(ctx context.Context, scope models.Scope) ([]models.Transaction, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListTransactionsByProfiles(ctx, args)
	if err != nil {
		return nil, err
	}
	out := make([]models.Transaction, len(rows))
	for i, r := range rows {
		out[i] = txOf(gen.GetTransactionRow(r))
	}
	return out, nil
}
