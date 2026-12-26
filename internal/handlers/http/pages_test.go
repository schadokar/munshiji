package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
)

var allPages = []string{"/", "/transactions", "/accounts", "/loans", "/goals", "/checkins", "/reports", "/settings",
	"/checkins/new", "/accounts/drawer", "/goals/drawer"}

func TestRoutes_T13_01_NeedASession(t *testing.T) {
	e := newSeeded(t)
	e.client.Jar.SetCookies(mustURL(e.ts.URL), nil)
	anon := newAnon(e)
	for _, p := range append(allPages, "/loans/x/rate", "/accounts/x/edit", "/catalogue/search?type=bank&q=hdfc") {
		resp, _ := anon.get(p)
		if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/login?next=") {
			t.Errorf("GET %s = %d -> %q", p, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	resp, _ := anon.post("/accounts", url.Values{"name": {"x"}})
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Errorf("POST /accounts without a session = %d", resp.StatusCode)
	}
	// open: health, static files, the login page
	for p, want := range map[string]int{"/healthz": 200, "/static/css/app.css": 200, "/login": 200} {
		if resp, _ := anon.get(p); resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", p, resp.StatusCode, want)
		}
	}
	// next goes back to the page; foreign targets are ignored
	resp, _ = anon.post("/login", url.Values{"username": {"shubham"}, "password": {pw}, "next": {"/accounts?archived=1"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/accounts?archived=1" {
		t.Fatalf("login next = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	for _, evil := range []string{"//evil.example", "https://evil.example", "/\\evil"} {
		resp, _ = newAnon(e).post("/login", url.Values{"username": {"shubham"}, "password": {pw}, "next": {evil}})
		if resp.Header.Get("Location") != "/" {
			t.Errorf("next %q -> %q", evil, resp.Header.Get("Location"))
		}
	}
}

func TestRoutes_T13_02_FirstRunGoesToSetup(t *testing.T) {
	e := newEnv(t) // nothing set up
	for _, p := range append(allPages, "/login", "/checkins/x") {
		resp, _ := e.get(p)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/setup" {
			t.Errorf("GET %s = %d -> %q", p, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	if resp, _ := e.get("/healthz"); resp.StatusCode != 200 {
		t.Error("healthz closed before setup")
	}
	d, _ := e.page("/setup")
	if d.Find(`select[name=market]`).Length() != 1 {
		t.Error("step 1 has no market choice")
	}
	d, _ = e.page("/setup?step=2")
	if d.Find(`input[name=username]`).Length() != 1 || d.Find(`input[name=confirm]`).Length() != 1 {
		t.Error("step 2 lacks the owner fields")
	}
	// bad input re-renders with a message and keeps the username
	for name, f := range map[string]url.Values{
		"mismatch": {"username": {"shubham"}, "password": {pw}, "confirm": {"different-pass1"}},
		"short":    {"username": {"shubham"}, "password": {"short"}, "confirm": {"short"}},
		"username": {"username": {"x"}, "password": {pw}, "confirm": {pw}},
		"blank":    {"username": {"shubham"}, "password": {""}, "confirm": {""}},
	} {
		resp, body := e.post("/setup", f)
		if resp.StatusCode != http.StatusUnprocessableEntity || doc(t, body).Find(`[data-testid=error]`).Length() != 1 {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
		if name == "blank" && !strings.Contains(body, "Fill in all three fields") {
			t.Error("blank setup has no fill-in message")
		}
	}
	resp, _ := e.post("/setup", url.Values{"username": {"Shubham"}, "password": {pw}, "confirm": {pw}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" || e.sessionToken() == "" {
		t.Fatalf("setup = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// the owner is signed in, has one profile, and the catalogue was imported
	d, _ = e.page("/")
	if !strings.Contains(text(d, `[data-testid=scope-current]`), "Shubham") { // the owner's own profile (D-062)
		t.Error("no scope switcher after setup")
	}
	var n int
	e.db.QueryRow(`SELECT count(*) FROM catalogue_items`).Scan(&n)
	if n < 1000 {
		t.Errorf("catalogue rows = %d", n)
	}
	if resp, _ := e.get("/setup"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Errorf("second setup visit = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestLogin_ErrorsAndLogout(t *testing.T) {
	e := newSeeded(t)
	anon := newAnon(e)
	resp, body := anon.post("/login", url.Values{"username": {"shubham"}, "password": {"wrong-password-1"}})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "Username or password is wrong") {
		t.Fatalf("wrong password = %d", resp.StatusCode)
	}
	// a blank field is told apart from a wrong password and does not count as an attempt (the form is novalidate)
	for i := 0; i < 6; i++ {
		resp, body = anon.post("/login", url.Values{"username": {"shubham"}, "password": {""}})
	}
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "Enter your username and password") {
		t.Fatalf("blank password = %d", resp.StatusCode)
	}
	if resp, _ = newAnon(e).post("/login", url.Values{"username": {"shubham"}, "password": {pw}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("blank attempts locked the login: %d", resp.StatusCode)
	}
	for i := 0; i < 5; i++ {
		anon.post("/login", url.Values{"username": {"maya"}, "password": {"wrong-password-1"}})
	}
	resp, body = anon.post("/login", url.Values{"username": {"maya"}, "password": {pw}})
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "Too many attempts") {
		t.Fatalf("locked = %d", resp.StatusCode)
	}
	if resp, _ = e.post("/logout", nil); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("logout = %d", resp.StatusCode)
	}
	if resp, _ = e.get("/"); !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Error("still signed in after logout")
	}
}

func TestCookies_AreHttpOnlyStrictAndSecureOnlyOverTLS(t *testing.T) {
	e := newSeeded(t)
	resp, _ := newAnon(e).post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	var c *http.Cookie
	for _, x := range resp.Cookies() {
		if x.Name == sessionCookie {
			c = x
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Secure {
		t.Fatalf("session cookie = %+v", c)
	}
	// behind TLS the cookie is Secure
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "https://localhost/", nil)
	e.srv.setCookie(rec, req, "x", "y", 0)
	if !rec.Result().Cookies()[0].Secure {
		t.Error("cookie not Secure over TLS")
	}
}

func TestSecurity_HeadersAndSameOrigin(t *testing.T) {
	e := newSeeded(t)
	resp, _ := e.get("/")
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("no nosniff")
	}
	post := func(origin, referer string) int {
		req, _ := http.NewRequest("POST", e.ts.URL+"/goals/nope/archive", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		r, _ := e.do(req)
		return r.StatusCode
	}
	host := strings.TrimPrefix(e.ts.URL, "http://")
	if got := post("http://evil.example", ""); got != http.StatusForbidden {
		t.Errorf("foreign Origin = %d", got)
	}
	if got := post("", "http://evil.example/page"); got != http.StatusForbidden {
		t.Errorf("foreign Referer = %d", got)
	}
	if got := post("http://"+host, ""); got != http.StatusNotFound { // passes the check, the goal does not exist
		t.Errorf("same Origin = %d", got)
	}
	if got := post("", "http://"+host+"/goals"); got != http.StatusNotFound {
		t.Errorf("same Referer = %d", got)
	}
}

func TestErrors_MapToStatuses(t *testing.T) {
	e := newSeeded(t)
	for path, want := range map[string]int{"/checkins/nope": 404, "/accounts/nope/edit": 404, "/no-such-page": 404, "/loans/nope/rate": 404} {
		if resp, _ := e.get(path); resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, want)
		}
	}
	// the mapping itself
	cases := map[string]struct {
		err  error
		want int
	}{"invalid": {models.ErrInvalid, 422}, "conflict": {models.ErrConflict, 409}, "notfound": {models.ErrNotFound, 404},
		"forbidden": {models.ErrForbidden, 403}, "other": {errBoom, 500}}
	for name, c := range cases {
		rec := httptest.NewRecorder()
		e.srv.fail(rec, httptest.NewRequest("GET", "/", nil), c.err)
		if rec.Code != c.want {
			t.Errorf("%s = %d, want %d", name, rec.Code, c.want)
		}
		if strings.Contains(rec.Body.String(), "secret detail") {
			t.Errorf("%s leaked the error detail", name)
		}
	}
}

func TestRecover_PanicBecomes500(t *testing.T) {
	e := newSeeded(t)
	h := e.srv.recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("secret detail") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret detail") {
		t.Fatalf("panic = %d %s", rec.Code, rec.Body)
	}
}

func TestScope_Cookie(t *testing.T) {
	e := newSeeded(t)
	// D-062: the default is the profile named like the login; a login with no such profile gets the Household.
	// Signing in again drops the Household choice newSeeded made.
	e.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	d, _ := e.page("/accounts")
	if !strings.Contains(text(d, `[data-testid=scope-current]`), "Shubham") {
		t.Fatalf("owner's default scope = %q, want Shubham", text(d, `[data-testid=scope-current]`))
	}
	if d, _ := e.asMember().page("/accounts"); !strings.Contains(text(d, `[data-testid=scope-current]`), "Household") {
		t.Fatal("member with no matching profile: default scope is not the Household")
	}
	e.get("/scope?to=household")
	if d, _ := e.page("/accounts"); !strings.Contains(text(d, `[data-testid=scope-current]`), "Household") {
		t.Fatal("chosen Household scope not kept")
	}
	resp, _ := e.post("/login", url.Values{"username": {"shubham"}, "password": {pw}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("re-login = %d", resp.StatusCode)
	}
	if d, _ := e.page("/accounts"); !strings.Contains(text(d, `[data-testid=scope-current]`), "Shubham") {
		t.Fatal("signing in does not reset the scope to the login's profile")
	}
	var names []string
	d.Find(`[data-testid=scope-menu] a`).Each(func(_ int, s *goquery.Selection) { names = append(names, strings.TrimSuffix(s.Text(), "✓")) })
	if strings.Join(names, ",") != "Household,Shubham,Priya" {
		t.Fatalf("scope menu = %v", names)
	}
	e.get("/scope?to=" + string(e.priya.ID) + "&next=/accounts")
	d, _ = e.page("/accounts")
	if !strings.Contains(text(d, `[data-testid=scope-current]`), "Priya") || d.Find(`[data-testid=acct-row]`).Length() != 1 {
		t.Fatalf("Priya's scope: %s, %d rows", text(d, `[data-testid=scope-current]`), d.Find(`[data-testid=acct-row]`).Length())
	}
	dash, _ := e.page("/")
	if href, _ := dash.Find(`[data-testid=checkin-btn]`).Attr("href"); href != "/checkins/new?profile="+string(e.priya.ID) {
		t.Errorf("check-in button = %q", href)
	}
	if d.Find(`[data-testid=checkin-btn]`).Length() != 0 {
		t.Error("check-in button outside the Dashboard")
	}
	// an archived or unknown profile means the Household (D-042)
	e.deps.Household.ArchiveProfile(t.Context(), e.priya.ID)
	d, _ = e.page("/accounts")
	if !strings.Contains(text(d, `[data-testid=scope-current]`), "Household") {
		t.Error("archived profile kept as the scope")
	}
	e.get("/scope?to=nope")
	d, _ = e.page("/accounts")
	if !strings.Contains(text(d, `[data-testid=scope-current]`), "Household") {
		t.Error("unknown scope accepted")
	}
}

// T-13.5: owner-only routes. None of part 1's pages is owner-only (Settings arrives with part 2),
// so the guard is exercised on a route of its own.
func TestOwnerOnly_T13_05(t *testing.T) {
	e := newSeeded(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /owner-only", e.srv.guarded(ownerOnly(func(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
		w.Write([]byte("secret"))
		return nil
	})))
	ts := httptest.NewServer(mux)
	defer ts.Close()
	for user, want := range map[string]int{"shubham": 200, "maya": 403} {
		token, _, err := e.deps.Auth.Login(t.Context(), user, pw)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest("GET", ts.URL+"/owner-only", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Errorf("%s = %d, want %d", user, resp.StatusCode, want)
		}
	}
}

var external = regexp.MustCompile(`(?i)(src|href|action|url\()\s*=?\s*["']?(https?:)?//`)
var inlineScript = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>`)

// T-13.6: pages load nothing from outside, and carry no inline script (only external /static
// scripts and application/json data blocks), so the CSP can forbid inline scripts.
func TestPages_T13_06_NoExternalURLsNoInlineScripts(t *testing.T) {
	e := newSeeded(t)
	pages := append([]string{"/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31", "/checkins/" + string(e.feb.ID),
		"/accounts/drawer", "/accounts/" + string(e.acc["HDFC Salary"]) + "/edit", "/accounts/" + string(e.acc["Home loan"]) + "/edit",
		"/goals/drawer", "/loans/" + string(e.acc["Home loan"]) + "/rate", "/login", "/setup"}, allPages...)
	for _, p := range pages {
		_, body := e.get(p)
		if external.MatchString(body) || strings.Contains(body, "https://") || strings.Contains(body, "http://") {
			t.Errorf("%s references an external URL", p)
		}
		for _, tag := range inlineScript.FindAllString(body, -1) {
			if !strings.Contains(tag, "src=") && !strings.Contains(tag, `type="application/json"`) {
				t.Errorf("%s has an inline script: %s", p, tag)
			}
		}
	}
}

func TestSignedInPagesAreNeverCached(t *testing.T) {
	e := newSeeded(t)
	for _, p := range append(allPages, "/checkins/"+string(e.feb.ID), "/accounts/drawer", "/loans", "/settings/backup", "/reports?tab=timeline") {
		resp, _ := e.get(p)
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s: Cache-Control = %q", p, got)
		}
	}
	// the redirect to the login page is not cached either
	resp, _ := newAnon(e).get("/accounts")
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("redirect Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
	if resp, _ := e.get("/static/css/app.css"); resp.Header.Get("Cache-Control") == "no-store" {
		t.Error("static files must stay cacheable")
	}
}

func TestProfiles_AreListedInCreationOrder(t *testing.T) {
	e := newSeeded(t)                                                  // Shubham, then Priya
	aaron, err := e.deps.Household.CreateProfile(t.Context(), "Aaron") // sorts first by name, comes last
	if err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/accounts")
	var names []string
	d.Find(`[data-testid=scope-menu] a`).Each(func(_ int, s *goquery.Selection) { names = append(names, strings.TrimSuffix(s.Text(), "✓")) })
	if strings.Join(names, ",") != "Household,Shubham,Priya,Aaron" {
		t.Errorf("scope menu = %v", names)
	}
	// the defaults are the first profile: the account drawer's owner and a new goal's member
	d, _ = e.page("/accounts/drawer")
	if got := d.Find(`select[name=owner] option[selected]`).AttrOr("value", ""); got != string(e.sir.ID) {
		t.Errorf("default owner = %q", got)
	}
	d, _ = e.page("/goals/drawer")
	if got := d.Find(`input[name=member][checked]`).AttrOr("value", ""); got != string(e.sir.ID) {
		t.Errorf("default goal member = %q", got)
	}
	// the dashboard note lists the profiles that still owe a check-in in that order
	d, _ = e.page("/")
	if note := text(d, `[data-testid=funnel-note]`); !strings.Contains(note, "Priya: no check-in yet") || strings.Index(note, "Priya") > strings.Index(note, "Aaron") {
		t.Errorf("funnel note = %q", note)
	}
	_ = aaron
}
