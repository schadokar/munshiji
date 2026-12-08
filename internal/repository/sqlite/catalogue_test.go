package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/models"
	uc "github.com/schadokar/munshiji/internal/usecase/catalogue"
)

type fakeSource struct{ snap models.CatalogueSnapshot }

func (f *fakeSource) Snapshot() (models.CatalogueSnapshot, error) { return f.snap, nil }

func item(typ, code, name string) models.CatalogueItem {
	return models.CatalogueItem{ID: "in:" + typ + ":" + code, Market: "in", Type: typ, Code: code, Name: name, Active: true}
}

func snap(version string, items ...models.CatalogueItem) models.CatalogueSnapshot {
	return models.CatalogueSnapshot{Market: "in", Version: version, Items: items}
}

var base = snap("2026.01.01",
	item("mf", "1", "Parag Parikh Flexi Cap Fund - Direct Plan - Growth"),
	item("mf", "2", "HDFC Flexi Cap Fund - Direct Plan - Growth"),
	item("mf", "3", "Parag Parikh Liquid Fund - Direct Plan - Growth"),
	item("bank", "HDFC", "HDFC Bank"),
	item("brokerage", "ZERODHA", "Zerodha"),
)

func setup(t *testing.T, src *fakeSource) (*uc.Service, *clockedDB) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`INSERT INTO household (id, market, base_currency, created_at, updated_at) VALUES ('household','in','INR','x','x')`)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	return uc.New(src, NewCatalogueStore(db), clk), &clockedDB{db: db, clk: clk}
}

func count(t *testing.T, c *clockedDB, where string) (n int) {
	t.Helper()
	if err := c.db.QueryRow("SELECT count(*) FROM catalogue_items WHERE " + where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestImport_T2b_03_EmptyDB(t *testing.T) {
	src := &fakeSource{snap: base}
	svc, c := setup(t, src)
	if err := svc.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c, "1=1"); n != 5 {
		t.Fatalf("rows = %d", n)
	}
	var v string
	c.db.QueryRow("SELECT catalogue_version FROM household").Scan(&v)
	if v != "2026.01.01" {
		t.Fatalf("version = %q", v)
	}
}

func TestImport_T2b_03_EmbeddedCatalogue(t *testing.T) {
	embedded, err := catalogue.Embedded{}.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	svc, c := setup(t, &fakeSource{snap: embedded})
	start := time.Now()
	if err := svc.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Logf("imported %d rows in %v", len(embedded.Items), time.Since(start))
	if n := count(t, c, "1=1"); n != len(embedded.Items) {
		t.Fatalf("rows = %d, want %d", n, len(embedded.Items))
	}
}

func TestImport_T2b_04_SameVersionNoWrites(t *testing.T) {
	svc, c := setup(t, &fakeSource{snap: base})
	svc.Import(context.Background())
	c.clk.Advance(time.Hour)
	if err := svc.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c, "updated_at != created_at"); n != 0 {
		t.Fatalf("%d rows were rewritten", n)
	}
}

func TestImport_T2b_05_MissingFundInactive(t *testing.T) {
	src := &fakeSource{snap: base}
	svc, c := setup(t, src)
	svc.Import(context.Background())
	c.db.Exec(`INSERT INTO profiles (id, name, created_at, updated_at) VALUES ('p1','Sir','x','x')`)
	_, err := c.db.Exec(`INSERT INTO accounts (id, profile_id, name, kind, nature, class, currency, catalogue_item_id, created_at, updated_at)
		VALUES ('a1','p1','My fund','mutual_fund','asset','investment','INR','in:mf:2','x','x')`)
	if err != nil {
		t.Fatal(err)
	}

	src.snap = snap("2026.02.01", base.Items[0], base.Items[2], base.Items[3], base.Items[4]) // fund 2 dropped
	c.clk.Advance(time.Hour)
	if err := svc.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, c, "active = 0"); n != 1 {
		t.Fatalf("inactive = %d", n)
	}
	var name string
	var active int
	err = c.db.QueryRow(`SELECT c.name, c.active FROM accounts a JOIN catalogue_items c ON c.id = a.catalogue_item_id WHERE a.id = 'a1'`).Scan(&name, &active)
	if err != nil || active != 0 || name != "HDFC Flexi Cap Fund - Direct Plan - Growth" {
		t.Fatalf("linked account: %q %d %v", name, active, err)
	}
}

func TestImport_T2b_06_Rename(t *testing.T) {
	src := &fakeSource{snap: base}
	svc, c := setup(t, src)
	svc.Import(context.Background())
	renamed := item("mf", "2", "HDFC Flexi Cap Fund (renamed) - Direct Plan - Growth")
	src.snap = snap("2026.02.01", base.Items[0], renamed, base.Items[2], base.Items[3], base.Items[4])
	if err := svc.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	var name, lc string
	c.db.QueryRow(`SELECT name, name_lc FROM catalogue_items WHERE id = 'in:mf:2'`).Scan(&name, &lc)
	if name != renamed.Name || lc != "hdfc flexi cap fund (renamed) - direct plan - growth" {
		t.Fatalf("name = %q, lc = %q", name, lc)
	}
	if n := count(t, c, "1=1"); n != 5 {
		t.Fatalf("rows = %d", n)
	}
}

func TestSearch_T2b_07(t *testing.T) {
	src := &fakeSource{snap: base}
	svc, c := setup(t, src)
	ctx := context.Background()
	svc.Import(ctx)

	got, err := svc.Search(ctx, "in", "mf", "PARAG Flexi", 10)
	if err != nil || len(got) != 1 || got[0].Name != "Parag Parikh Flexi Cap Fund - Direct Plan - Growth" {
		t.Fatalf("parag flexi: %v %v", got, err)
	}
	got, _ = svc.Search(ctx, "in", "mf", "flexi", 10) // order by name
	if len(got) != 2 || got[0].Code != "2" {
		t.Fatalf("flexi: %v", got)
	}
	got, _ = svc.Search(ctx, "in", "mf", "direct", 2)
	if len(got) != 2 {
		t.Fatalf("limit: %d rows", len(got))
	}
	c.db.Exec(`UPDATE catalogue_items SET active = 0 WHERE id = 'in:mf:1'`)
	got, _ = svc.Search(ctx, "in", "mf", "parag flexi", 10)
	if len(got) != 0 {
		t.Fatalf("inactive row returned: %v", got)
	}
	got, _ = svc.Search(ctx, "in", "mf", "100%", 10) // LIKE wildcards are literal
	if len(got) != 0 {
		t.Fatalf("wildcard matched: %v", got)
	}
}

func TestSearch_T2b_08_ByType(t *testing.T) {
	src := &fakeSource{snap: snap("2026.01.01",
		item("mf", "9", "HDFC Top 100 Fund - Direct Plan - Growth"),
		item("bank", "HDFC", "HDFC Bank"))}
	svc, _ := setup(t, src)
	ctx := context.Background()
	svc.Import(ctx)
	got, err := svc.Search(ctx, "in", "bank", "hdfc", 10)
	if err != nil || len(got) != 1 || got[0].Type != "bank" {
		t.Fatalf("got %v %v", got, err)
	}
	if _, err := svc.Search(ctx, "in", "stock", "x", 10); err == nil {
		t.Fatal("unknown type accepted")
	}
}

type clockedDB struct {
	db  *sql.DB
	clk *clock.Fake
}
