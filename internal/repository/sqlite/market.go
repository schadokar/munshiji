package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/kinds"
	"github.com/schadokar/munshiji/internal/usecase/market"
)

var (
	_ market.KindStore = (*KindsStore)(nil)
	_ kinds.Store      = (*KindsStore)(nil)
)

type KindsStore struct{ db *sql.DB }

func NewKindsStore(db *sql.DB) *KindsStore { return &KindsStore{db} }

// KindsInUse lists the account kinds in use; the market service refuses to load when one is missing from the table.
func (s *KindsStore) KindsInUse(ctx context.Context) ([]string, error) {
	return gen.New(s.db).ListKindsInUse(ctx)
}

func toKind(r gen.Kind) models.Kind {
	return models.Kind{ID: r.ID, Label: r.Label, Nature: r.Nature, Class: r.Class, AssetClass: r.AssetClass.String,
		Catalogue: r.Catalogue.String, RequiresParent: r.RequiresParent.String, Source: r.Source, Archived: r.ArchivedAt.Valid}
}

// ListKinds returns active and archived kinds, pack rows first in pack order.
func (s *KindsStore) ListKinds(ctx context.Context) ([]models.Kind, error) {
	rows, err := gen.New(s.db).ListKinds(ctx)
	out := make([]models.Kind, len(rows))
	for i, r := range rows {
		out[i] = toKind(r)
	}
	return out, err
}

// SeedPackKinds upserts the pack's kinds as source 'pack' and archives pack rows that left the pack (D-147).
// Rows that already match are left alone, so a restart does not touch updated_at. A user row with a
// pack kind's id is never overwritten; that is an error.
func (s *KindsStore) SeedPackKinds(ctx context.Context, pack []models.Kind, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	rows, err := q.ListKinds(ctx)
	if err != nil {
		return err
	}
	have := map[string]models.Kind{}
	for _, r := range rows {
		have[r.ID] = toKind(r)
	}
	for _, k := range pack {
		k.Source = "pack"
		switch h, ok := have[k.ID]; {
		case ok && h.Source == "user":
			return fmt.Errorf("kind id %q is used by a custom kind: %w", k.ID, models.ErrConflict)
		case ok && h == k:
			continue
		}
		if err := q.UpsertPackKind(ctx, gen.UpsertPackKindParams{ID: k.ID, Label: k.Label, Nature: k.Nature, Class: k.Class,
			AssetClass: nullable(k.AssetClass), Catalogue: nullable(k.Catalogue), RequiresParent: nullable(k.RequiresParent), CreatedAt: ts(now)}); err != nil {
			return err
		}
	}
	for _, h := range have {
		if h.Source == "pack" && !h.Archived && !slices.ContainsFunc(pack, func(k models.Kind) bool { return k.ID == h.ID }) {
			if _, err := q.SetKindArchivedAt(ctx, gen.SetKindArchivedAtParams{ArchivedAt: archivedAt(true, now), UpdatedAt: ts(now), ID: h.ID}); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *KindsStore) CreateKind(ctx context.Context, k models.Kind, now time.Time) error {
	return gen.New(s.db).InsertUserKind(ctx, gen.InsertUserKindParams{ID: k.ID, Label: k.Label, Nature: k.Nature, Class: k.Class,
		AssetClass: nullable(k.AssetClass), CreatedAt: ts(now)})
}

func (s *KindsStore) UpdateKind(ctx context.Context, k models.Kind, now time.Time) error {
	n, err := gen.New(s.db).UpdateUserKind(ctx, gen.UpdateUserKindParams{Label: k.Label, Nature: k.Nature, Class: k.Class,
		AssetClass: nullable(k.AssetClass), UpdatedAt: ts(now), ID: k.ID})
	return one(n, err, "kind")
}

func (s *KindsStore) SetKindArchived(ctx context.Context, id string, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetKindArchivedAt(ctx, gen.SetKindArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: id})
	return one(n, err, "kind")
}

func (s *KindsStore) DeleteKind(ctx context.Context, id string) error {
	n, err := gen.New(s.db).DeleteUserKind(ctx, id)
	return one(n, err, "kind")
}

// AccountsOfKind counts the accounts of a kind, archived ones too.
func (s *KindsStore) AccountsOfKind(ctx context.Context, id string) (int, error) {
	n, err := gen.New(s.db).CountAccountsOfKind(ctx, id)
	return int(n), err
}
