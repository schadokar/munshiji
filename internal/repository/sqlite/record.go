package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/record"
)

var _ record.Store = (*RecordStore)(nil)

type RecordStore struct{ db *sql.DB }

func NewRecordStore(db *sql.DB) *RecordStore { return &RecordStore{db} }

func (s *RecordStore) List(ctx context.Context, accountID models.ID) ([]models.Entry, error) {
	rows, err := gen.New(s.db).ListAccountEntries(ctx, string(accountID))
	out := make([]models.Entry, len(rows))
	for i, r := range rows {
		out[i] = models.Entry{ID: models.ID(r.ID), AccountID: models.ID(r.AccountID), OnDate: r.OnDate.String, Type: r.Type,
			Amount: r.Amount, Quantity: r.Quantity.Int64, UnitPrice: r.UnitPrice.Int64, Note: r.Note.String}
	}
	return out, err
}

func insertEntry(ctx context.Context, q *gen.Queries, e models.Entry, now time.Time) error {
	return q.InsertAccountEntry(ctx, gen.InsertAccountEntryParams{ID: string(e.ID), AccountID: string(e.AccountID), OnDate: nullable(e.OnDate),
		Type: e.Type, Amount: e.Amount, Quantity: nullInt(e.Quantity), UnitPrice: nullInt(e.UnitPrice), Note: nullable(e.Note), CreatedAt: ts(now), UpdatedAt: ts(now)})
}

func (s *RecordStore) Add(ctx context.Context, e models.Entry, now time.Time) error {
	return insertEntry(ctx, gen.New(s.db), e, now)
}

func (s *RecordStore) Delete(ctx context.Context, accountID, id models.ID) error {
	n, err := gen.New(s.db).DeleteAccountEntry(ctx, gen.DeleteAccountEntryParams{ID: string(id), AccountID: string(accountID)})
	return one(n, err, "record")
}

func (s *RecordStore) Replace(ctx context.Context, accountID models.ID, typ string, e *models.Entry, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	if err := q.DeleteAccountEntriesByType(ctx, gen.DeleteAccountEntriesByTypeParams{AccountID: string(accountID), Type: typ}); err != nil {
		return err
	}
	if e != nil {
		if err := insertEntry(ctx, q, *e, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}
