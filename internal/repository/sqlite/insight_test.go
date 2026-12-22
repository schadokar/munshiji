package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/insight"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

func TestInsight_T78_1_SeededAndIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := models.Assumptions{EmergencyMonthsMin: 6, EmergencyMonthsIdeal: 12, EMIIncomeMaxBP: 3000, SavingsRateMinBP: 2000, DebtAssetsMaxBP: 4000, InflationPPM: 60000, ExpectedReturnPPM: 120000}
	got, err := NewInsightStore(db).Assumptions(ctx)
	if err != nil || got != want {
		t.Fatalf("defaults = %+v, %v; want %+v", got, err, want)
	}
	changed := want
	changed.InflationPPM = 70000
	if err := NewInsightStore(db).SetAssumptions(ctx, changed); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(path) // schema applied again
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, _ = NewInsightStore(db).Assumptions(ctx)
	if got.InflationPPM != 70000 {
		t.Fatalf("inflation = %d, want 70000", got.InflationPPM)
	}
}

func TestInsight_T78_2_SetValidates(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	store := NewInsightStore(e.db)
	svc := insight.New(store, nil, nil, nil, nil, nil, nil) // SetAssumptions needs only the store
	ok := models.Assumptions{EmergencyMonthsMin: 6, EmergencyMonthsIdeal: 12, EMIIncomeMaxBP: 3000, SavingsRateMinBP: 2000, DebtAssetsMaxBP: 4000, InflationPPM: 60000, ExpectedReturnPPM: 120000}
	bad := map[string]func(a *models.Assumptions){
		"min 0":            func(a *models.Assumptions) { a.EmergencyMonthsMin = 0 },
		"min 61":           func(a *models.Assumptions) { a.EmergencyMonthsMin = 61 },
		"ideal 61":         func(a *models.Assumptions) { a.EmergencyMonthsIdeal = 61 },
		"ideal < min":      func(a *models.Assumptions) { a.EmergencyMonthsMin, a.EmergencyMonthsIdeal = 12, 6 },
		"emi -1":           func(a *models.Assumptions) { a.EMIIncomeMaxBP = -1 },
		"savings 10001":    func(a *models.Assumptions) { a.SavingsRateMinBP = 10001 },
		"debt 10001":       func(a *models.Assumptions) { a.DebtAssetsMaxBP = 10001 },
		"inflation 500001": func(a *models.Assumptions) { a.InflationPPM = 500001 },
		"return -1":        func(a *models.Assumptions) { a.ExpectedReturnPPM = -1 },
	}
	for name, mut := range bad {
		a := ok
		mut(&a)
		if err := svc.SetAssumptions(ctx, a); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if got, _ := store.Assumptions(ctx); got != ok {
		t.Errorf("rejected saves changed the stored values: %+v", got)
	}
	// Raising min and ideal together is valid even though min alone would pass the old ideal.
	up := ok
	up.EmergencyMonthsMin, up.EmergencyMonthsIdeal, up.ExpectedReturnPPM = 13, 24, 500000
	if err := svc.SetAssumptions(ctx, up); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Assumptions(ctx); got != up {
		t.Errorf("stored = %+v, want %+v", got, up)
	}
}

// pick makes accounts for a profile and returns them by name.
func (e *ledgerEnv) accounts(t *testing.T, p models.ID, names ...string) map[string]models.ID {
	t.Helper()
	out := map[string]models.ID{}
	for _, n := range names {
		out[n] = e.add(t, ledger.CreateAccountInput{ProfileID: p, Name: n, Kind: "savings"}).ID
	}
	return out
}

func TestInsight_T78_3_ReplaceScopedToProfile(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	s := NewInsightStore(e.db)
	a := e.accounts(t, e.sir.ID, "Savings", "FD")
	b := e.accounts(t, e.maya.ID, "SBI")
	scopeA, scopeB := mustScope(e.sir.ID), mustScope(e.maya.ID)
	if err := s.ReplaceEmergencyAccounts(ctx, scopeB, []models.ID{b["SBI"]}); err != nil {
		t.Fatal(err)
	}
	for _, ids := range [][]models.ID{{a["Savings"], a["FD"]}, {a["FD"]}} {
		if err := s.ReplaceEmergencyAccounts(ctx, scopeA, ids); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.EmergencyAccounts(ctx, scopeA); !slices.Equal(got, []models.ID{a["FD"]}) {
		t.Errorf("A = %v, want [FD]", got)
	}
	if got, _ := s.EmergencyAccounts(ctx, scopeB); !slices.Equal(got, []models.ID{b["SBI"]}) {
		t.Errorf("B = %v, want [SBI]", got)
	}
}

func TestInsight_T78_4_DeleteCascadesArchivedHidden(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	s := NewInsightStore(e.db)
	a := e.accounts(t, e.sir.ID, "Savings", "FD", "Old")
	scope := mustScope(e.sir.ID)
	if err := s.ReplaceEmergencyAccounts(ctx, scope, []models.ID{a["Savings"], a["FD"], a["Old"]}); err != nil {
		t.Fatal(err)
	}
	if err := NewLedgerStore(e.db).SetAccountArchived(ctx, a["Old"], true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`DELETE FROM accounts WHERE id = ?`, string(a["Savings"])); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.EmergencyAccounts(ctx, scope); !slices.Equal(got, []models.ID{a["FD"]}) {
		t.Errorf("list = %v, want [FD]", got)
	}
}

func TestInsight_ReplaceRejectsUnqualified(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	s := NewInsightStore(e.db)
	a := e.accounts(t, e.sir.ID, "FD", "Old")
	b := e.accounts(t, e.maya.ID, "SBI")
	card := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Card", Kind: "credit_card"}).ID
	scope := mustScope(e.sir.ID)
	if err := s.ReplaceEmergencyAccounts(ctx, scope, []models.ID{a["FD"]}); err != nil {
		t.Fatal(err)
	}
	if err := NewLedgerStore(e.db).SetAccountArchived(ctx, a["Old"], true, time.Now()); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]models.ID{"other profile": b["SBI"], "archived": a["Old"], "liability": card} {
		if err := s.ReplaceEmergencyAccounts(ctx, scope, []models.ID{a["FD"], id}); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if got, _ := s.EmergencyAccounts(ctx, scope); !slices.Equal(got, []models.ID{a["FD"]}) {
		t.Errorf("picks changed after rejected replaces: %v", got)
	}
}
