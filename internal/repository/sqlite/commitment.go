package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/commitment"
)

var _ commitment.Store = (*CommitmentStore)(nil)

type CommitmentStore struct{ db *sql.DB }

func NewCommitmentStore(db *sql.DB) *CommitmentStore { return &CommitmentStore{db} }

func toCommitment(r gen.Commitment) models.Commitment {
	return models.Commitment{ID: models.ID(r.ID), ProfileID: models.ID(r.ProfileID), Name: r.Name, Amount: r.Amount, AccountID: models.ID(r.AccountID.String),
		DueDay: int(r.DueDay), Payment: r.Payment, Frequency: r.Frequency, DueMonth: int(r.DueMonth.Int64), DueOn: r.DueOn.String,
		Autopay: r.Autopay == 1, Type: r.Type, Active: r.Active == 1}
}

func (s *CommitmentStore) CreateCommitment(ctx context.Context, c models.Commitment, now time.Time) error {
	return gen.New(s.db).InsertCommitment(ctx, gen.InsertCommitmentParams{ID: string(c.ID), ProfileID: string(c.ProfileID), Name: c.Name, Amount: c.Amount,
		AccountID: nullable(string(c.AccountID)), DueDay: int64(c.DueDay), Payment: c.Payment, Frequency: c.Frequency, DueMonth: nullInt(int64(c.DueMonth)), DueOn: nullable(c.DueOn),
		Autopay: flag(c.Autopay), Type: c.Type, Active: flag(c.Active), CreatedAt: ts(now), UpdatedAt: ts(now)})
}

func (s *CommitmentStore) ReplaceCommitment(ctx context.Context, c models.Commitment, now time.Time) error {
	n, err := gen.New(s.db).UpdateCommitment(ctx, gen.UpdateCommitmentParams{Name: c.Name, Amount: c.Amount, AccountID: nullable(string(c.AccountID)),
		DueDay: int64(c.DueDay), Payment: c.Payment, Frequency: c.Frequency, DueMonth: nullInt(int64(c.DueMonth)), DueOn: nullable(c.DueOn),
		Autopay: flag(c.Autopay), Type: c.Type, Active: flag(c.Active), UpdatedAt: ts(now), ID: string(c.ID)})
	return one(n, err, "commitment")
}

func (s *CommitmentStore) DeleteCommitment(ctx context.Context, id models.ID) error {
	n, err := gen.New(s.db).DeleteCommitment(ctx, string(id))
	return one(n, err, "commitment")
}

func (s *CommitmentStore) GetCommitment(ctx context.Context, id models.ID) (models.Commitment, error) {
	r, err := gen.New(s.db).GetCommitment(ctx, string(id))
	if err != nil {
		return models.Commitment{}, notFound(err, "commitment")
	}
	return toCommitment(r), nil
}

func (s *CommitmentStore) ListCommitments(ctx context.Context, scope models.Scope) ([]models.Commitment, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListCommitmentsByProfiles(ctx, args)
	out := make([]models.Commitment, len(rows))
	for i, r := range rows {
		out[i] = toCommitment(r)
	}
	return out, err
}
