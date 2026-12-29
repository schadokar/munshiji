package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	gen "github.com/schadokar/munshiji/internal/repository/sqlite/db"
	"github.com/schadokar/munshiji/internal/usecase/backup"
)

var _ backup.Database = (*BackupStore)(nil)

type BackupStore struct{ db *sql.DB }

func NewBackupStore(db *sql.DB) *BackupStore { return &BackupStore{db} }

func (s *BackupStore) VacuumInto(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

func userVersion(ctx context.Context, db *sql.DB) (v int, err error) {
	err = db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v)
	return v, err
}

func (s *BackupStore) SchemaVersion(ctx context.Context) (int, error) { return userVersion(ctx, s.db) }

func (s *BackupStore) CatalogueVersion(ctx context.Context) (string, error) {
	v, err := gen.New(s.db).GetCatalogueVersion(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v.String, err
}

func (s *BackupStore) BackupSettings(ctx context.Context) (backup.Settings, error) {
	var dir sql.NullString
	var keep int
	err := s.db.QueryRowContext(ctx, `SELECT backup_dir, backup_keep FROM household`).Scan(&dir, &keep)
	if errors.Is(err, sql.ErrNoRows) {
		return backup.Settings{}, nil // before setup
	}
	return backup.Settings{Dir: dir.String, Keep: keep, Found: err == nil}, err
}

func (s *BackupStore) SetBackupSettings(ctx context.Context, dir string, keep int, now time.Time) error {
	n, err := gen.New(s.db).SetBackupSettings(ctx, gen.SetBackupSettingsParams{BackupDir: nullable(dir), BackupKeep: int64(keep), UpdatedAt: ts(now)})
	return one(n, err, "household")
}

// Inspect opens a database file read-only, runs PRAGMA integrity_check and returns its schema version.
func (s *BackupStore) Inspect(ctx context.Context, path string) (int, error) {
	if strings.Contains(path, "?") {
		return 0, errors.New("path must not contain '?'")
	}
	db, err := sql.Open("sqlite", path+"?_pragma=query_only(1)")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var res string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil {
		return 0, err
	}
	if res != "ok" {
		return 0, fmt.Errorf("integrity check: %s", res)
	}
	return userVersion(ctx, db)
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// ReplaceFrom copies every table of the file over the live database in one transaction. The
// file is attached on a dedicated connection; foreign keys are checked at commit, so table order
// does not matter. Generated columns (checkins.month) are left out of the copy. Any error, or an
// error from beforeCommit, rolls everything back.
func (s *BackupStore) ReplaceFrom(ctx context.Context, path string, beforeCommit func() error) (err error) {
	if strings.Contains(path, "?") {
		return errors.New("path must not contain '?'")
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS bk`, path); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `DETACH DATABASE bk`)

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	tables, err := columnOf(ctx, tx, `SELECT name FROM main.sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return err
	}
	have, err := columnOf(ctx, tx, `SELECT name FROM bk.sqlite_master WHERE type = 'table'`)
	if err != nil {
		return err
	}
	inBackup := map[string]bool{}
	for _, t := range have {
		inBackup[t] = true
	}
	for _, t := range tables {
		if !inBackup[t] && t != "kinds" { // a backup from before D-147; Load re-seeds the pack kinds
			return fmt.Errorf("backup has no table %q (older schema)", t)
		}
	}
	for _, t := range tables {
		if _, err = tx.ExecContext(ctx, `DELETE FROM main.`+quote(t)); err != nil {
			return err
		}
	}
	for _, t := range tables {
		cols, err := columnOf(ctx, tx, `SELECT name FROM pragma_table_xinfo(?, 'main') WHERE hidden = 0`, t)
		if err != nil {
			return err
		}
		for i, c := range cols {
			cols[i] = quote(c)
		}
		if !inBackup[t] {
			continue // left empty by the delete above
		}
		list := strings.Join(cols, ", ")
		if _, err = tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO main.%s (%s) SELECT %s FROM bk.%s`, quote(t), list, list, quote(t))); err != nil {
			return fmt.Errorf("restore %s: %w", t, err)
		}
	}
	if beforeCommit != nil {
		if err = beforeCommit(); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func columnOf(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
