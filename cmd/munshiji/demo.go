package main

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/schadokar/munshiji/internal/config"
	schemas "github.com/schadokar/munshiji/schemas/sqlite"
)

// demoConfig points the data folder at <data dir>/demo and the address at 7071 (unless MUNSHIJI_ADDR is set).
func demoConfig(cfg config.Config) (config.Config, error) {
	cfg.DataDir = filepath.Join(cfg.DataDir, "demo")
	if os.Getenv("MUNSHIJI_ADDR") == "" {
		cfg.Addr = "127.0.0.1:7071"
	}
	return cfg, os.MkdirAll(cfg.DataDir, 0o700)
}

// wipeDemo deletes the demo database and its backups, and nothing else. The caller holds the folder's lock
// and dir is always <data dir>/demo.
func wipeDemo(dir string) error {
	for _, name := range []string{"munshiji.db", "munshiji.db-wal", "munshiji.db-shm"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.RemoveAll(filepath.Join(dir, "backups"))
}

// seedDemo runs demo.sql in one transaction, with foreign keys off (see below). today pins the date the sample dates count back from
// (tests); "" means the real today.
func seedDemo(ctx context.Context, db *sql.DB, today string) error {
	// Accounts link to shipped catalogue rows, which are imported after this (they need the household row made here):
	// foreign keys are off for the load, and the caller's catalogue import fills the links in.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer conn.ExecContext(ctx, "PRAGMA foreign_keys = ON")
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if today != "" { // demo.sql reads this temp table, which lives as long as the transaction's connection
		if _, err := tx.ExecContext(ctx, "CREATE TEMP TABLE demo_anchor (today TEXT NOT NULL)"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO demo_anchor VALUES (?)", today); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, schemas.Demo); err != nil {
		return err
	}
	return tx.Commit()
}
