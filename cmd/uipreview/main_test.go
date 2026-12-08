package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type env struct {
	t   *testing.T
	app *app
	now time.Time
}

func newEnv(t *testing.T, setupDone bool) *env {
	e := &env{t: t, now: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	e.app = newApp(setupDone, func() time.Time { return e.now })
	return e
}

func (e *env) do(method, path string, form url.Values, cookies ...*http.Cookie) *http.Response {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.app.handler().ServeHTTP(rec, req)
	return rec.Result()
}

func doc(t *testing.T, res *http.Response) *goquery.Document {
	t.Helper()
	d, err := goquery.NewDocumentFromReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func loc(res *http.Response) string { return res.Header.Get("Location") }

func login(e *env, user, pass string) *http.Response {
	return e.do("POST", "/login", url.Values{"username": {user}, "password": {pass}, "next": {"/"}})
}

func session(res *http.Response) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == "session" {
			return c
		}
	}
	return nil
}

func TestStaticServed(t *testing.T) { // UT-0.2
	e := newEnv(t, true)
	cases := map[string]string{
		"/static/css/app.css": "text/css",
		"/static/fonts/jetbrains-mono-latin-400-normal.woff2": "font/woff2",
		"/static/fonts/jetbrains-mono-latin-700-normal.woff2": "font/woff2",
		"/static/vendor/htmx.min.js":                          "javascript",
		"/static/vendor/echarts.min.js":                       "javascript",
	}
	for path, ct := range cases {
		res := e.do("GET", path, nil)
		if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), ct) {
			t.Errorf("%s: status %d, type %q, want %q", path, res.StatusCode, res.Header.Get("Content-Type"), ct)
		}
	}
}

func TestNoExternalURL(t *testing.T) { // UT-0.3, UT-1
	e := newEnv(t, false)
	for _, p := range []string{"/setup", "/setup?step=2"} {
		assertLocal(t, e, p)
	}
	e = newEnv(t, true)
	assertLocal(t, e, "/login")
}

func assertLocal(t *testing.T, e *env, path string) {
	t.Helper()
	b, _ := io.ReadAll(e.do("GET", path, nil).Body)
	for _, u := range regexp.MustCompile(`https?://[^"'\s)]+`).FindAllString(string(b), -1) {
		if !strings.HasPrefix(u, "http://127.0.0.1") {
			t.Errorf("%s: external URL %s", path, u)
		}
	}
}

func TestFreshInstallRedirectsToSetup(t *testing.T) { // L-01
	e := newEnv(t, false)
	res := e.do("GET", "/", nil)
	if res.StatusCode != 303 || loc(res) != "/setup" {
		t.Fatalf("got %d %q", res.StatusCode, loc(res))
	}
	// step 1 (UT-1.1): market choice
	d := doc(t, e.do("GET", "/setup", nil))
	if d.Find(`select[name=market] option`).Length() != 1 || !strings.Contains(d.Find(`select[name=market]`).Text(), "India · INR") {
		t.Error("step 1 should offer India · INR")
	}
	if d.Find(`input[name=username]`).Length() != 0 {
		t.Error("step 1 should not ask for the username yet")
	}
	// step 2 (UT-1.1, L-01): owner username, password, confirm
	d = doc(t, e.do("GET", "/setup?step=2", nil))
	for _, n := range []string{"username", "password", "confirm"} {
		if d.Find(`input[name=`+n+`]`).Length() != 1 {
			t.Errorf("step 2 missing input %s", n)
		}
	}
	if d.Find(`input[name=password]`).AttrOr("type", "") != "password" {
		t.Error("password input must be type=password")
	}
}

func TestSetupComplete(t *testing.T) { // L-02
	e := newEnv(t, false)
	res := e.do("POST", "/setup", url.Values{"market": {"in"}, "username": {"shubham"}, "password": {"correct-horse-1"}, "confirm": {"correct-horse-1"}})
	if res.StatusCode != 303 || loc(res) != "/" || session(res) == nil {
		t.Fatalf("got %d %q session=%v", res.StatusCode, loc(res), session(res))
	}
	if !e.app.setupDone {
		t.Error("setup should be marked done")
	}
}

func TestSetupTwiceRedirects(t *testing.T) { // L-03
	e := newEnv(t, true)
	for _, m := range []string{"GET", "POST"} {
		res := e.do(m, "/setup", url.Values{})
		if res.StatusCode != 303 || loc(res) != "/login" {
			t.Errorf("%s /setup: got %d %q", m, res.StatusCode, loc(res))
		}
	}
}

func TestSetupValidation(t *testing.T) { // L-04, X-14
	cases := []struct {
		name, user, pass, confirm, msg string
	}{
		{"empty username", "", "correct-horse-1", "correct-horse-1", "Username is required"},
		{"short password", "shubham", "short", "short", "at least 10"},
		{"mismatch", "shubham", "correct-horse-1", "correct-horse-2", "do not match"},
	}
	for _, c := range cases {
		e := newEnv(t, false)
		res := e.do("POST", "/setup", url.Values{"market": {"in"}, "username": {c.user}, "password": {c.pass}, "confirm": {c.confirm}})
		if res.StatusCode != 422 {
			t.Errorf("%s: status %d", c.name, res.StatusCode)
		}
		d := doc(t, res)
		if !strings.Contains(d.Find(`[data-testid="error"]`).Text(), c.msg) {
			t.Errorf("%s: error %q lacks %q", c.name, d.Find(`[data-testid="error"]`).Text(), c.msg)
		}
		if got := d.Find(`input[name=username]`).AttrOr("value", ""); got != c.user {
			t.Errorf("%s: username not kept, got %q", c.name, got)
		}
		if d.Find(`input[name=password]`).AttrOr("value", "") != "" {
			t.Errorf("%s: password must not be echoed", c.name)
		}
		if e.app.setupDone || session(res) != nil {
			t.Errorf("%s: nothing should be created", c.name)
		}
	}
}

func TestLoginPage(t *testing.T) { // L-05, UT-1.2
	e := newEnv(t, true)
	res := e.do("GET", "/", nil)
	if res.StatusCode != 303 || loc(res) != "/login?next=%2F" {
		t.Fatalf("got %d %q", res.StatusCode, loc(res))
	}
	d := doc(t, e.do("GET", "/login", nil))
	for _, n := range []string{"username", "password"} {
		if d.Find(`input[name=`+n+`]`).Length() != 1 {
			t.Errorf("missing input %s", n)
		}
	}
	if d.Find(`svg[data-testid="logo"]`).Length() != 1 {
		t.Error("missing SVG logo")
	}
	html, _ := d.Html()
	for _, name := range []string{"Self", "Spouse", "Mom", "Dad", "₹"} {
		if strings.Contains(html, name) {
			t.Errorf("login page leaks household data: %q", name)
		}
	}
}

func TestLoginSuccess(t *testing.T) { // L-06
	e := newEnv(t, true)
	res := login(e, "shubham", goodPass)
	if res.StatusCode != 303 || loc(res) != "/" {
		t.Fatalf("got %d %q", res.StatusCode, loc(res))
	}
	c := session(res)
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("bad session cookie %+v", c)
	}
	if got := e.do("GET", "/", nil, c).StatusCode; got != 200 {
		t.Errorf("dashboard status %d", got)
	}
}

func TestLoginWrongPassword(t *testing.T) { // L-07, UT-1.3
	e := newEnv(t, true)
	msgs := map[string]bool{}
	for _, u := range []string{"shubham", "nobody"} {
		res := login(e, u, "wrong")
		if res.StatusCode != 401 || session(res) != nil {
			t.Errorf("%s: status %d", u, res.StatusCode)
		}
		msgs[doc(t, res).Find(`[data-testid="error"]`).Text()] = true
	}
	if len(msgs) != 1 || !msgs["Username or password is wrong"] {
		t.Errorf("messages differ or wrong: %v", msgs)
	}
}

func TestLoginLockout(t *testing.T) { // L-08, UT-1.3
	e := newEnv(t, true)
	for i := 1; i <= 5; i++ {
		if got := login(e, "shubham", "wrong").StatusCode; got != 401 {
			t.Fatalf("attempt %d: status %d", i, got)
		}
	}
	res := login(e, "shubham", "wrong")
	if res.StatusCode != 429 || !strings.Contains(doc(t, res).Find(`[data-testid="error"]`).Text(), "try again in a minute") {
		t.Fatalf("6th attempt: status %d", res.StatusCode)
	}
	if got := login(e, "shubham", goodPass).StatusCode; got != 429 {
		t.Errorf("correct password while locked: status %d", got)
	}
	if got := login(e, "priya", "wrong").StatusCode; got != 401 {
		t.Errorf("other username should not be locked: %d", got)
	}
	e.now = e.now.Add(61 * time.Second)
	if got := login(e, "shubham", goodPass).StatusCode; got != 303 {
		t.Errorf("after a minute: status %d", got)
	}
}

func TestRedirectToRequestedPage(t *testing.T) { // X-02
	e := newEnv(t, true)
	res := e.do("GET", "/accounts?month=2026-11", nil)
	if res.StatusCode != 303 || loc(res) != "/login?next=%2Faccounts%3Fmonth%3D2026-11" {
		t.Fatalf("got %d %q", res.StatusCode, loc(res))
	}
	d := doc(t, e.do("GET", loc(res), nil))
	next := d.Find(`input[name=next]`).AttrOr("value", "")
	res = e.do("POST", "/login", url.Values{"username": {"priya"}, "password": {goodPass}, "next": {next}})
	if loc(res) != "/accounts?month=2026-11" {
		t.Errorf("landed on %q", loc(res))
	}
	res = e.do("POST", "/login", url.Values{"username": {"priya"}, "password": {goodPass}, "next": {"//evil.example"}})
	if loc(res) != "/" {
		t.Errorf("open redirect: %q", loc(res))
	}
}

// ---- U-2: shell ----

var navPaths = []string{"/", "/checkins", "/accounts", "/transactions", "/loans", "/goals", "/reports", "/settings"}

func signedIn(e *env, user string) *http.Cookie {
	e.t.Helper()
	res := e.do("POST", "/login", url.Values{"username": {user}, "password": {goodPass}, "next": {"/"}})
	c := session(res)
	if c == nil {
		e.t.Fatalf("login %s failed: %d", user, res.StatusCode)
	}
	return c
}

func page(e *env, path string, cs ...*http.Cookie) *goquery.Document {
	e.t.Helper()
	res := e.do("GET", path, nil, cs...)
	if res.StatusCode != 200 {
		e.t.Fatalf("%s: status %d", path, res.StatusCode)
	}
	return doc(e.t, res)
}

func scopeCookie(slug string) *http.Cookie { return &http.Cookie{Name: "scope", Value: slug} }

func TestNavAndActiveItem(t *testing.T) { // UT-2.1, X-08
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for _, p := range navPaths {
		d := page(e, p, c)
		var hrefs []string
		d.Find("nav a").Each(func(_ int, a *goquery.Selection) { hrefs = append(hrefs, a.AttrOr("href", "")) })
		if strings.Join(hrefs, ",") != strings.Join(navPaths, ",") {
			t.Fatalf("%s: nav links %v", p, hrefs)
		}
		if d.Find("nav hr").Length() != 1 || d.Find("nav hr + a").AttrOr("href", "") != "/settings" {
			t.Errorf("%s: Settings must follow a divider", p)
		}
		on := d.Find(`nav a[aria-current="page"]`)
		if on.Length() != 1 || on.AttrOr("href", "") != p {
			t.Errorf("%s: active items = %d, href %q", p, on.Length(), on.AttrOr("href", ""))
		}
	}
	if !strings.Contains(page(e, "/", c).Find(`[data-testid="backup"]`).Text(), "Last backup") {
		t.Error("missing backup footer")
	}
}

func TestScopeSwitcher(t *testing.T) { // UT-2.2, X-06
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/", c)
	var names []string
	d.Find(`[data-testid="scope-menu"] a`).Each(func(_ int, a *goquery.Selection) { names = append(names, a.Text()) })
	if strings.Join(names, ",") != "Household,Self,Spouse,Mom" {
		t.Errorf("scope options %v", names)
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="scope-current"]`).Text()); !strings.Contains(got, "Household") {
		t.Errorf("default scope %q", got)
	}
	if html, _ := d.Html(); strings.Contains(html, "Dad") {
		t.Error("archived profile Dad is visible in Household")
	}
}

func TestScopeChangesData(t *testing.T) { // X-05 (as H), X-06
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	res := e.do("GET", "/scope?to=self&next=/accounts", nil, c)
	var sc *http.Cookie
	for _, k := range res.Cookies() {
		if k.Name == "scope" {
			sc = k
		}
	}
	if res.StatusCode != 303 || loc(res) != "/accounts" || sc == nil || sc.Value != "self" {
		t.Fatalf("got %d %q %+v", res.StatusCode, loc(res), sc)
	}
	accounts := func(p string, cs ...*http.Cookie) string {
		d := page(e, p, cs...)
		return d.Find(`[data-testid="scope-accounts"]`).Text()
	}
	household := accounts("/checkins", c)
	self := ""
	for _, p := range navPaths {
		if p != "/transactions" && p != "/" && p != "/accounts" && p != "/loans" && p != "/goals" && p != "/reports" && p != "/settings" && p != "/checkins" { // these show scoped check-ins instead (TestTxScope, TestDashSelfScope)
			self = accounts(p, c, sc)
			if !strings.Contains(self, "HDFC Savings") || strings.Contains(self, "Kotak") || strings.Contains(self, "SBI FD") {
				t.Errorf("%s: Self scope shows %q", p, self)
			}
		}
		if got := strings.TrimSpace(page(e, p, c, sc).Find(`[data-testid="scope-current"]`).Text()); !strings.Contains(got, "Self") {
			t.Errorf("%s: switcher shows %q", p, got)
		}
	}
	for _, want := range []string{"HDFC Savings", "Kotak Savings", "SBI FD 2027", "−₹32,400"} {
		if !strings.Contains(household, want) {
			t.Errorf("household missing %q", want)
		}
	}
	if strings.Contains(household, "Dad") {
		t.Error("Dad's account is in Household")
	}
	// archived or unknown scope falls back to Household; next is not an open redirect
	for _, to := range []string{"dad", "nobody"} {
		res = e.do("GET", "/scope?to="+to+"&next=//evil.example", nil, c)
		if loc(res) != "/" {
			t.Errorf("next for %s: %q", to, loc(res))
		}
		for _, k := range res.Cookies() {
			if k.Name == "scope" && k.Value != "household" {
				t.Errorf("scope %s accepted", to)
			}
		}
	}
	if got := e.do("GET", "/scope?to=self", nil).StatusCode; got != 303 {
		t.Errorf("signed out /scope: %d", got)
	}
}

func TestCheckinButton(t *testing.T) { // UT-2.3, X-07
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for _, p := range append(navPaths, "/checkins/new") {
		if got := page(e, p, c).Find(`a[data-testid="checkin-btn"]`).AttrOr("href", ""); got != "/checkins/new" {
			t.Errorf("%s household: href %q", p, got)
		}
		if got := page(e, p, c, scopeCookie("spouse")).Find(`a[data-testid="checkin-btn"]`).AttrOr("href", ""); got != "/checkins/new?profile=spouse" {
			t.Errorf("%s spouse: href %q", p, got)
		}
	}
	// Household asks which profile: active ones only
	d := page(e, "/checkins/new", c)
	var who []string
	d.Find(`[data-testid="pick-profile"] a`).Each(func(_ int, a *goquery.Selection) { who = append(who, a.Text()) })
	if strings.Join(who, ",") != "Self,Spouse,Mom" {
		t.Errorf("profile choices %v", who)
	}
	if got := page(e, "/checkins/new?profile=mom", c).Find(".head .select").Text(); got != "Mom" {
		t.Errorf("check-in for %q", got)
	}
}

func TestSignOutAndAvatar(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "priya")
	if got := page(e, "/", c).Find(`[data-testid="avatar"]`).Text(); got != "PR" {
		t.Errorf("avatar %q", got)
	}
	res := e.do("POST", "/logout", url.Values{}, c)
	if res.StatusCode != 303 || loc(res) != "/login" {
		t.Fatalf("got %d %q", res.StatusCode, loc(res))
	}
	if res = e.do("GET", "/", nil, c); res.StatusCode != 303 {
		t.Errorf("session still valid after sign out: %d", res.StatusCode)
	}
}

func TestIdleExpiry(t *testing.T) { // X-12
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	e.now = e.now.Add(6 * 24 * time.Hour)
	if got := e.do("GET", "/", nil, c).StatusCode; got != 200 {
		t.Fatalf("after 6 days: %d", got)
	}
	e.now = e.now.Add(6 * 24 * time.Hour) // idle clock restarted by the last request
	if got := e.do("GET", "/", nil, c).StatusCode; got != 200 {
		t.Fatalf("6 days after last use: %d", got)
	}
	e.now = e.now.Add(7*24*time.Hour + time.Minute)
	res := e.do("GET", "/accounts", nil, c)
	if res.StatusCode != 303 || loc(res) != "/login?next=%2Faccounts" {
		t.Errorf("after 7 idle days: %d %q", res.StatusCode, loc(res))
	}
}

// doHX is do with the header htmx sends.
func doHX(e *env, method, path string, form url.Values, cookies ...*http.Cookie) *http.Response {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.app.handler().ServeHTTP(rec, req)
	return rec.Result()
}
