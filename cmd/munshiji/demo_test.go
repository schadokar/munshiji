package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/schadokar/munshiji/internal/config"
	handlers "github.com/schadokar/munshiji/internal/handlers/http"
	"github.com/schadokar/munshiji/internal/models"
)

// demoApp builds an app on an empty temp database the way `munshiji demo` does, with "today" pinned.
func demoApp(t *testing.T, today string) *app {
	t.Helper()
	dir := t.TempDir()
	a, err := newApp(context.Background(), config.Config{DataDir: dir, Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Close() })
	if err := seedDemo(context.Background(), a.db, today); err != nil {
		t.Fatal(err)
	}
	if err := a.cat.Import(context.Background()); err != nil {
		t.Fatal(err)
	}
	// seedDemo ran with foreign keys off: every catalogue link must exist once the catalogue is in.
	if n := count(t, a.db, "SELECT count(*) FROM pragma_foreign_key_check"); n != 0 {
		t.Fatalf("%d dangling foreign keys after seed and catalogue import", n)
	}
	return a
}

func count(t *testing.T, db *sql.DB, q string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// signedIn serves the app and returns a client that has signed in as demo.
func signedIn(t *testing.T, a *app, demo bool) (*http.Client, string) {
	t.Helper()
	a.web.Demo = demo
	ts := httptest.NewServer(handlers.NewServer(a.web).Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.PostForm(ts.URL+"/login", url.Values{"username": {"demo"}, "password": {"demo1234"}})
	if err != nil || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign in: %v %v", resp, err)
	}
	c.CheckRedirect = nil
	if resp, err = c.Get(ts.URL + "/scope?to=household"); err != nil {
		t.Fatal(err)
	}
	return c, ts.URL
}

func get(t *testing.T, c *http.Client, u string) (int, string) {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestDemo_T52_1_SeedLoadsAndRepeats(t *testing.T) {
	tables := []string{"household", "logins", "profiles", "categories", "accounts", "loan_details", "loan_rates", "checkins",
		"checkin_balances", "checkin_income", "checkin_contributions", "transactions", "commitments", "goals", "goal_members", "goal_allocations", "account_entries"}
	var first []int
	for run := 0; run < 2; run++ {
		a := demoApp(t, "2027-03-15")
		var got []int
		for _, tb := range tables {
			got = append(got, count(t, a.db, "SELECT count(*) FROM "+tb))
		}
		if run == 0 {
			first = got
			for i, n := range got {
				if n == 0 {
					t.Errorf("%s is empty", tables[i])
				}
			}
		} else if fmt.Sprint(got) != fmt.Sprint(first) {
			t.Errorf("row counts differ between fresh applies: %v vs %v", first, got)
		}
	}
}

func TestDemo_T52_2_Dates(t *testing.T) {
	a := demoApp(t, "2027-03-15")
	rows, err := a.db.Query("SELECT DISTINCT checked_on FROM checkins ORDER BY checked_on")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var d string
		rows.Scan(&d)
		got = append(got, d)
	}
	rows.Close()
	if want := "[2026-09-30 2026-10-31 2026-11-30 2026-12-31 2027-01-31 2027-02-28]"; fmt.Sprint(got) != want {
		t.Fatalf("check-ins %v, want %s", got, want)
	}
	// Every transaction falls after its profile's first check-in and up to its last, so inside some period.
	if n := count(t, a.db, `SELECT count(*) FROM transactions t WHERE occurred_on <= (SELECT min(checked_on) FROM checkins WHERE profile_id = t.profile_id)
		OR occurred_on > (SELECT max(checked_on) FROM checkins WHERE profile_id = t.profile_id)`); n != 0 {
		t.Errorf("%d transactions outside the check-in periods", n)
	}
	for _, q := range []string{"SELECT count(*) FROM transactions WHERE occurred_on > '2027-03-15'", "SELECT count(*) FROM checkins WHERE checked_on > '2027-03-15'",
		"SELECT count(*) FROM checkin_contributions WHERE paid_on > '2027-03-15'"} {
		if n := count(t, a.db, q); n != 0 {
			t.Errorf("%s = %d", q, n)
		}
	}
}

// Month-end edges (31st, 1st, leap day) still give six distinct check-in dates.
func TestDemo_T52_2_MonthEdges(t *testing.T) {
	for _, today := range []string{"2027-03-31", "2027-01-01", "2028-02-29", "2027-12-31"} {
		a := demoApp(t, today)
		if n := count(t, a.db, "SELECT count(DISTINCT checked_on) FROM checkins WHERE checked_on < ?", today); n != 6 {
			t.Errorf("today %s: %d check-in dates", today, n)
		}
	}
}

func TestDemo_T52_3_SignIn(t *testing.T) {
	a := demoApp(t, "")
	ctx := context.Background()
	if _, _, err := a.auth.Login(ctx, "demo", "demo1234"); err != nil {
		t.Fatalf("demo / demo1234: %v", err)
	}
	if _, _, err := a.auth.Login(ctx, "demo", "wrong-password"); err == nil {
		t.Fatal("wrong password accepted")
	}
}

func TestDemo_T52_4_EveryPageAndTotals(t *testing.T) {
	a := demoApp(t, "2027-03-15")
	c, base := signedIn(t, a, true)
	pages := []string{"/", "/checkins", "/checkins/ck-m-6", "/checkins/ck-a-3", "/checkins/new", "/accounts", "/loans", "/goals",
		"/reports", "/reports?tab=timeline", "/commitments", "/settings", "/settings/profiles", "/settings/logins"}
	var dash string
	for _, p := range pages {
		code, body := get(t, c, base+p)
		if code != http.StatusOK || strings.Contains(body, "template:") || strings.Contains(body, "executing") {
			t.Errorf("GET %s = %d", p, code)
		}
		if p == "/" {
			dash = body
		}
	}
	// Hand-computed (see the header of demo.sql): household net worth at the latest check-in is
	// Meera 2,038,000 assets - 695,000 owed = 1,343,000, plus Arjun 1,062,000 - 1,125,000 = -63,000, so 1,280,000.
	if !strings.Contains(dash, `data-testid="nw-value" data-paise="128000000"`) {
		t.Errorf("dashboard net worth is not ₹12,80,000:\n%s", dash)
	}
	// Meera's latest month: spending = income 150,000 + cash 524,000 - cash 568,000 - SIPs and EMIs 44,000 + interest 5,000 = 67,000.
	v, err := a.web.Checkins.Get(context.Background(), "ck-m-6")
	if err != nil {
		t.Fatal(err)
	}
	if v.Figures.Spending.Minor != 6_700_000 {
		t.Errorf("Meera's spending = %d paise, want 6700000", v.Figures.Spending.Minor)
	}
	// Every check-in is coherent: no negative spending or untracked.
	list, err := a.web.Checkins.List(context.Background(), mustScope(t, "p-1-meera", "p-2-arjun"), "", "")
	if err != nil || len(list) != 12 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	for _, v := range list {
		if v.Figures.Warning {
			t.Errorf("check-in %s %s has a negative spending or untracked figure: %+v", v.ProfileID, v.CheckedOn, v.Figures)
		}
	}
}

func mustScope(t *testing.T, ids ...models.ID) models.Scope {
	t.Helper()
	s, err := models.NewScope(ids...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDemo_DefaultProfileIsArjun(t *testing.T) {
	a := demoApp(t, "")
	a.web.Demo = true
	ts := httptest.NewServer(handlers.NewServer(a.web).Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if _, err := c.PostForm(ts.URL+"/login", url.Values{"username": {"demo"}, "password": {"demo1234"}}); err != nil {
		t.Fatal(err)
	}
	_, body := get(t, c, ts.URL+"/accounts")
	if !strings.Contains(body, "Home loan") || strings.Contains(body, "Education loan") {
		t.Errorf("a fresh demo sign-in does not show Arjun's accounts only")
	}
}

func TestDemo_T52_7_BannerOnlyInDemoMode(t *testing.T) {
	a := demoApp(t, "")
	const banner = "Demo: sample data, reset on next start."
	for _, demo := range []bool{true, false} {
		c, base := signedIn(t, a, demo)
		for _, p := range []string{"/", "/accounts", "/settings"} {
			_, body := get(t, c, base+p)
			if has := strings.Contains(body, banner); has != demo {
				t.Errorf("demo=%v GET %s: banner present = %v", demo, p, has)
			}
		}
		anon := &http.Client{}
		_, body := get(t, anon, base+"/login")
		if has := strings.Contains(body, `data-testid="demo-hint"`); has != demo {
			t.Errorf("demo=%v: sign-in hint present = %v", demo, has)
		}
		if has := strings.Contains(body, banner); has != demo {
			t.Errorf("demo=%v: sign-in banner present = %v", demo, has)
		}
	}
	t.Setenv("MUNSHIJI_ADDR", "")
	cfg, err := demoConfig(config.Config{DataDir: t.TempDir(), Addr: "127.0.0.1:7070"})
	if err != nil || cfg.Addr != "127.0.0.1:7071" {
		t.Errorf("default demo addr = %q, %v", cfg.Addr, err)
	}
	t.Setenv("MUNSHIJI_ADDR", "127.0.0.1:9999")
	if cfg, _ = demoConfig(config.Config{DataDir: t.TempDir(), Addr: "127.0.0.1:9999"}); cfg.Addr != "127.0.0.1:9999" {
		t.Errorf("MUNSHIJI_ADDR ignored: %q", cfg.Addr)
	}
}

// runDemo starts `munshiji demo`, waits until it answers, then stops it.
func runDemo(t *testing.T, addr string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"demo"}, os.Stdin, io.Discard) }()
	var err error
	for i := 0; i < 100; i++ {
		var resp *http.Response
		if resp, err = http.Get("http://" + addr + "/healthz"); err == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestDemo_T52_5_And_6_IsolatedAndFresh(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	dir := t.TempDir()
	t.Setenv("MUNSHIJI_DATA_DIR", dir)
	t.Setenv("MUNSHIJI_ADDR", addr)
	real := filepath.Join(dir, "munshiji.db") // not a database: the demo must never open it
	marker := []byte("real data, do not touch")
	if err := os.WriteFile(real, marker, 0o600); err != nil {
		t.Fatal(err)
	}

	runDemo(t, addr)
	if got, _ := os.ReadFile(real); string(got) != string(marker) {
		t.Fatalf("real munshiji.db changed: %q", got)
	}
	demoDB := filepath.Join(dir, "demo", "munshiji.db")
	extra := func() {
		db, err := sql.Open("sqlite", demoDB)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if n := count(t, db, "SELECT count(*) FROM profiles"); n != 2 {
			t.Fatalf("profiles = %d, want 2 (a leftover from the last run?)", n)
		}
		if _, err := db.Exec("INSERT INTO profiles (id, name, created_at, updated_at) VALUES ('p-extra', 'Extra', 'x', 'x')"); err != nil {
			t.Fatal(err)
		}
	}
	extra() // add a row to the demo database ...
	runDemo(t, addr)
	extra() // ... and the next start has wiped it (this call fails if Extra is still there)
	if got, _ := os.ReadFile(real); string(got) != string(marker) {
		t.Fatalf("real munshiji.db changed: %q", got)
	}
}

// T-101.1 / T-101.2 / T-101.3: the demo sign-in box and prefilled fields; normal mode is unchanged.
// The e2e server is not in demo mode, so T-101.3 posts the prefilled values here.
func TestDemo_T101_SignInPrefilled(t *testing.T) {
	a := demoApp(t, "")
	login := func(demo bool, user string) *goquery.Document {
		a.web.Demo = demo
		ts := httptest.NewServer(handlers.NewServer(a.web).Handler())
		t.Cleanup(ts.Close)
		resp, err := http.Get(ts.URL + "/login")
		if user != "" {
			resp, err = http.PostForm(ts.URL+"/login", url.Values{"username": {user}, "password": {"wrong-password-1"}})
		}
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		d, _ := goquery.NewDocumentFromReader(resp.Body)
		return d
	}
	val := func(d *goquery.Document, n string) string { return d.Find("input[name="+n+"]").AttrOr("value", "") }

	d := login(true, "")
	hint := d.Find(`.notice[data-testid=demo-hint]`)
	for _, w := range []string{"Demo login", "Username: demo", "Password: demo1234"} {
		if !strings.Contains(hint.Text(), w) {
			t.Errorf("demo hint %q lacks %q", hint.Text(), w)
		}
	}
	if hint.Find("br, p, div").Length() < 2 {
		t.Error("hint lines should be separate elements")
	}
	if val(d, "username") != "demo" || val(d, "password") != "demo1234" {
		t.Errorf("prefill = %q / %q", val(d, "username"), val(d, "password"))
	}
	if u := val(login(true, "arjun"), "username"); u != "arjun" {
		t.Errorf("posted-back username = %q", u)
	}
	// T-101.3: the prefilled values sign in
	a.web.Demo = true
	ts := httptest.NewServer(handlers.NewServer(a.web).Handler())
	t.Cleanup(ts.Close)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if resp, err := noFollow.PostForm(ts.URL+"/login", url.Values{"username": {val(d, "username")}, "password": {val(d, "password")}}); err != nil || resp.StatusCode != http.StatusSeeOther {
		t.Errorf("prefilled sign-in = %v %v", resp, err)
	}

	d = login(false, "")
	if d.Find(`[data-testid=demo-hint]`).Length() != 0 || val(d, "username") != "" || val(d, "password") != "" {
		t.Error("normal mode should have no hint and empty fields")
	}
}
