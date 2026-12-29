package handlers

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/backupdir"
	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/adapters/csvexport"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
	"github.com/schadokar/munshiji/internal/usecase/auth"
	"github.com/schadokar/munshiji/internal/usecase/backup"
	cat "github.com/schadokar/munshiji/internal/usecase/catalogue"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
	"github.com/schadokar/munshiji/internal/usecase/commitment"
	"github.com/schadokar/munshiji/internal/usecase/export"
	"github.com/schadokar/munshiji/internal/usecase/goal"
	"github.com/schadokar/munshiji/internal/usecase/household"
	"github.com/schadokar/munshiji/internal/usecase/insight"
	"github.com/schadokar/munshiji/internal/usecase/kinds"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/loan"
	"github.com/schadokar/munshiji/internal/usecase/market"
	"github.com/schadokar/munshiji/internal/usecase/record"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

const pw = "correct-horse-1"

// rupees converts whole rupees to paise (C-9: fixture amounts are multiples of 100 rupees).
func rupees(n int64) int64 { return n * 100 }

// env is the real app on a temporary SQLite file behind httptest, with "Shubham's February" seeded
// through the usecases.
type env struct {
	t      *testing.T
	deps   Deps
	srv    *Server
	ts     *httptest.Server
	client *http.Client
	clk    *clock.Fake
	db     *sql.DB

	owner, member models.Login
	sir, priya    models.Profile
	acc           map[string]models.ID
	jan, feb      models.Checkin
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	clk := clock.NewFake(time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC))
	profiles, tags, ledgerStore := sqlite.NewProfileStore(db), sqlite.NewTagStore(db), sqlite.NewLedgerStore(db)
	packs := market.New(packyaml.Source{}, sqlite.NewKindsStore(db), clk)
	if err := packs.Load(ctx); err != nil {
		t.Fatal(err)
	}
	catalogueSvc := cat.New(catalogue.Embedded{}, sqlite.NewCatalogueStore(db), clk)
	ck := checkin.New(sqlite.NewCheckinStore(db), ledgerStore, ledgerStore, profiles, packs, clk)
	loans := loan.New(sqlite.NewLoanStore(db), ck, profiles, clk)
	dataDir := t.TempDir()
	bk := backup.New(backup.Config{DataDir: dataDir, AppVersion: "v-test"}, sqlite.NewBackupStore(db), sqlite.NewAuthStore(db), backupdir.FS{}, clk, packs, catalogueSvc)
	cm := commitment.New(sqlite.NewCommitmentStore(db), ledgerStore, profiles, clk)
	led := ledger.New(ledgerStore, profiles, tags, sqlite.NewCatalogueStore(db), packs, clk)
	rep := report.New(ck, ledgerStore, profiles, loans, packs)
	deps := Deps{
		Insights: insight.New(sqlite.NewInsightStore(db), cm, led, loans, rep, packs, clk),
		Backup:   bk, Export: export.New(ck, ledgerStore, ledgerStore, profiles, packs, csvexport.Encoder{}),
		Auth: auth.New(sqlite.NewAuthStore(db), clk, packs, catalogueSvc), Household: household.New(profiles, tags, clk),
		Ledger: ledger.New(ledgerStore, profiles, tags, sqlite.NewCatalogueStore(db), packs, clk), Checkins: ck, Loans: loans, Records: record.New(sqlite.NewRecordStore(db), ledgerStore, clk),
		Commitments: commitment.New(sqlite.NewCommitmentStore(db), ledgerStore, profiles, clk),
		Goals:       goal.New(sqlite.NewGoalStore(db), ledgerStore, profiles, ck, packs, clk), Report: report.New(ck, ledgerStore, profiles, loans, packs),
		AssetMix:  assetmix.New(sqlite.NewAssetMixStore(db), ledgerStore, sqlite.NewCatalogueStore(db), ck, packs),
		Kinds:     kinds.New(sqlite.NewKindsStore(db), sqlite.NewAuthStore(db), packs, clk),
		Catalogue: catalogueSvc, Market: packs, Clock: clk, Version: "v-test", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	srv := NewServer(deps)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &env{t: t, deps: deps, srv: srv, ts: ts, client: client, clk: clk, db: db, acc: map[string]models.ID{}}
}

// newSeeded sets the household up through the real /setup page, then adds Priya, a member login,
// the fixture accounts and the January and February check-ins.
func newSeeded(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	ctx := context.Background()
	resp, _ := e.post("/setup", url.Values{"username": {"shubham"}, "password": {pw}, "confirm": {pw}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("setup: %d", resp.StatusCode)
	}
	ps, _ := e.deps.Household.ListProfiles(ctx, false)
	e.sir = ps[0]
	var err error
	if e.priya, err = e.deps.Household.CreateProfile(ctx, "Priya"); err != nil {
		t.Fatal(err)
	}
	l, _ := e.deps.Auth.Validate(ctx, e.sessionToken())
	e.owner = l
	if e.member, err = e.deps.Auth.AddLogin(ctx, e.owner.ID, "maya", pw); err != nil {
		t.Fatal(err)
	}

	mk := func(name, kind string, owner models.ID, parent string, terms *models.LoanTerms) {
		in := ledger.CreateAccountInput{ProfileID: owner, Name: name, Kind: kind, Loan: terms}
		if parent != "" {
			in.ParentID = e.acc[parent]
		}
		a, err := e.deps.Ledger.CreateAccount(ctx, in)
		if err != nil {
			t.Fatalf("account %s: %v", name, err)
		}
		e.acc[name] = a.ID
	}
	mk("HDFC Salary", "savings", e.sir.ID, "", nil)
	mk("ICICI Card", "credit_card", e.sir.ID, "", nil)
	mk("FD1", "fixed_deposit", e.sir.ID, "", nil)
	mk("Zerodha Coin", "brokerage", e.sir.ID, "", nil)
	mk("PPFAS Flexi Cap", "mutual_fund", e.sir.ID, "Zerodha Coin", nil)
	mk("Home loan", "home_loan", e.sir.ID, "", &models.LoanTerms{Principal: rupees(3000000), AnnualRatePPM: 85_000, TenureMonths: 180, StartOn: "2027-01-05", EMI: rupees(30000)})
	mk("Lent to Ramesh", "money_lent", e.sir.ID, "", nil)
	mk("SBI Savings", "savings", e.priya.ID, "", nil)

	cats := map[string]models.ID{}
	list, _ := e.deps.Ledger.ListCategories(ctx, "", false)
	for _, c := range list {
		cats[c.Type+":"+c.Name] = c.ID
	}
	bal := func(pairs ...any) (out []models.CheckinBalance) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, models.CheckinBalance{AccountID: e.acc[pairs[i].(string)], Amount: rupees(pairs[i+1].(int64))})
		}
		return
	}
	e.jan = models.Checkin{ProfileID: e.sir.ID, CheckedOn: "2027-01-31", Balances: bal("HDFC Salary", int64(200000), "ICICI Card", int64(20000), "FD1", int64(100000),
		"Zerodha Coin", int64(0), "PPFAS Flexi Cap", int64(50000), "Home loan", int64(3000000), "Lent to Ramesh", int64(0))}
	e.feb = models.Checkin{ProfileID: e.sir.ID, CheckedOn: "2027-02-28",
		Income:        []models.IncomeLine{{CategoryID: cats["income:Salary"], Amount: rupees(150000)}},
		Contributions: []models.Contribution{{AccountID: e.acc["PPFAS Flexi Cap"], Amount: rupees(10000), PaidOn: "2027-02-10"}, {AccountID: e.acc["Home loan"], Amount: rupees(30000), PaidOn: "2027-02-05"}},
		Balances: bal("HDFC Salary", int64(290000), "ICICI Card", int64(25000), "FD1", int64(100000), "Zerodha Coin", int64(0),
			"PPFAS Flexi Cap", int64(61000), "Home loan", int64(2995000), "Lent to Ramesh", int64(0)),
		Transactions: []models.Transaction{
			{FromAccountID: e.acc["HDFC Salary"], FromAmount: rupees(12000), CategoryID: cats["expense:Groceries"]},
			{FromAccountID: e.acc["ICICI Card"], FromAmount: rupees(5000), CategoryID: cats["expense:Dining out"]},
		}}
	for _, c := range []*models.Checkin{&e.jan, &e.feb} {
		saved, err := e.deps.Checkins.Create(ctx, *c)
		if err != nil {
			t.Fatalf("check-in %s: %v", c.CheckedOn, err)
		}
		c.ID = saved.ID
	}
	e.get("/scope?to=household") // most tests read the combined view; TestScope_Cookie covers the default
	return e
}

func (e *env) sessionToken() string {
	u, _ := url.Parse(e.ts.URL)
	for _, c := range e.client.Jar.Cookies(u) {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

func (e *env) do(req *http.Request) (*http.Response, string) {
	e.t.Helper()
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func (e *env) get(path string) (*http.Response, string) {
	e.t.Helper()
	req, _ := http.NewRequest("GET", e.ts.URL+path, nil)
	return e.do(req)
}

func (e *env) post(path string, form url.Values) (*http.Response, string) {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.ts.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return e.do(req)
}

func doc(t *testing.T, body string) *goquery.Document {
	t.Helper()
	d, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func text(d *goquery.Document, sel string) string {
	return strings.TrimSpace(d.Find(sel).First().Text())
}

func (e *env) page(path string) (*goquery.Document, string) {
	e.t.Helper()
	resp, body := e.get(path)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("GET %s = %d\n%s", path, resp.StatusCode, body)
	}
	return doc(e.t, body), body
}

var errBoom = &boom{}

type boom struct{}

func (*boom) Error() string { return "secret detail" }

func mustURL(s string) *url.URL { u, _ := url.Parse(s); return u }

// newAnon is a client with no cookies, for the signed-out cases.
func newAnon(e *env) *env {
	jar, _ := cookiejar.New(nil)
	c := *e
	c.client = &http.Client{Jar: jar, CheckRedirect: e.client.CheckRedirect}
	return &c
}

func goalInput(name string, target int64, on string, members []models.ID, allocs ...models.Allocation) goal.Input {
	return goal.Input{Name: name, TargetAmount: target, TargetOn: on, Members: members, Allocations: allocs}
}

// addAccount creates an account through the usecase; parent is another fixture account's name.
func (e *env) addAccount(name, kind string, owner models.ID, parent, currency string) models.ID {
	e.t.Helper()
	in := ledger.CreateAccountInput{ProfileID: owner, Name: name, Kind: kind, Currency: currency}
	if parent != "" {
		in.ParentID = e.acc[parent]
	}
	a, err := e.deps.Ledger.CreateAccount(e.t.Context(), in)
	if err != nil {
		e.t.Fatal(err)
	}
	e.acc[name] = a.ID
	return a.ID
}
