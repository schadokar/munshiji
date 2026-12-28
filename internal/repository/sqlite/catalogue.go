package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/catalogue"
)

var _ catalogue.Store = (*CatalogueStore)(nil)

type CatalogueStore struct{ db *sql.DB }

func NewCatalogueStore(db *sql.DB) *CatalogueStore { return &CatalogueStore{db} }

func (s *CatalogueStore) Version(ctx context.Context) (string, error) {
	v, err := gen.New(s.db).GetCatalogueVersion(ctx)
	if err == sql.ErrNoRows {
		return "", fmt.Errorf("household row missing (setup not done): %w", models.ErrNotFound)
	}
	return v.String, err
}

func (s *CatalogueStore) Apply(ctx context.Context, snap models.CatalogueSnapshot, now time.Time) error {
	q, err := gen.Prepare(ctx, s.db)
	if err != nil {
		return err
	}
	defer q.Close()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q = q.WithTx(tx)

	ts := now.UTC().Format(time.RFC3339)
	for _, it := range snap.Items {
		err := q.UpsertCatalogueItem(ctx, gen.UpsertCatalogueItemParams{
			ID: it.ID, Market: it.Market, Type: it.Type, Code: it.Code,
			Isin: nullable(it.ISIN), Name: it.Name, NameLc: strings.ToLower(it.Name), Extra: nullable(it.Extra),
			SchemeType: nullable(it.SchemeType), Category: nullable(it.Category),
			Version: snap.Version, CreatedAt: ts, UpdatedAt: ts,
		})
		if err != nil {
			return fmt.Errorf("upsert %s: %w", it.ID, err)
		}
	}
	if err := q.DeactivateStaleCatalogue(ctx, gen.DeactivateStaleCatalogueParams{UpdatedAt: ts, Market: snap.Market, Version: snap.Version}); err != nil {
		return err
	}
	n, err := q.SetCatalogueVersion(ctx, gen.SetCatalogueVersionParams{CatalogueVersion: nullable(snap.Version), UpdatedAt: ts})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("household row missing (setup not done): %w", models.ErrNotFound)
	}
	return tx.Commit()
}

// Search is hand-written: the number of LIKE terms varies, which sqlc cannot express.
func (s *CatalogueStore) Search(ctx context.Context, market, typ string, words []string, limit int) ([]models.CatalogueItem, error) {
	query := `SELECT id, market, type, code, isin, name, extra, active FROM catalogue_items WHERE market = ? AND type = ? AND active = 1`
	args := []any{market, typ}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	for _, w := range words {
		query += ` AND name_lc LIKE ? ESCAPE '\'`
		args = append(args, "%"+esc.Replace(w)+"%")
	}
	query += ` ORDER BY name, code LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.CatalogueItem
	for rows.Next() {
		var it models.CatalogueItem
		var isin, extra sql.NullString
		if err := rows.Scan(&it.ID, &it.Market, &it.Type, &it.Code, &isin, &it.Name, &extra, &it.Active); err != nil {
			return nil, err
		}
		it.ISIN, it.Extra = isin.String, extra.String
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddUser inserts a user row; ok is false when an active row of the type already has the name.
func (s *CatalogueStore) AddUser(ctx context.Context, market, typ, name string, now time.Time) (models.CatalogueItem, bool, error) {
	code := "u-" + string(models.NewID())
	it := models.CatalogueItem{ID: market + ":" + typ + ":" + code, Market: market, Type: typ, Code: code, Name: name, Active: true}
	n, err := gen.New(s.db).InsertUserCatalogueItem(ctx, gen.InsertUserCatalogueItemParams{
		ID: it.ID, Market: market, Type: typ, Code: code, Name: name, NameLc: strings.ToLower(name), Ts: now.UTC().Format(time.RFC3339),
	})
	return it, n == 1, err
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// Item returns one catalogue row, active or not.
func (s *CatalogueStore) Item(ctx context.Context, id string) (models.CatalogueItem, error) {
	r, err := gen.New(s.db).GetCatalogueItem(ctx, id)
	if err != nil {
		return models.CatalogueItem{}, notFound(err, "catalogue item")
	}
	return models.CatalogueItem{ID: r.ID, Market: r.Market, Type: r.Type, Code: r.Code, ISIN: r.Isin.String,
		Name: r.Name, Extra: r.Extra.String, SchemeType: r.SchemeType.String, Category: r.Category.String, Active: r.Active == 1}, nil
}
