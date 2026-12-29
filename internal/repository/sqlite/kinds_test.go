package sqlite

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/market"
)

type onePack struct{ models.Pack }

func (o onePack) Base() (models.Pack, error) { return o.Pack, nil }

func kindRow(t *testing.T, e *backupEnv, id string) models.Kind {
	t.Helper()
	all, _ := NewKindsStore(e.db).ListKinds(context.Background())
	for _, k := range all {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("no kind %q", id)
	return models.Kind{}
}

// T-100.1: a fresh DB holds the 20 pack kinds, source 'pack', equal to in.yaml.
func TestKinds_T100_01_Seeded(t *testing.T) {
	e := newBackupEnv(t)
	want, _ := packyaml.Source{}.Base()
	got, _ := NewKindsStore(e.db).ListKinds(context.Background())
	if len(want.Kinds) != 20 || len(got) != 20 {
		t.Fatalf("pack %d, table %d", len(want.Kinds), len(got))
	}
	for i, k := range want.Kinds {
		k.Source = "pack"
		if got[i] != k {
			t.Errorf("row %d = %+v, want %+v", i, got[i], k)
		}
	}
	if s := kindRow(t, e, "stock"); s.Catalogue != "stock" || s.RequiresParent != "brokerage" || s.AssetClass != "equity" {
		t.Errorf("stock = %+v", s)
	}
}

// T-100.2: seeding again updates changed pack rows, archives removed ones, leaves user rows.
func TestKinds_T100_02_Reseed(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	if _, err := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Crypto wallet", Nature: "asset", Class: "investment"}); err != nil {
		t.Fatal(err)
	}
	p, _ := packyaml.Source{}.Base()
	p.Kinds = slices.DeleteFunc(p.Kinds, func(k models.Kind) bool { return k.ID == "prepaid_wallet" })
	for i := range p.Kinds {
		if p.Kinds[i].ID == "savings" {
			p.Kinds[i].Label = "Savings pot"
		}
	}
	m := market.New(onePack{p}, NewKindsStore(e.db), e.clk)
	if err := m.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if k := kindRow(t, e, "savings"); k.Label != "Savings pot" {
		t.Errorf("savings = %+v", k)
	}
	if k := kindRow(t, e, "prepaid_wallet"); !k.Archived || k.Source != "pack" {
		t.Errorf("prepaid_wallet = %+v", k)
	}
	if k := kindRow(t, e, "prepaid_wallet"); slices.ContainsFunc(m.Pack().Kinds, func(o models.Kind) bool { return o.ID == k.ID }) {
		t.Error("archived kind in Pack().Kinds")
	}
	if _, err := m.Kind("prepaid_wallet"); err != nil {
		t.Errorf("archived kind does not resolve: %v", err)
	}
	if n := countUser(m); n != 1 {
		t.Errorf("user kinds = %d", n)
	}
}

func countUser(m *market.Service) (n int) {
	for _, k := range m.Pack().Kinds {
		if k.Source == "user" {
			n++
		}
	}
	return n
}

// A pack kind whose id a user row already has stops startup.
func TestKinds_PackIDClash(t *testing.T) {
	e := newBackupEnv(t)
	e.db.Exec(`INSERT INTO kinds (id, label, nature, class, created_at, updated_at) VALUES ('newpack', 'Mine', 'asset', 'cash', 't', 't')`)
	p, _ := packyaml.Source{}.Base()
	p.Kinds = append(p.Kinds, models.Kind{ID: "newpack", Label: "Theirs", Nature: "asset", Class: "cash"})
	err := market.New(onePack{p}, NewKindsStore(e.db), e.clk).Load(context.Background())
	if !errors.Is(err, models.ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if kindRow(t, e, "newpack").Label != "Mine" {
		t.Error("user row overwritten")
	}
}

// T-100.3 with the real tables: an account whose kind is not in the table stops Load.
func TestKinds_T100_03_AccountKindMissing(t *testing.T) {
	e := newBackupEnv(t)
	e.db.Exec(`UPDATE accounts SET kind = 'ghost_kind' WHERE id = (SELECT id FROM accounts LIMIT 1)`)
	if err := e.market.Load(context.Background()); err == nil || !errors.Is(err, models.ErrConflict) {
		t.Fatalf("err = %v", err)
	}
}

// T-100.4, T-100.5
func TestKinds_T100_04_05_AddAndValidate(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	k, err := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: " Crypto wallet ", Nature: "asset", Class: "investment"})
	if err != nil || k.ID == "" {
		t.Fatalf("add: %+v %v", k, err)
	}
	if r := kindRow(t, e, k.ID); r.Source != "user" || r.Label != "Crypto wallet" {
		t.Errorf("row = %+v", r)
	}
	if got, err := e.market.Kind(k.ID); err != nil || !slices.ContainsFunc(e.market.Pack().Kinds, func(o models.Kind) bool { return o.ID == got.ID }) {
		t.Errorf("not offered without a restart: %v", err)
	}
	for name, tc := range map[string]struct {
		in   models.Kind
		want error
	}{
		"liability investment": {models.Kind{Label: "A", Nature: "liability", Class: "investment"}, models.ErrInvalid},
		"receivable liability": {models.Kind{Label: "A", Nature: "liability", Class: "receivable"}, models.ErrInvalid},
		"empty label":          {models.Kind{Label: " ", Nature: "asset", Class: "cash"}, models.ErrInvalid},
		"unknown asset class":  {models.Kind{Label: "A", Nature: "asset", Class: "cash", AssetClass: "crypto"}, models.ErrInvalid},
		"clash":                {models.Kind{Label: "savings account", Nature: "asset", Class: "cash"}, models.ErrConflict},
	} {
		if _, err := e.kinds.Add(ctx, e.owner.ID, tc.in); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// T-100.6: built-in rows refuse every change.
func TestKinds_T100_06_BuiltIn(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	before := e.dump(t)
	k := kindRow(t, e, "savings")
	k.Label = "Renamed"
	for name, err := range map[string]error{
		"edit": e.kinds.Edit(ctx, e.owner.ID, k), "archive": e.kinds.Archive(ctx, e.owner.ID, "savings"), "delete": e.kinds.Delete(ctx, e.owner.ID, "savings"),
	} {
		if !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if e.dump(t) != before {
		t.Error("a refused call changed data")
	}
}

// T-100.7, T-100.8
func TestKinds_T100_07_08_InUseAndUnused(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	used, _ := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Crypto wallet", Nature: "asset", Class: "investment"})
	free, _ := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Bullion", Nature: "asset", Class: "investment"})
	acc, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Wallet", Kind: used.ID})
	if err != nil {
		t.Fatal(err)
	}
	e.led.ArchiveAccount(ctx, acc.ID) // an archived account still counts

	renamed := used
	renamed.Label = "Crypto"
	if err := e.kinds.Edit(ctx, e.owner.ID, renamed); err != nil {
		t.Errorf("label change: %v", err)
	}
	for name, change := range map[string]func(*models.Kind){
		"nature": func(k *models.Kind) { k.Nature = "liability"; k.Class = "cash" }, "class": func(k *models.Kind) { k.Class = "cash" },
		"asset class": func(k *models.Kind) { k.AssetClass = "gold" },
	} {
		k := renamed
		change(&k)
		if err := e.kinds.Edit(ctx, e.owner.ID, k); !errors.Is(err, models.ErrConflict) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := e.kinds.Delete(ctx, e.owner.ID, used.ID); !errors.Is(err, models.ErrConflict) {
		t.Errorf("delete in use: %v", err)
	}
	if err := e.kinds.Archive(ctx, e.owner.ID, used.ID); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(e.market.Pack().Kinds, func(o models.Kind) bool { return o.ID == used.ID }) {
		t.Error("archived kind still offered")
	}
	if k, err := e.market.Kind(used.ID); err != nil || k.Label != "Crypto" {
		t.Errorf("account's kind does not resolve: %+v %v", k, err)
	}
	if _, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "More", Kind: used.ID}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("account of an archived kind: %v", err)
	}
	if err := e.kinds.Unarchive(ctx, e.owner.ID, used.ID); err != nil || !slices.ContainsFunc(e.market.Pack().Kinds, func(o models.Kind) bool { return o.ID == used.ID }) {
		t.Errorf("unarchive: %v", err)
	}

	if err := e.kinds.Delete(ctx, e.owner.ID, free.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.market.Kind(free.ID); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("deleted kind: %v", err)
	}
}

// T-100.13: a member cannot change kinds; nothing changes, and active user kinds still resolve for them.
func TestKinds_T100_13_OwnerOnly(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	k, _ := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Crypto wallet", Nature: "asset", Class: "investment"})
	before := e.dump(t)
	edit := k
	edit.Label = "X"
	for name, err := range map[string]error{
		"add": func() error {
			_, err := e.kinds.Add(ctx, e.member.ID, models.Kind{Label: "Y", Nature: "asset", Class: "cash"})
			return err
		}(),
		"edit":      e.kinds.Edit(ctx, e.member.ID, edit),
		"archive":   e.kinds.Archive(ctx, e.member.ID, k.ID),
		"unarchive": e.kinds.Unarchive(ctx, e.member.ID, k.ID),
		"delete":    e.kinds.Delete(ctx, e.member.ID, k.ID),
	} {
		if !errors.Is(err, models.ErrForbidden) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if e.dump(t) != before {
		t.Error("a refused call changed data")
	}
}

// Pack kinds list before user kinds, even one added by a later app update.
func TestKinds_PackRowsFirst(t *testing.T) {
	e := newBackupEnv(t)
	e.kinds.Add(context.Background(), e.owner.ID, models.Kind{Label: "Crypto wallet", Nature: "asset", Class: "investment"})
	p, _ := packyaml.Source{}.Base()
	p.Kinds = append(p.Kinds, models.Kind{ID: "newer", Label: "Newer", Nature: "asset", Class: "cash"})
	if err := market.New(onePack{p}, NewKindsStore(e.db), e.clk).Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	all, _ := NewKindsStore(e.db).ListKinds(context.Background())
	if all[20].ID != "newer" || all[21].Source != "user" {
		t.Errorf("order: %s then %s", all[20].ID, all[21].Source)
	}
}
