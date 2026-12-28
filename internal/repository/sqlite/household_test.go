package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/household"
)

func newHousehold(t *testing.T) (*household.Service, *sql.DB) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clk := clock.NewFake(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	return household.New(NewProfileStore(db), NewTagStore(db), clk), db
}

func names(ps []models.Profile) (out []string) {
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

func TestProfiles_T4_01_CreateAndDuplicate(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	p, err := svc.CreateProfile(ctx, "  Sir ")
	if err != nil || p.Name != "Sir" || p.ID == "" {
		t.Fatalf("profile = %+v, %v", p, err)
	}
	for _, dup := range []string{"Sir", "sir", " SIR "} {
		if _, err := svc.CreateProfile(ctx, dup); !errors.Is(err, models.ErrConflict) {
			t.Errorf("duplicate %q: %v", dup, err)
		}
	}
	if _, err := svc.CreateProfile(ctx, "   "); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("blank name: %v", err)
	}
	// renaming only the case of its own name is fine; renaming onto another is not
	maya, _ := svc.CreateProfile(ctx, "Maya")
	if err := svc.RenameProfile(ctx, maya.ID, "MAYA"); err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
	if err := svc.RenameProfile(ctx, maya.ID, "sir"); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("rename onto another: %v", err)
	}
	if err := svc.RenameProfile(ctx, "nope", "Raj"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("rename unknown: %v", err)
	}
}

func TestProfiles_T4_02_ArchiveKeepsRow(t *testing.T) {
	svc, db := newHousehold(t)
	ctx := context.Background()
	sir, _ := svc.CreateProfile(ctx, "Sir")
	maya, _ := svc.CreateProfile(ctx, "Maya")
	_, err := db.Exec(`INSERT INTO accounts (id, profile_id, name, kind, nature, class, currency, created_at, updated_at)
		VALUES ('a1', ?, 'Savings', 'savings', 'asset', 'cash', 'INR', 'x', 'x')`, maya.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.ArchiveProfile(ctx, maya.ID); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.ListProfiles(ctx, false)
	if got := names(active); len(got) != 1 || got[0] != "Sir" {
		t.Fatalf("active = %v", got)
	}
	all, _ := svc.ListProfiles(ctx, true)
	if len(all) != 2 || !all[1].Archived { // creation order: Sir, Maya
		t.Fatalf("all = %+v", all)
	}
	var n int
	db.QueryRow(`SELECT count(*) FROM accounts WHERE profile_id = ?`, maya.ID).Scan(&n)
	if n != 1 {
		t.Fatal("archived profile's data is gone")
	}
	if _, err := svc.CreateProfile(ctx, "maya"); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("archived name reused: %v", err)
	}
	_ = sir
}

func TestScope_T4_03_HouseholdActiveOnly(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	if _, err := svc.Household(ctx); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("no profiles: %v", err)
	}
	sir, _ := svc.CreateProfile(ctx, "Sir")
	maya, _ := svc.CreateProfile(ctx, "Maya")

	sc, err := svc.Household(ctx)
	if err != nil || len(sc.IDs()) != 2 {
		t.Fatalf("scope = %v, %v", sc.IDs(), err)
	}
	svc.ArchiveProfile(ctx, maya.ID)
	sc, _ = svc.Household(ctx)
	if ids := sc.IDs(); len(ids) != 1 || ids[0] != sir.ID {
		t.Fatalf("after archive: %v", ids)
	}
	svc.UnarchiveProfile(ctx, maya.ID)
	sc, _ = svc.Household(ctx)
	if len(sc.IDs()) != 2 {
		t.Fatalf("after unarchive: %v", sc.IDs())
	}
}

func TestScope_T4_04_ProfileArchivedOrUnknown(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	maya, _ := svc.CreateProfile(ctx, "Maya")
	sc, err := svc.Profile(ctx, maya.ID)
	if err != nil || len(sc.IDs()) != 1 || sc.IDs()[0] != maya.ID {
		t.Fatalf("scope = %v, %v", sc.IDs(), err)
	}
	svc.ArchiveProfile(ctx, maya.ID)
	if _, err := svc.Profile(ctx, maya.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("archived: %v", err)
	}
	if _, err := svc.Profile(ctx, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestTags_T4_05(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	retire, err := svc.CreateTag(ctx, " Retirement ")
	if err != nil || retire.Name != "Retirement" {
		t.Fatalf("tag = %+v, %v", retire, err)
	}
	for _, dup := range []string{"retirement", "RETIREMENT ", "Retirement"} {
		if _, err := svc.CreateTag(ctx, dup); !errors.Is(err, models.ErrConflict) {
			t.Errorf("duplicate %q: %v", dup, err)
		}
	}
	house, _ := svc.CreateTag(ctx, "House")
	if err := svc.RenameTag(ctx, house.ID, "Home"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameTag(ctx, house.ID, "retirement"); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("rename onto another: %v", err)
	}
	if err := svc.ArchiveTag(ctx, retire.ID); err != nil {
		t.Fatal(err)
	}
	active, _ := svc.ListTags(ctx, false)
	if len(active) != 1 || active[0].Name != "Home" {
		t.Fatalf("active = %+v", active)
	}
	all, _ := svc.ListTags(ctx, true)
	if len(all) != 2 {
		t.Fatalf("all = %+v", all)
	}
	if err := svc.UnarchiveTag(ctx, retire.ID); err != nil {
		t.Fatal(err)
	}
	if active, _ = svc.ListTags(ctx, false); len(active) != 2 {
		t.Fatalf("after unarchive = %+v", active)
	}
	if err := svc.ArchiveTag(ctx, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("archive unknown: %v", err)
	}
}

// T-93.1: a database made before step 93 gains in_household at startup, every profile included.
func TestProfiles_T93_01_ColumnAddedAtStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE profiles DROP COLUMN in_household`); err != nil { // back to the old shape
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO profiles (id, name, created_at, updated_at) VALUES ('p1', 'Arjun', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // the second open is a no-op
		db, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var in int
		if err := db.QueryRow(`SELECT in_household FROM profiles WHERE id = 'p1'`).Scan(&in); err != nil || in != 1 {
			t.Fatalf("existing profile in_household = %d, %v", in, err)
		}
		db.Close()
	}
	svc, _ := newHousehold(t)
	svc.CreateProfile(context.Background(), "Meera")
	ps, _ := svc.ListProfiles(context.Background(), false)
	if len(ps) != 1 || !ps[0].InHousehold {
		t.Errorf("new profile = %+v", ps)
	}
}

func ids(sc models.Scope, err error) []models.ID {
	if err != nil {
		return nil
	}
	return sc.IDs()
}

// T-93.2
func TestScope_T93_02_ExcludeAndInclude(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	arjun, _ := svc.CreateProfile(ctx, "Arjun")
	meera, _ := svc.CreateProfile(ctx, "Meera")
	if err := svc.ExcludeProfile(ctx, meera.ID); err != nil {
		t.Fatal(err)
	}
	if got := ids(svc.Household(ctx)); len(got) != 1 || got[0] != arjun.ID {
		t.Fatalf("household = %v", got)
	}
	if got := ids(svc.ActiveScope(ctx)); len(got) != 2 {
		t.Fatalf("active scope = %v", got)
	}
	if got := ids(svc.Profile(ctx, meera.ID)); len(got) != 1 {
		t.Fatalf("excluded profile's own scope = %v", got)
	}
	svc.IncludeProfile(ctx, meera.ID)
	if got := ids(svc.Household(ctx)); len(got) != 2 {
		t.Fatalf("after include = %v", got)
	}
	// archived stays out whatever its flag; unarchiving an excluded profile keeps it excluded
	svc.ExcludeProfile(ctx, meera.ID)
	svc.ArchiveProfile(ctx, meera.ID)
	svc.UnarchiveProfile(ctx, meera.ID)
	if got := ids(svc.Household(ctx)); len(got) != 1 {
		t.Fatalf("after unarchive = %v", got)
	}
	if err := svc.IncludeProfile(ctx, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("include unknown: %v", err)
	}
}

// T-93.3
func TestScope_T93_03_LastIncludedStays(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	arjun, _ := svc.CreateProfile(ctx, "Arjun")
	meera, _ := svc.CreateProfile(ctx, "Meera")
	svc.ExcludeProfile(ctx, meera.ID)
	if err := svc.ExcludeProfile(ctx, arjun.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("exclude last: %v", err)
	}
	if got := ids(svc.Household(ctx)); len(got) != 1 || got[0] != arjun.ID {
		t.Fatalf("flag changed: %v", got)
	}
	// an archived included profile doesn't count as included
	svc.IncludeProfile(ctx, meera.ID)
	svc.ArchiveProfile(ctx, meera.ID)
	if err := svc.ExcludeProfile(ctx, arjun.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("exclude with only an archived peer: %v", err)
	}
}

// T-93.3b: archiving the last included profile is refused while others are active; alone it is allowed.
func TestScope_T93_03b_ArchiveLastIncluded(t *testing.T) {
	svc, _ := newHousehold(t)
	ctx := context.Background()
	arjun, _ := svc.CreateProfile(ctx, "Arjun")
	meera, _ := svc.CreateProfile(ctx, "Meera")
	svc.ExcludeProfile(ctx, meera.ID)
	if err := svc.ArchiveProfile(ctx, arjun.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("archive last included: %v", err)
	}
	if got := ids(svc.Household(ctx)); len(got) != 1 {
		t.Fatalf("household = %v", got)
	}
	if err := svc.ArchiveProfile(ctx, meera.ID); err != nil { // the excluded one can go
		t.Fatal(err)
	}
	if err := svc.ArchiveProfile(ctx, arjun.ID); err != nil { // the very last active profile: as before
		t.Fatalf("archive alone: %v", err)
	}
}
