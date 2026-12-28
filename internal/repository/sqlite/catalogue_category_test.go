package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

func fund(code, schemeType, category string) models.CatalogueItem {
	it := item("mf", code, "Fund "+code+" - Direct Plan - Growth")
	it.SchemeType, it.Category = schemeType, category
	return it
}

// T-95.3: a database without the columns gains them at startup, NULL for old rows; the second start changes nothing.
func TestOpen_T95_03_AddsCategoryColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`ALTER TABLE catalogue_items DROP COLUMN scheme_type`,
		`ALTER TABLE catalogue_items DROP COLUMN category`,
		`INSERT INTO catalogue_items (id, market, type, code, name, name_lc, version, created_at, updated_at)
		 VALUES ('in:mf:1','in','mf','1','Fund','fund','v','x','x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	db.Close()
	for i := 0; i < 2; i++ {
		if db, err = Open(path); err != nil {
			t.Fatal(err)
		}
		var st, cat sql.NullString
		if err := db.QueryRow(`SELECT scheme_type, category FROM catalogue_items WHERE id = 'in:mf:1'`).Scan(&st, &cat); err != nil || st.Valid || cat.Valid {
			t.Fatalf("start %d: %v %v %v", i+1, st, cat, err)
		}
		db.Close()
	}
}

// T-95.4: a newer snapshot fills the columns on pack rows, user rows stay NULL, an older snapshot changes nothing.
func TestCatalogue_T95_04_UpsertCategory(t *testing.T) {
	src := &fakeSource{snap: snap("2026.02.01", fund("1", "", ""))}
	svc, c := setup(t, src)
	ctx := context.Background()
	svc.Import(ctx)
	if _, err := svc.CreateUserItem(ctx, "in", "mf", "My own fund"); err != nil {
		t.Fatal(err)
	}
	got := func() models.CatalogueItem {
		it, err := svc.Item(ctx, "in:mf:1")
		if err != nil {
			t.Fatal(err)
		}
		return it
	}
	if it := got(); it.SchemeType != "" || it.Category != "" {
		t.Fatalf("first import: %+v", it)
	}

	src.snap = snap("2026.03.01", fund("1", "equity", "Flexi Cap Fund"))
	if err := svc.Import(ctx); err != nil {
		t.Fatal(err)
	}
	if it := got(); it.SchemeType != "equity" || it.Category != "Flexi Cap Fund" {
		t.Fatalf("newer snapshot: %+v", it)
	}
	if n := count(t, c, "source = 'user' AND scheme_type IS NULL AND category IS NULL"); n != 1 {
		t.Fatalf("user rows with NULL columns = %d, want 1", n)
	}

	src.snap = snap("2026.01.01", fund("1", "debt", "Liquid Fund"))
	if err := svc.Import(ctx); err != nil {
		t.Fatal(err)
	}
	if it := got(); it.SchemeType != "equity" || it.Category != "Flexi Cap Fund" {
		t.Fatalf("older snapshot changed the row: %+v", it)
	}
}

// T-95.5: backup then restore keeps scheme_type and category.
func TestBackup_T95_05_KeepsCategory(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	if _, err := e.db.Exec(`INSERT INTO catalogue_items (id, market, type, code, name, name_lc, version, scheme_type, category, created_at, updated_at)
		VALUES ('in:mf:1','in','mf','1','Fund','fund','v','hybrid','Arbitrage Fund','x','x')`); err != nil {
		t.Fatal(err)
	}
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`UPDATE catalogue_items SET scheme_type = NULL, category = NULL`); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(1)
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	var st, cat string
	if err := e.db.QueryRow(`SELECT scheme_type, category FROM catalogue_items WHERE id = 'in:mf:1'`).Scan(&st, &cat); err != nil || st != "hybrid" || cat != "Arbitrage Fund" {
		t.Fatalf("after restore: %q %q %v", st, cat, err)
	}
}
