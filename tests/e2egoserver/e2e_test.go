// Package e2egoserver drives the real munshiji binary over HTTP (step 14): it builds the binary,
// starts it on a free port with a temporary data directory, and walks through the product with a
// cookie jar, like a browser would. The browser suite (Playwright) lives in tests/e2e.
package e2egoserver

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const password = "correct-horse-1"

var (
	buildOnce sync.Once
	binary    string
	buildErr  error
)

// build compiles cmd/munshiji once for all tests.
func build(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "munshiji-e2e-bin-")
		if err != nil {
			buildErr = err
			return
		}
		binary = filepath.Join(dir, "munshiji")
		cmd := exec.Command("go", "build", "-o", binary, "./cmd/munshiji")
		cmd.Dir = filepath.Join("..", "..")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binary
}

type app struct {
	t      *testing.T
	base   string
	client *http.Client
}

// start runs the binary on a free port and waits until /healthz answers. It stops with the test.
func start(t *testing.T) *app {
	t.Helper()
	bin := build(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	cmd := exec.Command(bin, "serve")
	cmd.Env = append(os.Environ(), "MUNSHIJI_ADDR="+addr, "MUNSHIJI_DATA_DIR="+t.TempDir(), "MUNSHIJI_NO_BROWSER=1")
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(os.Interrupt)
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
		}
		if t.Failed() {
			t.Logf("server log:\n%s", logs.String())
		}
	})
	jar, _ := cookiejar.New(nil)
	a := &app{t: t, base: "http://" + addr, client: &http.Client{Jar: jar, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for i := 0; i < 100; i++ {
		if resp, err := http.Get(a.base + "/healthz"); err == nil {
			resp.Body.Close()
			return a
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("server did not start:\n%s", logs.String())
	return nil
}

// fresh is another browser: its own cookies, the same server.
func (a *app) fresh() *app {
	jar, _ := cookiejar.New(nil)
	return &app{t: a.t, base: a.base, client: &http.Client{Jar: jar, Timeout: a.client.Timeout, CheckRedirect: a.client.CheckRedirect}}
}

func (a *app) do(req *http.Request) (*http.Response, string) {
	a.t.Helper()
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func (a *app) get(path string) (*http.Response, string) {
	req, _ := http.NewRequest("GET", a.base+path, nil)
	return a.do(req)
}

func (a *app) post(path string, form url.Values) (*http.Response, string) {
	req, _ := http.NewRequest("POST", a.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", a.base) // what a browser sends
	return a.do(req)
}

func (a *app) page(path string) *goquery.Document {
	a.t.Helper()
	resp, body := a.get(path)
	if resp.StatusCode != 200 {
		a.t.Fatalf("GET %s = %d\n%.500s", path, resp.StatusCode, body)
	}
	d, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	return d
}

func (a *app) must(path string, form url.Values, want int) string {
	a.t.Helper()
	resp, body := a.post(path, form)
	if resp.StatusCode != want {
		a.t.Fatalf("POST %s = %d, want %d\n%.600s", path, resp.StatusCode, want, body)
	}
	return body
}

func txt(d *goquery.Document, sel string) string {
	return strings.Join(strings.Fields(d.Find(sel).First().Text()), " ")
}

// restoreUpload posts the Settings restore form.
func (a *app) restoreUpload(file []byte, confirm string) (*http.Response, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("confirm", confirm)
	fw, _ := mw.CreateFormFile("file", "backup.zip")
	fw.Write(file)
	mw.Close()
	req, _ := http.NewRequest("POST", a.base+"/settings/backup/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", a.base)
	return a.do(req)
}

// setup creates the owner through the real /setup page and returns the first profile's ID.
func (a *app) setup() (profile string) {
	a.t.Helper()
	if resp, _ := a.get("/"); resp.Header.Get("Location") != "/setup" {
		a.t.Fatalf("a fresh install sends / to %q", resp.Header.Get("Location"))
	}
	a.must("/setup", url.Values{"username": {"shubham"}, "password": {password}, "confirm": {password}}, http.StatusSeeOther)
	// with one profile /checkins/new skips the picker and renders the form
	slug, _ := a.page("/checkins/new").Find(`form input[name=profile]`).First().Attr("value")
	if slug == "" {
		a.t.Fatal("setup: no profile found on /checkins/new")
	}
	return slug
}

// T-14.1: setup, accounts, two check-ins, goal, summary, backup, restore, the same summary.
func TestE2E_T14_01_WholeProduct(t *testing.T) {
	a := start(t)
	profile := a.setup()

	// accounts: savings, card, FD, brokerage with a fund under it, a home loan with terms, money lent;
	// each opens at its January value, which the drawer requires (D-134)
	add := func(f url.Values) { f.Set("owner", profile); a.must("/accounts", f, http.StatusSeeOther) }
	add(url.Values{"name": {"HDFC Salary"}, "kind": {"savings"}, "current": {"2,00,000"}})
	add(url.Values{"name": {"ICICI Card"}, "kind": {"credit_card"}, "current": {"20,000"}})
	add(url.Values{"name": {"FD1"}, "kind": {"fixed_deposit"}, "current": {"1,00,000"}, "invested": {"1,00,000"}})
	add(url.Values{"name": {"Zerodha Coin"}, "kind": {"brokerage"}, "current": {"0"}})
	brokerage, _ := a.page("/accounts/drawer?kind=mutual_fund&owner=" + profile).Find(`select[name=parent] option[value!=""]`).First().Attr("value")
	if brokerage == "" {
		t.Fatal("the new brokerage is not offered as a parent")
	}
	add(url.Values{"name": {"PPFAS Flexi Cap"}, "kind": {"mutual_fund"}, "parent": {brokerage}, "current": {"50,000"}, "invested": {"50,000"}})
	add(url.Values{"name": {"Home loan"}, "kind": {"home_loan"}, "principal": {"30,00,000"}, "rate": {"8.5"}, "tenure": {"180"}, "start": {"2027-01-05"}, "emi": {"30,000"}, "current": {"30,00,000"}})
	add(url.Values{"name": {"Lent to Ramesh"}, "kind": {"money_lent"}, "current": {"0"}})

	ids := map[string]string{}
	a.page("/accounts").Find(`[data-testid=acct-row]`).Each(func(_ int, s *goquery.Selection) {
		ids[strings.TrimSpace(s.Find("b").Text())] = s.AttrOr("data-id", "")
	})
	ids["Zerodha Coin"] = ids["Unused funds"] // a brokerage with holdings shows its own balance as "Unused funds" (D-065)
	delete(ids, "Unused funds")
	if len(ids) != 7 {
		t.Fatalf("accounts = %v", ids)
	}
	balances := func(date string, v map[string]string) url.Values {
		f := url.Values{"profile": {profile}, "date": {date}}
		for name, amount := range v {
			f.Set("acc."+ids[name], amount)
		}
		return f
	}

	// check-in 1 is the baseline
	a.must("/checkins", balances("2027-01-31", map[string]string{"HDFC Salary": "2,00,000", "ICICI Card": "20,000", "FD1": "1,00,000",
		"Zerodha Coin": "0", "PPFAS Flexi Cap": "50,000", "Home loan": "30,00,000", "Lent to Ramesh": "0"}), http.StatusSeeOther)

	// check-in 2: the fixture February. The live panel agrees before it is saved (T-13.4).
	feb := balances("2027-02-28", map[string]string{"HDFC Salary": "2,90,000", "ICICI Card": "25,000", "FD1": "1,00,000",
		"Zerodha Coin": "0", "PPFAS Flexi Cap": "61,000", "Home loan": "29,95,000", "Lent to Ramesh": "0"})
	feb.Set("con."+ids["PPFAS Flexi Cap"]+".0.val", "10,000") // dated entries (D-084); no date = the check-in date
	feb.Set("con."+ids["Home loan"]+".0.val", "30,000")
	feb.Set("inc.0.name", "Salary")
	feb.Set("inc.0.val", "1,50,000")
	feb.Set("exp.0.acc", ids["HDFC Salary"])
	feb.Set("exp.0.cat", "Groceries")
	feb.Set("exp.0.val", "12,000")
	feb.Set("exp.1.acc", ids["ICICI Card"])
	feb.Set("exp.1.cat", "Dining out")
	feb.Set("exp.1.val", "5,000")
	_, panel := a.post("/checkins/preview", feb)
	pd, _ := goquery.NewDocumentFromReader(strings.NewReader(panel))
	if txt(pd, `[data-testid=live-moneyout]`) != "₹50,000 · 33%" { // transactions are off (D-121): the typed expenses are ignored
		t.Errorf("live panel: money out %q", txt(pd, `[data-testid=live-moneyout]`))
	}
	a.must("/checkins", feb, http.StatusSeeOther)

	// the dashboard shows money out 50,000
	d := a.page("/")
	if got := d.Find(`[data-testid=kpi-money-out]`).AttrOr("data-paise", ""); got != "5000000" {
		t.Errorf("dashboard money out = %q paise", got)
	}
	if d = a.page("/loans"); txt(d, `[data-testid=stat-outstanding] .v`) != "₹29,95,000" {
		t.Errorf("loan outstanding = %q", txt(d, `[data-testid=stat-outstanding] .v`))
	}

	// a goal funded 50% from HDFC: ₹2,90,000 x 50% = ₹1,45,000
	a.must("/goals", url.Values{"name": {"Emergency fund"}, "target": {"5,00,000"}, "member": {profile}, "pct." + ids["HDFC Salary"]: {"50"}}, http.StatusSeeOther)
	if card := txt(a.page("/goals"), `[data-testid=goal-card]`); !strings.Contains(card, "Emergency fund") || !strings.Contains(card, "₹1.4 L") && !strings.Contains(card, "₹1.5 L") {
		t.Errorf("goal card = %q", card)
	}

	// the monthly summary, then a backup
	summary := func() string {
		d := a.page("/reports?tab=summary&from=2027-01&to=2027-02")
		return txt(d, `[data-testid=sum-total]`) + " | " + txt(d, `[data-testid=sum-row]`)
	}
	before := summary()
	if !strings.Contains(before, "₹1,50,000") || !strings.Contains(before, "₹50,000 · 33%EMI ₹30,000 / Other ₹20,000") {
		t.Fatalf("summary = %q", before)
	}
	resp, backupZip := a.get("/settings/backup/download")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("backup download = %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// change things: delete February. The summary is no longer the same.
	febID := ""
	a.page("/accounts?tab=history").Find(`[data-testid=ci-row]`).Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "Feb 2027") {
			febID = strings.TrimPrefix(s.Find(`[data-testid=edit]`).AttrOr("href", ""), "/checkins/")
		}
	})
	if febID == "" {
		t.Fatal("no February check-in in the list")
	}
	a.must("/checkins/"+febID+"/delete", nil, http.StatusSeeOther)
	if summary() == before {
		t.Fatal("deleting a check-in changed nothing")
	}

	// restore the backup: everyone is signed out, and after signing in the summary is as before
	resp, _ = a.restoreUpload([]byte(backupZip), "RESTORE")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("restore = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if resp, _ := a.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("still signed in after a restore")
	}
	a.must("/login", url.Values{"username": {"shubham"}, "password": {password}}, http.StatusSeeOther)
	if after := summary(); after != before {
		t.Errorf("summary after the restore:\n%s\nbefore:\n%s", after, before)
	}
	if d = a.page("/goals"); d.Find(`[data-testid=goal-card]`).Length() != 1 {
		t.Error("the goal is gone after the restore")
	}
}

// T-14.2: five wrong passwords lock a login for a minute; other logins are not affected. (The
// minute itself runs on a fake clock in the usecase tests; the binary uses the real one.)
func TestE2E_T14_02_LockoutAndRecovery(t *testing.T) {
	a := start(t)
	a.setup()
	a.must("/settings/logins", url.Values{"username": {"maya"}, "password": {"temporary-pass-1"}}, http.StatusSeeOther)

	other := a.fresh()
	for i := 0; i < 5; i++ {
		if resp, _ := other.post("/login", url.Values{"username": {"maya"}, "password": {"wrong-password-1"}}); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("wrong password %d = %d", i+1, resp.StatusCode)
		}
	}
	resp, body := other.post("/login", url.Values{"username": {"maya"}, "password": {"temporary-pass-1"}}) // the right one
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "Too many attempts") {
		t.Fatalf("6th attempt = %d", resp.StatusCode)
	}
	if resp, _ := other.post("/login", url.Values{"username": {"shubham"}, "password": {password}}); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("another login while maya is locked = %d", resp.StatusCode)
	}
}

// T-14.3: a backup from a newer schema is refused, nothing changes, and the app keeps serving.
func TestE2E_T14_03_NewerSchemaRefused(t *testing.T) {
	a := start(t)
	profile := a.setup()
	a.must("/accounts", url.Values{"name": {"HDFC Salary"}, "kind": {"savings"}, "owner": {profile}, "current": {"2,00,000"}}, http.StatusSeeOther)
	_, backupZip := a.get("/settings/backup/download")

	newer := rewriteManifest(t, []byte(backupZip), func(m map[string]any) { m["schema_version"] = 99 })
	resp, body := a.restoreUpload(newer, "RESTORE")
	d, _ := goquery.NewDocumentFromReader(strings.NewReader(body))
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(txt(d, `[data-testid=restore-error]`), "newer version") {
		t.Fatalf("restore of a newer backup = %d %q", resp.StatusCode, txt(d, `[data-testid=restore-error]`))
	}
	// still up, still signed in, data intact
	if resp, _ := a.get("/healthz"); resp.StatusCode != 200 {
		t.Error("healthz down")
	}
	if rows := a.page("/accounts").Find(`[data-testid=acct-row]`).Length(); rows != 1 {
		t.Errorf("accounts after a refused restore = %d", rows)
	}
	// a damaged backup is refused the same way
	if resp, _ := a.restoreUpload([]byte("not a zip"), "RESTORE"); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("garbage restore = %d", resp.StatusCode)
	}
}

// rewriteManifest returns the zip with manifest.json edited.
func rewriteManifest(t *testing.T, in []byte, edit func(map[string]any)) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(in), int64(len(in)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "manifest.json" {
			var m map[string]any
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			edit(m)
			data, _ = json.Marshal(m)
		}
		w, _ := zw.Create(f.Name)
		w.Write(data)
	}
	zw.Close()
	return out.Bytes()
}
