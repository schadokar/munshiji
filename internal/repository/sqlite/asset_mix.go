package sqlite

import (
	"context"
	"database/sql"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
)

var _ assetmix.Store = (*AssetMixStore)(nil)

type AssetMixStore struct{ db *sql.DB }

func NewAssetMixStore(db *sql.DB) *AssetMixStore { return &AssetMixStore{db} }

func (s *AssetMixStore) ListAssetMix(ctx context.Context, scope models.Scope) (map[models.ID][]models.AssetShare, error) {
	ids := scope.IDs()
	args := make([]string, len(ids))
	for i, id := range ids {
		args[i] = string(id)
	}
	rows, err := gen.New(s.db).ListAssetMix(ctx, args)
	if err != nil {
		return nil, err
	}
	out := map[models.ID][]models.AssetShare{}
	for _, r := range rows {
		id := models.ID(r.AccountID)
		out[id] = append(out[id], models.AssetShare{AssetClass: r.AssetClass, ShareBP: r.ShareBp})
	}
	return out, nil
}

// SetAssetMix replaces the account's rows in one transaction; no shares clears them.
func (s *AssetMixStore) SetAssetMix(ctx context.Context, accountID models.ID, shares []models.AssetShare) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	if err := q.DeleteAssetMix(ctx, string(accountID)); err != nil {
		return err
	}
	for _, sh := range shares {
		if err := q.InsertAssetMix(ctx, gen.InsertAssetMixParams{AccountID: string(accountID), AssetClass: sh.AssetClass, ShareBp: sh.ShareBP}); err != nil {
			return err
		}
	}
	return tx.Commit()
}
