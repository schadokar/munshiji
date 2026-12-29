package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/household"
)

var (
	_ household.ProfileStore = (*ProfileStore)(nil)
	_ household.TagStore     = (*TagStore)(nil)
)

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// archivedAt is NULL when the row is active.
func archivedAt(archived bool, now time.Time) sql.NullString {
	return sql.NullString{String: ts(now), Valid: archived}
}

// one turns "rows affected" into ErrNotFound when no row matched; err comes from the query.
func one(n int64, err error, what string) error {
	if err != nil {
		if isUnique(err) {
			return fmt.Errorf("%s name already exists: %w", what, models.ErrConflict)
		}
		return err
	}
	if n == 0 {
		return fmt.Errorf("%s: %w", what, models.ErrNotFound)
	}
	return nil
}

// ---- profiles ----

type ProfileStore struct{ db *sql.DB }

func NewProfileStore(db *sql.DB) *ProfileStore { return &ProfileStore{db} }

func toProfile(r gen.Profile) models.Profile {
	p := models.Profile{ID: models.ID(r.ID), Name: r.Name, Archived: r.ArchivedAt.Valid, InHousehold: r.InHousehold == 1}
	if r.ArchivedAt.Valid {
		p.ArchivedAt = parseTS(r.ArchivedAt.String)
	}
	return p
}

func (s *ProfileStore) ListProfiles(ctx context.Context, includeArchived bool) ([]models.Profile, error) {
	rows, err := gen.New(s.db).ListProfiles(ctx, flag(includeArchived))
	out := make([]models.Profile, len(rows))
	for i, r := range rows {
		out[i] = toProfile(r)
	}
	return out, err
}

func (s *ProfileStore) GetProfile(ctx context.Context, id models.ID) (models.Profile, error) {
	r, err := gen.New(s.db).GetProfile(ctx, string(id))
	if err != nil {
		return models.Profile{}, notFound(err, "profile")
	}
	return toProfile(r), nil
}

func (s *ProfileStore) CreateProfile(ctx context.Context, p models.Profile, now time.Time) error {
	err := gen.New(s.db).InsertProfile(ctx, gen.InsertProfileParams{ID: string(p.ID), Name: p.Name, CreatedAt: ts(now), UpdatedAt: ts(now)})
	return one(1, err, "profile")
}

func (s *ProfileStore) RenameProfile(ctx context.Context, id models.ID, name string, now time.Time) error {
	n, err := gen.New(s.db).RenameProfile(ctx, gen.RenameProfileParams{Name: name, UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "profile")
}

func (s *ProfileStore) SetProfileInHousehold(ctx context.Context, id models.ID, in bool, now time.Time) error {
	n, err := gen.New(s.db).SetProfileInHousehold(ctx, gen.SetProfileInHouseholdParams{InHousehold: flag(in), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "profile")
}

func (s *ProfileStore) SetProfileArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetProfileArchivedAt(ctx, gen.SetProfileArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "profile")
}

// ---- tags ----

type TagStore struct{ db *sql.DB }

func NewTagStore(db *sql.DB) *TagStore { return &TagStore{db} }

// EnsureTags adds each name unless a tag, active or archived, has it already (case-insensitive) (D-071).
func (s *TagStore) EnsureTags(ctx context.Context, names []string, now time.Time) error {
	return ensureTags(ctx, s.db, names, now)
}

func (s *TagStore) ListTags(ctx context.Context, includeArchived bool) ([]models.Tag, error) {
	rows, err := gen.New(s.db).ListTags(ctx, flag(includeArchived))
	out := make([]models.Tag, len(rows))
	for i, r := range rows {
		out[i] = models.Tag{ID: models.ID(r.ID), Name: r.Name, Archived: r.ArchivedAt.Valid}
	}
	return out, err
}

func (s *TagStore) CreateTag(ctx context.Context, t models.Tag, now time.Time) error {
	err := gen.New(s.db).InsertTag(ctx, gen.InsertTagParams{ID: string(t.ID), Name: t.Name, CreatedAt: ts(now), UpdatedAt: ts(now)})
	return one(1, err, "tag")
}

func (s *TagStore) RenameTag(ctx context.Context, id models.ID, name string, now time.Time) error {
	n, err := gen.New(s.db).RenameTag(ctx, gen.RenameTagParams{Name: name, UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "tag")
}

func (s *TagStore) SetTagArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error {
	n, err := gen.New(s.db).SetTagArchivedAt(ctx, gen.SetTagArchivedAtParams{ArchivedAt: archivedAt(archived, now), UpdatedAt: ts(now), ID: string(id)})
	return one(n, err, "tag")
}

func (s *TagStore) GetTag(ctx context.Context, id models.ID) (models.Tag, error) {
	r, err := gen.New(s.db).GetTag(ctx, string(id))
	if err != nil {
		return models.Tag{}, notFound(err, "tag")
	}
	return models.Tag{ID: models.ID(r.ID), Name: r.Name, Archived: r.ArchivedAt.Valid}, nil
}

func ensureTags(ctx context.Context, x interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, names []string, now time.Time) error {
	for _, n := range names {
		_, err := x.ExecContext(ctx, `INSERT INTO tags (id, name, created_at, updated_at)
			SELECT ?1, ?2, ?3, ?3 WHERE NOT EXISTS (SELECT 1 FROM tags WHERE lower(name) = lower(?2))`, string(models.NewID()), n, ts(now))
		if err != nil {
			return fmt.Errorf("tag %q: %w", n, err)
		}
	}
	return nil
}
