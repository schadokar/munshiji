package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

type mixEnv struct {
	*ledgerEnv
	svc *assetmix.Service
	ck  *checkin.Service
	acc map[string]models.ID
}

func (m *mixEnv) fund(t *testing.T, code, schemeType, category string) string {
	t.Helper()
	id := m.catItem(t, "mf", code, "Fund "+code, 1)
	if _, err := m.db.Exec(`UPDATE catalogue_items SET scheme_type = NULLIF(?, ''), category = NULLIF(?, '') WHERE id = ?`, schemeType, category, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// newMixEnv builds the step 96 fixture for Sir (Arjun): a brokerage with holdings and the other accounts, checked in Nov 2026.
func newMixEnv(t *testing.T) *mixEnv {
	t.Helper()
	e := newLedgerEnv(t)
	st := NewLedgerStore(e.db)
	m := &mixEnv{ledgerEnv: e, acc: map[string]models.ID{}}
	m.ck = checkin.New(NewCheckinStore(e.db), st, st, NewProfileStore(e.db), e.packs, e.clk)
	m.svc = assetmix.New(NewAssetMixStore(e.db), st, NewCatalogueStore(e.db), m.ck, e.packs)
	loan := &models.LoanTerms{Principal: rupees(2000000), AnnualRatePPM: 85_000, TenureMonths: 180, StartOn: "2026-01-05", EMI: rupees(20000)}
	mk := func(name, kind, parent, item string, l *models.LoanTerms) {
		in := ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: name, Kind: kind, CatalogueItemID: item, Loan: l}
		if parent != "" {
			in.ParentID = m.acc[parent]
		}
		m.acc[name] = e.add(t, in).ID
	}
	mk("savings", "savings", "", "", nil)
	mk("zerodha", "brokerage", "", "", nil)
	mk("flexi", "mutual_fund", "zerodha", m.fund(t, "1", "equity", "Flexi Cap Fund"), nil)
	mk("arb", "mutual_fund", "zerodha", m.fund(t, "2", "hybrid", "Arbitrage Fund"), nil)
	mk("fof", "mutual_fund", "zerodha", m.fund(t, "3", "other", "FoF Overseas"), nil)
	mk("hybrid", "mutual_fund", "zerodha", m.fund(t, "4", "hybrid", "Aggressive Hybrid Fund"), nil)
	mk("index", "mutual_fund", "zerodha", m.fund(t, "5", "other", "Index Funds"), nil)
	mk("stock", "stock", "zerodha", "", nil)
	mk("fd", "fixed_deposit", "", "", nil)
	mk("ppf", "ppf", "", "", nil)
	mk("gold", "gold", "", "", nil)
	mk("nps", "nps", "", "", nil)
	mk("lent", "money_lent", "", "", nil)
	mk("card", "credit_card", "", "", nil)
	mk("home", "home_loan", "", "", loan)
	return m
}

var fixtureRupees = map[string]int64{"savings": 50000, "zerodha": 10000, "flexi": 100000, "arb": 20000, "fof": 30000, "hybrid": 40000,
	"index": 20000, "stock": 30000, "fd": 60000, "ppf": 40000, "gold": 20000, "nps": 50000, "lent": 10000, "card": 8000, "home": 2000000}

// check records a check-in for the profile with every account at its fixture value, then edits applied.
func (m *mixEnv) check(t *testing.T, profile models.ID, date string, bal map[models.ID]int64, fx ...models.FXRate) {
	t.Helper()
	in := models.Checkin{ProfileID: profile, CheckedOn: date, FXRates: fx}
	for id, r := range bal {
		in.Balances = append(in.Balances, models.CheckinBalance{AccountID: id, Amount: rupees(r)})
	}
	if _, err := m.ck.Create(context.Background(), in); err != nil {
		t.Fatalf("check-in %s: %v", date, err)
	}
}

func (m *mixEnv) fixture(t *testing.T, date string) {
	t.Helper()
	bal := map[models.ID]int64{}
	for n, v := range fixtureRupees {
		bal[m.acc[n]] = v
	}
	m.check(t, m.sir.ID, date, bal)
}

func totals(d assetmix.Distribution) map[string]int64 {
	out := map[string]int64{}
	for _, s := range d.Slices {
		out[s.Class] = s.Total
	}
	return out
}

func wantTotals(t *testing.T, d assetmix.Distribution, want map[string]int64) {
	t.Helper()
	got := totals(d)
	for _, c := range []string{"equity", "intl_equity", "debt", "gold", "cash", "unclassified"} {
		if got[c] != rupees(want[c]) {
			t.Errorf("%s = %d, want %d", c, got[c], rupees(want[c]))
		}
	}
}

// T-96.2 and T-96.3: classes from the kind and from the fund's catalogue row.
func TestAssetMix_T96_02_03_Classify(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	m.acc["liquid"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "liquid", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "6", "debt", "Liquid Fund")}).ID
	m.acc["gld"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "gld", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "7", "other", "Gold ETF")}).ID
	m.acc["gld2"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "gld2", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "8", "", "Exchange Traded Funds (ETFs) - Gold ETF")}).ID
	m.acc["newEq"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "newEq", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "9", "equity", "Brand New Fund")}).ID
	m.acc["newOther"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "newOther", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "10", "other", "Brand New Fund")}).ID
	m.acc["retire"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "retire", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: m.fund(t, "11", "solution", "Retirement Fund")}).ID
	m.acc["unlinked"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "unlinked", Kind: "mutual_fund", ParentID: m.acc["zerodha"]}).ID
	user, _, err := NewCatalogueStore(m.db).AddUser(ctx, "in", "mf", "My own fund", m.clk.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.acc["user"] = m.add(t, ledger.CreateAccountInput{ProfileID: m.sir.ID, Name: "user", Kind: "mutual_fund", ParentID: m.acc["zerodha"], CatalogueItemID: user.ID}).ID

	want := map[string]string{"savings": "cash", "zerodha": "cash", "fd": "debt", "ppf": "debt", "gold": "gold", "stock": "equity", "nps": "unclassified",
		"flexi": "equity", "arb": "debt", "fof": "intl_equity", "gld": "gold", "gld2": "gold", "liquid": "debt", "hybrid": "unclassified", "index": "unclassified",
		"retire": "unclassified", "newEq": "equity", "newOther": "unclassified", "unlinked": "unclassified", "user": "unclassified"}
	for name, class := range want {
		a, err := NewLedgerStore(m.db).GetAccount(ctx, m.acc[name])
		if err != nil {
			t.Fatal(err)
		}
		if got, err := m.svc.Default(ctx, a); err != nil || got != class {
			t.Errorf("%s = %q, %v; want %q", name, got, err, class)
		}
	}
}

// T-96.4 and T-96.8: overrides win, one 100% row, second set replaces, clear restores; wrong kinds and classes refused.
func TestAssetMix_T96_04_08_SetClass(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	m.fixture(t, "2026-11-30")
	sir := scopeOf(t, m.sir.ID)
	for _, id := range []string{"fd", "savings", "lent"} {
		if err := m.svc.SetClass(ctx, m.acc[id], "equity"); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := m.svc.SetClass(ctx, m.acc["index"], "unclassified"); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("unknown class: %v", err)
	}
	if err := m.svc.SetClass(ctx, "nope", "equity"); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("unknown account: %v", err)
	}
	rows := func() (n int) {
		m.db.QueryRow(`SELECT COUNT(*) FROM account_asset_mix`).Scan(&n)
		return
	}
	if rows() != 0 {
		t.Fatalf("%d rows after refusals", rows())
	}
	for _, c := range []struct{ name, class string }{{"index", "equity"}, {"nps", "equity"}, {"stock", "intl_equity"}} {
		if err := m.svc.SetClass(ctx, m.acc[c.name], c.class); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.svc.SetClass(ctx, m.acc["index"], "gold"); err != nil { // replaces
		t.Fatal(err)
	}
	if err := m.svc.SetClass(ctx, m.acc["index"], "equity"); err != nil {
		t.Fatal(err)
	}
	if rows() != 3 {
		t.Errorf("%d rows, want one per account", rows())
	}
	d, err := m.svc.Distribution(ctx, sir)
	if err != nil {
		t.Fatal(err)
	}
	// equity: flexi 1,00,000 + index + nps; intl: fof + stock
	wantTotals(t, d, map[string]int64{"equity": 170000, "intl_equity": 60000, "debt": 120000, "gold": 20000, "cash": 60000, "unclassified": 40000})
	if err := m.svc.ClearClass(ctx, m.acc["nps"]); err != nil {
		t.Fatal(err)
	}
	if d, _ = m.svc.Distribution(ctx, sir); totals(d)["unclassified"] != rupees(90000) {
		t.Errorf("after clear: %v", totals(d))
	}
}

// T-96.5: the fixture's distribution, with the percentages and the accounts left out.
func TestAssetMix_T96_05_Distribution(t *testing.T) {
	m := newMixEnv(t)
	m.fixture(t, "2026-11-30")
	d, err := m.svc.Distribution(context.Background(), scopeOf(t, m.sir.ID))
	if err != nil {
		t.Fatal(err)
	}
	wantTotals(t, d, map[string]int64{"equity": 130000, "intl_equity": 30000, "debt": 120000, "gold": 20000, "cash": 60000, "unclassified": 110000})
	if d.Total != rupees(470000) || d.LeftOut != 0 {
		t.Errorf("total %d, left out %d", d.Total, d.LeftOut)
	}
	if d.Slices[0].BP != 2766 || d.Slices[5].BP != 2340 { // 130000/470000 = 27.66%, 110000/470000 = 23.40%
		t.Errorf("bp: equity %d, unclassified %d", d.Slices[0].BP, d.Slices[5].BP)
	}
	if got := d.Slices[2].Accounts; len(got) != 3 {
		t.Errorf("debt accounts %v", got)
	}
	for _, s := range d.Slices {
		for _, h := range s.Accounts {
			if h.AccountID == m.acc["lent"] || h.AccountID == m.acc["card"] || h.AccountID == m.acc["home"] {
				t.Errorf("%s in %s", h.Name, s.Class)
			}
		}
	}
}

// T-96.6: Household, one profile, and an archived account.
func TestAssetMix_T96_06_Scope(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	m.fixture(t, "2026-11-30")
	meera := m.add(t, ledger.CreateAccountInput{ProfileID: m.maya.ID, Name: "meera savings", Kind: "savings"})
	m.check(t, m.maya.ID, "2026-10-31", map[models.ID]int64{meera.ID: 30000})
	both, mayaOnly, sirOnly := scopeOf(t, m.sir.ID, m.maya.ID), scopeOf(t, m.maya.ID), scopeOf(t, m.sir.ID)
	cash := func(s models.Scope) int64 {
		d, err := m.svc.Distribution(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
		return totals(d)["cash"]
	}
	if cash(both) != rupees(90000) || cash(mayaOnly) != rupees(30000) || cash(sirOnly) != rupees(60000) { // an excluded profile is simply not in the Scope (D-141)
		t.Errorf("cash: both %d, maya %d, sir %d", cash(both), cash(mayaOnly), cash(sirOnly))
	}
	if err := m.led.ArchiveAccount(ctx, m.acc["savings"]); err != nil {
		t.Fatal(err)
	}
	if cash(sirOnly) != rupees(10000) {
		t.Errorf("archived account counted: %d", cash(sirOnly))
	}
}

// T-96.7: a USD account converts at the check-in's rate (the left-out case is in the usecase test).
func TestAssetMix_T96_07_Currency(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	usd := m.add(t, ledger.CreateAccountInput{ProfileID: m.maya.ID, Name: "usd", Kind: "savings", Currency: "USD"})
	scope := scopeOf(t, m.maya.ID)
	m.check(t, m.maya.ID, "2026-11-30", map[models.ID]int64{usd.ID: 1000}, models.FXRate{Currency: "USD", RateMicros: 80_000_000})
	d, err := m.svc.Distribution(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if totals(d)["cash"] != rupees(80000) || d.LeftOut != 0 {
		t.Errorf("rate 80: %v, left out %d", totals(d), d.LeftOut)
	}
}

// T-96.9: months carry the earlier check-in; before the first one is zero; overrides apply to every month.
func TestAssetMix_T96_09_History(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	sep := map[models.ID]int64{}
	for n := range fixtureRupees {
		sep[m.acc[n]] = 0
	}
	sep[m.acc["savings"]], sep[m.acc["nps"]] = 40000, 50000
	m.check(t, m.sir.ID, "2026-09-30", sep)
	m.fixture(t, "2026-11-30")
	if err := m.svc.SetClass(ctx, m.acc["nps"], "debt"); err != nil {
		t.Fatal(err)
	}
	h, err := m.svc.History(ctx, scopeOf(t, m.sir.ID), "2026-11", 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 4 || h[0].Month != "2026-08" || h[3].Month != "2026-11" {
		t.Fatalf("months: %+v", h)
	}
	wantTotals(t, h[0], nil)
	for _, i := range []int{1, 2} {
		wantTotals(t, h[i], map[string]int64{"cash": 40000, "debt": 50000})
	}
	wantTotals(t, h[3], map[string]int64{"equity": 130000, "intl_equity": 30000, "debt": 170000, "gold": 20000, "cash": 60000, "unclassified": 60000})
}

// T-96.10: the table survives a backup and restore, which copy the database file.
func TestAssetMix_T96_10_Backup(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	if _, err := e.db.Exec(`INSERT INTO account_asset_mix VALUES (?, 'equity', 10000)`, e.acc["ppfas"]); err != nil {
		t.Fatal(err)
	}
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`DELETE FROM account_asset_mix`); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM account_asset_mix WHERE asset_class = 'equity'`).Scan(&n)
	if n != 1 {
		t.Errorf("%d rows after restore, want 1", n)
	}
}

// History counts an account in the months it had a balance, even if archived since (it matches net worth); Distribution does not.
func TestAssetMix_History_ArchivedAccount(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	sep := map[models.ID]int64{}
	for n := range fixtureRupees {
		sep[m.acc[n]] = 0
	}
	sep[m.acc["savings"]], sep[m.acc["fd"]] = 40000, 60000
	m.check(t, m.sir.ID, "2026-09-30", sep)
	if err := m.led.ArchiveAccount(ctx, m.acc["fd"]); err != nil {
		t.Fatal(err)
	}
	sir := scopeOf(t, m.sir.ID)
	h, err := m.svc.History(ctx, sir, "2026-10", 2)
	if err != nil {
		t.Fatal(err)
	}
	wantTotals(t, h[0], map[string]int64{"cash": 40000, "debt": 60000})
	d, err := m.svc.Distribution(ctx, sir)
	if err != nil {
		t.Fatal(err)
	}
	wantTotals(t, d, map[string]int64{"cash": 40000})
}

// Archiving a user kind keeps its accounts in the kind's asset class.
func TestAssetMix_ArchivedKindKeepsClass(t *testing.T) {
	m := newMixEnv(t)
	ctx := context.Background()
	if _, err := m.db.Exec(`INSERT INTO kinds (id, label, nature, class, asset_class, created_at, updated_at) VALUES ('k1', 'Bullion', 'asset', 'investment', 'gold', 't', 't')`); err != nil {
		t.Fatal(err)
	}
	if err := m.packs.Load(ctx); err != nil {
		t.Fatal(err)
	}
	a := m.add(t, ledger.CreateAccountInput{ProfileID: m.maya.ID, Name: "Bars", Kind: "k1"})
	m.check(t, m.maya.ID, "2026-11-30", map[models.ID]int64{a.ID: 50000})
	m.db.Exec(`UPDATE kinds SET archived_at = 't' WHERE id = 'k1'`)
	if err := m.packs.Load(ctx); err != nil {
		t.Fatal(err)
	}
	d, err := m.svc.Distribution(ctx, scopeOf(t, m.maya.ID))
	if err != nil {
		t.Fatal(err)
	}
	if got := totals(d)["gold"]; got != rupees(50000) {
		t.Errorf("gold = %d, totals %v", got, totals(d))
	}
}
