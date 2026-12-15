package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/schadokar/munshiji/internal/models"
	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/auth"
)

var _ auth.Store = (*AuthStore)(nil)

type AuthStore struct{ db *sql.DB }

func NewAuthStore(db *sql.DB) *AuthStore { return &AuthStore{db} }

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTS(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s) // we wrote it, so it parses
	return t
}

func isUnique(err error) bool {
	var se *msqlite.Error
	return errors.As(err, &se) && (se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || se.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}

// notFound maps "no rows" to the domain error.
func notFound(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", what, models.ErrNotFound)
	}
	return err
}

func toLogin(r gen.Login) models.Login {
	return models.Login{ID: models.ID(r.ID), Username: r.Username, PasswordHash: r.PasswordHash, IsOwner: r.IsOwner == 1, CreatedAt: parseTS(r.CreatedAt)}
}

func (s *AuthStore) IsSetUp(ctx context.Context) (bool, error) {
	n, err := gen.New(s.db).CountHouseholds(ctx)
	return n > 0, err
}

func (s *AuthStore) Setup(ctx context.Context, d auth.SetupData) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, now := gen.New(tx), ts(d.Now)

	err = q.InsertHousehold(ctx, gen.InsertHouseholdParams{Market: d.Market, BaseCurrency: d.BaseCurrency, CreatedAt: now, UpdatedAt: now})
	if isUnique(err) {
		return fmt.Errorf("already set up: %w", models.ErrConflict)
	} else if err != nil {
		return err
	}
	if err := insertLogin(ctx, q, d.Owner); err != nil {
		return err
	}
	for _, c := range d.Categories {
		err := q.InsertCategory(ctx, gen.InsertCategoryParams{ID: string(models.NewID()), Name: c.Name, Type: c.Type, CreatedAt: now, UpdatedAt: now})
		if err != nil {
			return fmt.Errorf("category %q: %w", c.Name, err)
		}
	}
	if err := ensureTags(ctx, tx, d.Tags, d.Now); err != nil {
		return err
	}
	return tx.Commit()
}

func insertLogin(ctx context.Context, q *gen.Queries, l models.Login) error {
	var owner int64
	if l.IsOwner {
		owner = 1
	}
	err := q.InsertLogin(ctx, gen.InsertLoginParams{ID: string(l.ID), Username: l.Username, PasswordHash: l.PasswordHash, IsOwner: owner, CreatedAt: ts(l.CreatedAt), UpdatedAt: ts(l.CreatedAt)})
	if isUnique(err) {
		return fmt.Errorf("username %q is taken: %w", l.Username, models.ErrConflict)
	}
	return err
}

func (s *AuthStore) CreateLogin(ctx context.Context, l models.Login) error {
	return insertLogin(ctx, gen.New(s.db), l)
}

func (s *AuthStore) LoginByUsername(ctx context.Context, username string) (models.Login, error) {
	r, err := gen.New(s.db).GetLoginByUsername(ctx, username)
	if err != nil {
		return models.Login{}, notFound(err, "login")
	}
	return toLogin(r), nil
}

func (s *AuthStore) LoginByID(ctx context.Context, id models.ID) (models.Login, error) {
	r, err := gen.New(s.db).GetLoginByID(ctx, string(id))
	if err != nil {
		return models.Login{}, notFound(err, "login")
	}
	return toLogin(r), nil
}

func (s *AuthStore) ChangePassword(ctx context.Context, id models.ID, hash string, now time.Time, keepTokenHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := gen.New(tx)
	n, err := q.UpdatePasswordHash(ctx, gen.UpdatePasswordHashParams{PasswordHash: hash, UpdatedAt: ts(now), ID: string(id)})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("login: %w", models.ErrNotFound)
	}
	if err := q.DeleteSessionsExcept(ctx, gen.DeleteSessionsExceptParams{LoginID: string(id), TokenHash: keepTokenHash}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *AuthStore) DeleteLogin(ctx context.Context, id models.ID) error {
	n, err := gen.New(s.db).DeleteLogin(ctx, string(id))
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("login: %w", models.ErrNotFound)
	}
	return nil
}

func (s *AuthStore) CreateSession(ctx context.Context, sess models.Session) error {
	return gen.New(s.db).InsertSession(ctx, gen.InsertSessionParams{TokenHash: sess.TokenHash, LoginID: string(sess.LoginID), LastSeenAt: ts(sess.LastSeenAt), CreatedAt: ts(sess.CreatedAt)})
}

func (s *AuthStore) Session(ctx context.Context, tokenHash string) (models.Session, error) {
	r, err := gen.New(s.db).GetSession(ctx, tokenHash)
	if err != nil {
		return models.Session{}, notFound(err, "session")
	}
	return models.Session{TokenHash: r.TokenHash, LoginID: models.ID(r.LoginID), LastSeenAt: parseTS(r.LastSeenAt), CreatedAt: parseTS(r.CreatedAt)}, nil
}

func (s *AuthStore) TouchSession(ctx context.Context, tokenHash string, now time.Time) error {
	return gen.New(s.db).TouchSession(ctx, gen.TouchSessionParams{LastSeenAt: ts(now), TokenHash: tokenHash})
}

func (s *AuthStore) DeleteSession(ctx context.Context, tokenHash string) error {
	return gen.New(s.db).DeleteSession(ctx, tokenHash)
}

func (s *AuthStore) RevokeOthers(ctx context.Context, loginID models.ID, keepTokenHash string) error {
	return gen.New(s.db).DeleteSessionsExcept(ctx, gen.DeleteSessionsExceptParams{LoginID: string(loginID), TokenHash: keepTokenHash})
}

func (s *AuthStore) DeleteAllSessions(ctx context.Context) error {
	return gen.New(s.db).DeleteAllSessions(ctx)
}

func (s *AuthStore) CountSessions(ctx context.Context, loginID models.ID) (int, error) {
	n, err := gen.New(s.db).CountSessions(ctx, string(loginID))
	return int(n), err
}

func (s *AuthStore) ListLogins(ctx context.Context) ([]auth.LoginInfo, error) {
	rows, err := gen.New(s.db).ListLoginsWithLastSeen(ctx)
	out := make([]auth.LoginInfo, len(rows))
	for i, r := range rows {
		out[i] = auth.LoginInfo{Login: models.Login{ID: models.ID(r.ID), Username: r.Username, IsOwner: r.IsOwner == 1, CreatedAt: parseTS(r.CreatedAt)}}
		if r.LastSeen != "" {
			out[i].LastSeen = parseTS(r.LastSeen)
		}
	}
	return out, err
}
