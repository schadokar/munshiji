package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/household"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/market"
)

type noKinds struct{}

func (noKinds) KindsInUse(context.Context) ([]string, error) { return nil, nil }

type ledgerEnv struct {
	led       *ledger.Service
	hh        *household.Service
	db        *sql.DB
	packs     *market.Service
	clk       *clock.Fake
	dir       string // the data dir
	sir, maya models.Profile
}

func newLedgerEnv(t *testing.T) *ledgerEnv {
	t.Helper()
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	packs := market.New(packyaml.Source{}, noKinds{})
	if err := packs.Load(ctx); err != nil {
		t.Fatal(err)
	}
	hh := household.New(NewProfileStore(db), NewTagStore(db), clk)
	e := &ledgerEnv{hh: hh, db: db, packs: packs, clk: clk, dir: dir}
	e.led = ledger.New(NewLedgerStore(db), NewProfileStore(db), NewTagStore(db), NewCatalogueStore(db), packs, clk)
	e.sir, _ = hh.CreateProfile(ctx, "Sir")
	e.maya, _ = hh.CreateProfile(ctx, "Maya")
	return e
}

func (e *ledgerEnv) catItem(t *testing.T, typ, code, name string, active int) string {
	t.Helper()
	id := "in:" + typ + ":" + code
	_, err := e.db.Exec(`INSERT INTO catalogue_items (id, market, type, code, name, name_lc, active, version, created_at, updated_at)
		VALUES (?, 'in', ?, ?, ?, lower(?), ?, 'v', 'x', 'x')`, id, typ, code, name, name, active)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *ledgerEnv) add(t *testing.T, in ledger.CreateAccountInput) models.Account {
	t.Helper()
	a, err := e.led.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("create %+v: %v", in, err)
	}
	return a
}

func TestAccount_T5_01_UnknownKind(t *testing.T) {
	e := newLedgerEnv(t)
	_, err := e.led.CreateAccount(context.Background(), ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "X", Kind: "bitcoin"})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestAccount_T5_02_CopiedFromPack(t *testing.T) {
	e := newLedgerEnv(t)
	a := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "HDFC Salary", Kind: "savings"})
	if a.Nature != "asset" || a.Class != "cash" || a.Currency != "INR" {
		t.Fatalf("account = %+v", a)
	}
	card := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Card", Kind: "credit_card", Currency: " usd "})
	if card.Nature != "liability" || card.Currency != "USD" {
		t.Fatalf("card = %+v", card)
	}
	for _, bad := range []string{"RUPEE", "12", "US"} {
		_, err := e.led.CreateAccount(context.Background(), ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "X", Kind: "savings", Currency: bad})
		if !errors.Is(err, models.ErrInvalid) {
			t.Errorf("currency %q: %v", bad, err)
		}
	}
	// archived owner rejected
	e.hh.ArchiveProfile(context.Background(), e.maya.ID)
	_, err := e.led.CreateAccount(context.Background(), ledger.CreateAccountInput{ProfileID: e.maya.ID, Name: "X", Kind: "savings"})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("archived owner: %v", err)
	}
}

func TestAccount_T5_03_ScopeFilter(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Sir savings", Kind: "savings"})
	e.add(t, ledger.CreateAccountInput{ProfileID: e.maya.ID, Name: "Maya savings", Kind: "savings"})

	mine, _ := e.hh.Profile(ctx, e.sir.ID)
	rows, err := e.led.ListAccounts(ctx, mine, false)
	if err != nil || len(rows) != 1 || rows[0].Name != "Sir savings" {
		t.Fatalf("sir: %+v %v", rows, err)
	}
	all, _ := e.hh.Household(ctx)
	rows, _ = e.led.ListAccounts(ctx, all, false)
	if len(rows) != 2 || rows[0].KindLabel != "Savings account" {
		t.Fatalf("household: %+v", rows)
	}
}

func TestAccount_T5_04_Tag(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	tag, _ := e.hh.CreateTag(ctx, "Emergency")
	a := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "S", Kind: "savings", TagID: tag.ID})
	sc, _ := e.hh.Household(ctx)
	rows, _ := e.led.ListAccounts(ctx, sc, false)
	if a.TagID != tag.ID || rows[0].TagName != "Emergency" {
		t.Fatalf("tag: %+v / %+v", a, rows)
	}
	e.hh.ArchiveTag(ctx, tag.ID)
	_, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "S2", Kind: "savings", TagID: tag.ID})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("archived tag: %v", err)
	}
	_, err = e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "S2", Kind: "savings", TagID: "nope"})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("unknown tag: %v", err)
	}
}

func TestAccount_T5_05_T5_08_ParentRules(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	zer := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Zerodha", Kind: "brokerage"})
	mf := func(parent models.ID, profile models.ID) error {
		_, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: profile, Name: "Fund", Kind: "mutual_fund", ParentID: parent})
		return err
	}
	if err := mf("", e.sir.ID); !errors.Is(err, models.ErrInvalid) { // T-5.5
		t.Fatalf("no parent: %v", err)
	}
	sav := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Savings", Kind: "savings"})
	if err := mf(sav.ID, e.sir.ID); !errors.Is(err, models.ErrInvalid) { // T-5.6
		t.Fatalf("savings as parent: %v", err)
	}
	if err := mf(zer.ID, e.maya.ID); !errors.Is(err, models.ErrInvalid) { // T-5.7
		t.Fatalf("other profile's parent: %v", err)
	}
	if err := mf("nope", e.sir.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("unknown parent: %v", err)
	}
	// T-5.8 nested
	if _, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "B2", Kind: "brokerage", ParentID: zer.ID}); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("brokerage under brokerage: %v", err)
	}
	fund := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Fund", Kind: "mutual_fund", ParentID: zer.ID})
	if err := mf(fund.ID, e.sir.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("MF under MF: %v", err)
	}
	// a parent on a kind that takes none
	if _, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "S", Kind: "savings", ParentID: zer.ID}); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("parent on savings: %v", err)
	}
	// archived parent
	e.led.ArchiveAccount(ctx, fund.ID)
	e.led.ArchiveAccount(ctx, zer.ID)
	if err := mf(zer.ID, e.sir.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("archived parent: %v", err)
	}
}

func TestAccount_T5_09_ArchiveBrokerageWithChild(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	zer := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Zerodha", Kind: "brokerage"})
	fund := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Fund", Kind: "mutual_fund", ParentID: zer.ID})
	if err := e.led.ArchiveAccount(ctx, zer.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("with active child: %v", err)
	}
	if err := e.led.ArchiveAccount(ctx, fund.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.led.ArchiveAccount(ctx, zer.ID); err != nil {
		t.Fatalf("after child archived: %v", err)
	}
	if err := e.led.UnarchiveAccount(ctx, fund.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("unarchive child under archived parent: %v", err)
	}
	if err := e.led.UnarchiveAccount(ctx, zer.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.led.UnarchiveAccount(ctx, fund.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAccount_T5_10_T5_11_CatalogueLink(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	zer := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Zerodha", Kind: "brokerage"})
	bank := e.catItem(t, "bank", "HDFC", "HDFC Bank", 1)
	fundItem := e.catItem(t, "mf", "1", "Parag Parikh Flexi Cap Fund - Direct Plan - Growth", 1)
	oldItem := e.catItem(t, "mf", "2", "Old Fund - Direct Plan - Growth", 0)

	in := ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "PPFAS", Kind: "mutual_fund", ParentID: zer.ID}
	in.CatalogueItemID = bank // T-5.10
	if _, err := e.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("bank item on a fund: %v", err)
	}
	in.CatalogueItemID = oldItem
	if _, err := e.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("inactive item: %v", err)
	}
	in.CatalogueItemID = "in:mf:nope"
	if _, err := e.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("unknown item: %v", err)
	}
	in.CatalogueItemID = fundItem
	linked := e.add(t, in)
	if linked.CatalogueItemID != fundItem {
		t.Fatalf("link lost: %+v", linked)
	}
	// a kind with no catalogue type cannot link
	if _, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Cash", Kind: "cash_in_hand", CatalogueItemID: bank}); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("link on a kind without catalogue: %v", err)
	}

	// T-5.11 typed name, no link
	typed := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Some small fund", Kind: "mutual_fund", ParentID: zer.ID})
	cash := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Wallet", Kind: "cash_in_hand"})
	sc, _ := e.hh.Household(ctx)
	rows, _ := e.led.ListAccounts(ctx, sc, false)
	unlinked := map[models.ID]bool{}
	for _, r := range rows {
		unlinked[r.ID] = r.Unlinked
	}
	if !unlinked[typed.ID] || unlinked[linked.ID] || unlinked[cash.ID] {
		t.Fatalf("unlinked flags: %v", unlinked)
	}
}

func TestAccount_ChildrenInList(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	zer := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Zerodha", Kind: "brokerage"})
	fund := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Fund", Kind: "mutual_fund", ParentID: zer.ID})
	sc, _ := e.hh.Household(ctx)
	rows, _ := e.led.ListAccounts(ctx, sc, false)
	for _, r := range rows {
		if r.ID == zer.ID && (len(r.ChildIDs) != 1 || r.ChildIDs[0] != fund.ID) {
			t.Errorf("brokerage children = %v", r.ChildIDs)
		}
		if r.ID == fund.ID && r.ParentID != zer.ID {
			t.Errorf("fund parent = %v", r.ParentID)
		}
	}
}

func TestAccount_T5_12_KindReadOnly(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	a := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Old name", Kind: "savings"})
	if err := e.led.EditAccount(ctx, a.ID, ledger.EditAccountInput{Name: "New name", Kind: "fixed_deposit"}); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("kind change: %v", err)
	}
	if err := e.led.EditAccount(ctx, a.ID, ledger.EditAccountInput{Name: "New name", Kind: "savings"}); err != nil {
		t.Fatal(err)
	}
	var name, kind string
	e.db.QueryRow(`SELECT name, kind FROM accounts WHERE id = ?`, a.ID).Scan(&name, &kind)
	if name != "New name" || kind != "savings" {
		t.Fatalf("name=%q kind=%q", name, kind)
	}
	if err := e.led.EditAccount(ctx, "nope", ledger.EditAccountInput{Name: "x"}); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestAccount_LoanTerms(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	terms := &models.LoanTerms{Principal: 5_000_000_00, AnnualRatePPM: 86_750, TenureMonths: 240, StartOn: "2026-02-05", EMI: 43_000_00}
	in := ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Home loan", Kind: "home_loan"}

	if _, err := e.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("loan without terms: %v", err)
	}
	bad := *terms
	bad.EMI = 0
	in.Loan = &bad
	if _, err := e.led.CreateAccount(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("bad terms: %v", err)
	}
	in.Loan = terms
	a := e.add(t, in)
	var principal, rate int64
	var from string
	e.db.QueryRow(`SELECT principal FROM loan_details WHERE account_id = ?`, a.ID).Scan(&principal)
	e.db.QueryRow(`SELECT annual_rate_ppm, effective_from FROM loan_rates WHERE account_id = ?`, a.ID).Scan(&rate, &from)
	if principal != 5_000_000_00 || rate != 86_750 || from != "2026-02-05" {
		t.Fatalf("principal=%d rate=%d from=%s", principal, rate, from)
	}
	// non-loan kinds refuse terms
	_, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "S", Kind: "savings", Loan: terms})
	if !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("terms on savings: %v", err)
	}
	if n := countRows(t, e.db, "accounts"); n != 1 {
		t.Fatalf("accounts = %d, rejected creates left rows behind", n)
	}
}

func countRows(t *testing.T, db *sql.DB, table string) (n int) {
	t.Helper()
	if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCategories_T5_13(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	food, err := e.led.CreateCategory(ctx, " Food ", "expense")
	if err != nil || food.Name != "Food" {
		t.Fatalf("category = %+v, %v", food, err)
	}
	if _, err := e.led.CreateCategory(ctx, "food", "expense"); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("duplicate in type: %v", err)
	}
	if _, err := e.led.CreateCategory(ctx, "Food", "income"); err != nil {
		t.Fatalf("same name other type: %v", err)
	}
	if _, err := e.led.CreateCategory(ctx, "X", "other"); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("bad type: %v", err)
	}
	if err := e.led.RenameCategory(ctx, food.ID, "Groceries"); err != nil {
		t.Fatal(err)
	}
	if err := e.led.ArchiveCategory(ctx, food.ID); err != nil {
		t.Fatal(err)
	}
	active, _ := e.led.ListCategories(ctx, "expense", false)
	all, _ := e.led.ListCategories(ctx, "expense", true)
	if len(active) != 0 || len(all) != 1 || !all[0].Archived || all[0].Name != "Groceries" {
		t.Fatalf("active=%+v all=%+v", active, all)
	}
	if err := e.led.UnarchiveCategory(ctx, food.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.led.ArchiveCategory(ctx, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

// Regression: include-archived must work with several profiles in the Scope.
func TestAccount_IncludeArchivedInHouseholdScope(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "A", Kind: "savings"})
	b := e.add(t, ledger.CreateAccountInput{ProfileID: e.maya.ID, Name: "B", Kind: "savings"})
	e.led.ArchiveAccount(ctx, b.ID)
	all, _ := e.hh.Household(ctx)
	if rows, _ := e.led.ListAccounts(ctx, all, false); len(rows) != 1 {
		t.Fatalf("active only = %d", len(rows))
	}
	if rows, _ := e.led.ListAccounts(ctx, all, true); len(rows) != 2 {
		t.Fatalf("with archived = %d", len(rows))
	}
}
