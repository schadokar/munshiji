// Package sqlite opens the database and applies the embedded schema.
package sqlite

import (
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
