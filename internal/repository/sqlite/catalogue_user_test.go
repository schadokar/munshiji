package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// T-87.1: a new snapshot hides pack rows it lacks, never user rows.
func TestCatalogue_T87_1_UserRowSurvivesSnapshot(t *testing.T) {
	src := &fakeSource{snap: base}
	svc, c := setup(t, src)
	ctx := context.Background()
	svc.Import(ctx)
	if _, err := svc.CreateUserItem(ctx, "in", "bank", "Zeta Bank"); err != nil {
		t.Fatal(err)
	}
	src.snap = snap("2026.02.01", item("bank", "HDFC", "HDFC Bank"))
	if err := svc.Import(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c, "source = 'pack' AND active = 0"); n != 4 {
		t.Fatalf("inactive pack rows = %d, want 4", n)
	}
	got, _ := svc.Search(ctx, "in", "bank", "zeta", 5)
	if len(got) != 1 || got[0].Name != "Zeta Bank" {
		t.Fatalf("user row not searchable: %v", got)
	}
}

// T-87.2: a database made before D-136 is rebuilt once at startup.
func TestOpen_T87_2_RebuildOldCatalogue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Turn the new database back into an old one: no source column, no stock type.
	old := `CREATE TABLE catalogue_items (id TEXT PRIMARY KEY, market TEXT NOT NULL,
		type TEXT NOT NULL CHECK (type IN ('bank','brokerage','mf')), code TEXT NOT NULL, isin TEXT, name TEXT NOT NULL,
		name_lc TEXT NOT NULL, extra TEXT, active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)), version TEXT NOT NULL,
		created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE (market, type, code)) STRICT`
	for _, q := range []string{`PRAGMA foreign_keys = OFF`, `DROP TABLE catalogue_items`, old,
		`INSERT INTO catalogue_items VALUES ('in:bank:HDFC','in','bank','HDFC','','HDFC Bank','hdfc bank',NULL,1,'v','x','x')`,
		`INSERT INTO profiles (id, name, created_at, updated_at) VALUES ('p','Sir','x','x')`,
		`INSERT INTO accounts (id, profile_id, name, kind, nature, class, currency, catalogue_item_id, created_at, updated_at)
		 VALUES ('a','p','HDFC Bank','savings','asset','cash','INR','in:bank:HDFC','x','x')`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	for i := 0; i < 2; i++ { // the second open changes nothing
		if db, err = Open(path); err != nil {
			t.Fatal(err)
		}
		var src, link string
		if err := db.QueryRow(`SELECT source FROM catalogue_items WHERE id = 'in:bank:HDFC'`).Scan(&src); err != nil || src != "pack" {
			t.Fatalf("source = %q, %v", src, err)
		}
		db.QueryRow(`SELECT catalogue_item_id FROM accounts WHERE id = 'a'`).Scan(&link)
		if link != "in:bank:HDFC" {
			t.Fatalf("link = %q", link)
		}
		if _, err := db.Exec(`INSERT INTO catalogue_items (id, market, type, code, name, name_lc, version, source, created_at, updated_at)
			VALUES ('in:stock:u-1','in','stock','u-1','Tata','tata','user','user','x','x')`); err != nil && i == 0 {
			t.Fatal(err)
		}
		var fk int
		db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
		if fk != 1 {
			t.Fatal("foreign keys left off")
		}
		db.Close()
	}
}

// T-87.3
func TestCatalogue_T87_3_CreateUserItem(t *testing.T) {
	svc, c := setup(t, &fakeSource{snap: base})
	ctx := context.Background()
	svc.Import(ctx)
	it, err := svc.CreateUserItem(ctx, "in", "bank", "  Kotak Mahindra Bank  ")
	if err != nil || it.Name != "Kotak Mahindra Bank" || !strings.HasPrefix(it.ID, "in:bank:u-") {
		t.Fatalf("got %+v %v", it, err)
	}
	if count(t, c, "source = 'user' AND version = 'user' AND name = 'Kotak Mahindra Bank'") != 1 {
		t.Fatal("user row not stored")
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 81), "kotak mahindra bank", "hdfc bank"} {
		if _, err := svc.CreateUserItem(ctx, "in", "bank", bad); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := svc.CreateUserItem(ctx, "in", "mf", "Kotak Mahindra Bank"); err != nil {
		t.Errorf("same name under another type: %v", err)
	}
}

// T-87.4, T-87.5, T-87.6 (service part)
func TestAccount_T87_4_PickOrName(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	hdfc := e.catItem(t, "bank", "HDFC", "HDFC Bank", 1)
	icici := e.catItem(t, "bank", "ICICI", "ICICI Bank", 1)
	fund := e.catItem(t, "mf", "1", "Some Fund", 1)
	mk := func(name, item string) (models.Account, error) {
		return e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: name, Kind: "savings", CatalogueItemID: item})
	}
	a, err := mk("", hdfc)
	if err != nil || a.Name != "HDFC Bank" || a.CatalogueItemID != hdfc {
		t.Fatalf("pick only: %+v %v", a, err)
	}
	if a, _ = mk("HDFC Salary", hdfc); a.Name != "HDFC Salary" || a.CatalogueItemID != hdfc {
		t.Fatalf("nickname: %+v", a)
	}
	typed, err := mk("Old bank", "")
	if err != nil || typed.CatalogueItemID != "" {
		t.Fatalf("typed: %+v %v", typed, err)
	}
	if _, err := mk("", ""); !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "pick from the list") {
		t.Fatalf("neither: %v", err)
	}
	if _, err := mk("", fund); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("mf on savings: %v", err)
	}

	// T-87.5 relink with a blank nickname; an unlinked account keeps its name
	b, _ := mk("", hdfc)
	if err := e.led.EditAccount(ctx, b.ID, ledger.EditAccountInput{CatalogueItemID: icici}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.led.GetAccount(ctx, b.ID); got.Name != "ICICI Bank" || got.CatalogueItemID != icici {
		t.Fatalf("relinked: %+v", got)
	}
	if err := e.led.EditAccount(ctx, typed.ID, ledger.EditAccountInput{Name: "Old bank"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.led.GetAccount(ctx, typed.ID); got.Name != "Old bank" || got.CatalogueItemID != "" {
		t.Fatalf("unlinked edit: %+v", got)
	}
}
