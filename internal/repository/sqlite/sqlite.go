// Package sqlite opens the database and applies the embedded schema.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	schemas "github.com/schadokar/munshiji/schemas/sqlite"
	_ "modernc.org/sqlite"
)

// Open opens path with foreign keys and WAL on every connection, then applies the schema.
func Open(path string) (*sql.DB, error) {
	// modernc treats everything before the first '?' as the filename, so '?' can't be escaped.
	if strings.Contains(path, "?") {
		return nil, errors.New("database path must not contain '?'")
	}
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := applySchema(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func applySchema(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schemas.Schema); err != nil {
		return err
	}
	return tx.Commit()
}

// QuickCheck runs PRAGMA quick_check and returns an error holding the first problems it reports.
func QuickCheck(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `PRAGMA quick_check(3)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var msgs []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return err
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(msgs) == 1 && msgs[0] == "ok" {
		return nil
	}
	return errors.New("integrity check failed: " + strings.Join(msgs, "; "))
}
