package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const countTables = `SELECT count(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`

func TestOpen_T0_03_SchemaIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var n1 int
	if err := db.QueryRow(countTables).Scan(&n1); err != nil {
		t.Fatal(err)
	}
	if n1 != 21 {
		t.Fatalf("tables = %d, want 21", n1)
	}
	db.Close()

	db, err = Open(path) // applies the schema a second time
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n2 int
	if err := db.QueryRow(countTables).Scan(&n2); err != nil {
		t.Fatal(err)
	}
	if n2 != n1 {
		t.Fatalf("tables after reopen = %d, want %d", n2, n1)
	}
}

func TestOpen_T0_04_PragmasOnEveryConnection(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Hold several connections open at once so the pool must create new ones.
	var conns []interface{ Close() error }
	for i := 0; i < 3; i++ {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		var fk int
		var jm string
		if err := c.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err := c.QueryRowContext(t.Context(), "PRAGMA journal_mode").Scan(&jm); err != nil {
			t.Fatal(err)
		}
		if fk != 1 || jm != "wal" {
			t.Fatalf("conn %d: foreign_keys=%d journal_mode=%s", i, fk, jm)
		}
	}
	for _, c := range conns {
		c.Close()
	}

	// Dangling FK: sessions.login_id references logins.
	_, err = db.Exec(`INSERT INTO sessions (token_hash, login_id, created_at, last_seen_at) VALUES ('x','nope','2026-01-01','2026-01-01')`)
	if err == nil {
		t.Fatal("dangling foreign key insert succeeded")
	}
}

func TestOpen_T0_03b_PathWithSpecialChars(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "App Support #1")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("db not at exact path: %v", err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "a?b.db")); err == nil {
		t.Fatal("path with '?' accepted")
	}
}

func TestQuickCheck_T19_04(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := QuickCheck(context.Background(), db); err != nil {
		t.Fatalf("fresh db: %v", err)
	}
	db.Exec(`CREATE TABLE junk (id INTEGER PRIMARY KEY, v TEXT)`)
	for i := 0; i < 2000; i++ {
		db.Exec(`INSERT INTO junk (v) VALUES (?)`, strings.Repeat("x", 200))
	}
	db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	db.Close()

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := f.Stat()
	f.WriteAt([]byte(strings.Repeat("\xff", 8192)), st.Size()/2)
	f.Close()

	db, err = Open(path)
	if err != nil {
		t.Skipf("corruption caught at open: %v", err)
	}
	defer db.Close()
	if err := QuickCheck(context.Background(), db); err == nil {
		t.Fatal("corrupt db passed quick_check")
	}
}

// T-33.7: a database made before step 33 gains goals.milestone_amount, keeps its goals, and a second start changes nothing.
func TestOpen_T33_07_AddsMilestoneColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// rebuild goals without the column, as step 32 had it
	for _, q := range []string{
		`PRAGMA foreign_keys = OFF`,
		`DROP TABLE goal_allocations`, `DROP TABLE goal_members`, `DROP TABLE goals`,
		`CREATE TABLE goals (id TEXT PRIMARY KEY, name TEXT NOT NULL, target_amount INTEGER NOT NULL CHECK (target_amount > 0),
		  target_on TEXT, archived_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL) STRICT`,
		`INSERT INTO goals (id, name, target_amount, created_at, updated_at) VALUES ('g1', 'Emergency fund', 60000000, 'x', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()
	for i := 0; i < 2; i++ { // the second start is a no-op
		if db, err = Open(path); err != nil {
			t.Fatal(err)
		}
		var name string
		var m sql.NullInt64
		if err := db.QueryRow(`SELECT name, milestone_amount FROM goals WHERE id = 'g1'`).Scan(&name, &m); err != nil || name != "Emergency fund" || m.Valid {
			t.Fatalf("start %d: %q %v %v", i+1, name, m, err)
		}
		if i == 0 {
			if _, err := db.Exec(`UPDATE goals SET milestone_amount = 60000000`); err == nil {
				t.Fatal("milestone equal to the target must violate the CHECK")
			}
		}
		db.Close()
	}
}
