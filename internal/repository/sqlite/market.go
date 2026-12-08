package sqlite

import (
	"context"
	"database/sql"

	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/market"
)

var _ market.KindsInUse = (*KindsStore)(nil)

type KindsStore struct{ db *sql.DB }

func NewKindsStore(db *sql.DB) *KindsStore { return &KindsStore{db} }

// KindsInUse lists the account kinds in use; the market service refuses overlays that remove them.
func (s *KindsStore) KindsInUse(ctx context.Context) ([]string, error) {
	return gen.New(s.db).ListKindsInUse(ctx)
}
