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
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := addMilestone(db); err != nil {
		return err
	}
	if err := addInHousehold(db); err != nil {
		return err
	}
	if err := rebuildCatalogue(db); err != nil {
		return err
	}
	return addCatalogueCategory(db)
}

// addCatalogueCategory adds catalogue_items.scheme_type and category to a database made before step 95 (D-143); old rows stay NULL.
func addCatalogueCategory(db *sql.DB) error {
	for _, col := range []string{"scheme_type", "category"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('catalogue_items') WHERE name = ?`, col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(`ALTER TABLE catalogue_items ADD COLUMN ` + col + ` TEXT`); err != nil {
				return err
			}
		}
	}
	return nil
}

// rebuildCatalogue gives a database made before D-136 the source column and the stock type: SQLite cannot
// alter a CHECK, so the table is copied. Foreign keys are off for the swap so accounts keep their links.
func rebuildCatalogue(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('catalogue_items') WHERE name = 'source'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `PRAGMA foreign_keys = ON`)
	tx, err := conn.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Same table text as schema.sql, taken from it so the two cannot drift.
	start := strings.Index(schemas.Schema, "CREATE TABLE IF NOT EXISTS catalogue_items")
	end := start + strings.Index(schemas.Schema[start:], ") STRICT") + len(") STRICT")
	create := strings.Replace(schemas.Schema[start:end], "catalogue_items", "catalogue_items_new", 1)
	for _, q := range []string{
		create,
		`INSERT INTO catalogue_items_new (id, market, type, code, isin, name, name_lc, extra, active, version, source, created_at, updated_at)
		 SELECT id, market, type, code, isin, name, name_lc, extra, active, version, 'pack', created_at, updated_at FROM catalogue_items`,
		`DROP TABLE catalogue_items`,
		`ALTER TABLE catalogue_items_new RENAME TO catalogue_items`,
		`CREATE INDEX IF NOT EXISTS catalogue_items_type ON catalogue_items(market, type, active)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addMilestone adds goals.milestone_amount to a database made before step 33 (D-069); there is no migration framework.
func addMilestone(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('goals') WHERE name = 'milestone_amount'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE goals ADD COLUMN milestone_amount INTEGER CHECK (milestone_amount > 0 AND milestone_amount < target_amount)`)
	return err
}

// addInHousehold adds profiles.in_household to a database made before step 93 (D-141); existing profiles stay included.
func addInHousehold(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('profiles') WHERE name = 'in_household'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE profiles ADD COLUMN in_household INTEGER NOT NULL DEFAULT 1 CHECK (in_household IN (0,1))`)
	return err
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
