// Command uipreview serves the UI from dummy data on 127.0.0.1:7071. Not part of the product binary.
// Auth here is a fake: any "session" cookie signs you in; real auth arrives in step 13.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/web"
)

const (
	goodPass    = fixtures.Password
	minPassword = 10
	maxFailed   = 5 // failed logins per minute per username (D-021)
	idleLimit   = 7 * 24 * time.Hour
)

type authPage struct {
	Step                  int
	Username, Next, Error string
}

type app struct {
	now       func() time.Time
	mu        sync.Mutex
	setupDone bool
	failed    map[string][]time.Time
	sessions  map[string]time.Time // username -> last seen
	goals     []fixtures.Goal      // the Goals page's data, edited in memory
	loans     []fixtures.Loan      // the Loans page's data; rate changes are kept in memory
	accts     []fixtures.Acct      // the Accounts page's data; the preview adds, edits and archives in memory
	kindList  []models.Kind        // the India pack's kinds (D-008)
	kinds     map[string]models.Kind
	catalogue []models.CatalogueItem // the embedded market catalogue (D-055)
}

func newApp(setupDone bool, now func() time.Time) *app {
	pack, err := packyaml.Source{}.Base()
	if err != nil {
		log.Fatal(err)
	}
	snap, err := catalogue.Embedded{}.Snapshot()
	if err != nil {
		log.Fatal(err)
	}
	a := &app{now: now, setupDone: setupDone, failed: map[string][]time.Time{}, sessions: map[string]time.Time{},
		accts: fixtures.SeedAccounts(), loans: fixtures.SeedLoans(), goals: fixtures.SeedGoals(), kindList: pack.Kinds, kinds: map[string]models.Kind{}, catalogue: snap.Items}
	for _, k := range pack.Kinds {
		a.kinds[k.ID] = k
	}
	return a
}

func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(web.FS))
	mux.HandleFunc("/setup", a.setup)
	mux.HandleFunc("/login", a.login)
	mux.HandleFunc("GET /scope", a.guarded(a.setScope))
	mux.HandleFunc("POST /logout", a.guarded(a.logout))
	mux.HandleFunc("GET /{$}", a.guarded(a.dashboard))
	mux.HandleFunc("GET /transactions", a.guarded(a.transactions))
	mux.HandleFunc("GET /reports", a.guarded(a.reportsPage))
	mux.HandleFunc("GET /goals", a.guarded(a.goalsPage))
	mux.HandleFunc("GET /goals/drawer", a.guarded(a.goalDrawerGet))
	mux.HandleFunc("POST /goals/preview", a.guarded(a.goalPreview))
	mux.HandleFunc("POST /goals", a.guarded(a.goalSave))
	mux.HandleFunc("POST /goals/{id}/archive", a.guarded(a.goalArchive(true)))
	mux.HandleFunc("POST /goals/{id}/unarchive", a.guarded(a.goalArchive(false)))
	mux.HandleFunc("GET /loans", a.guarded(a.loansPage))
	mux.HandleFunc("GET /loans/{id}/rate", a.guarded(a.rateGet))
	mux.HandleFunc("POST /loans/{id}/rate", a.guarded(a.rateSave))
	mux.HandleFunc("GET /accounts", a.guarded(a.accountsPage))
	mux.HandleFunc("GET /accounts/drawer", a.guarded(a.drawerGet))
	mux.HandleFunc("GET /accounts/emi", a.guarded(a.emiGet))
	mux.HandleFunc("GET /accounts/{id}/edit", a.guarded(a.editGet))
	mux.HandleFunc("POST /accounts", a.guarded(a.saveAccount))
	mux.HandleFunc("POST /accounts/{id}/archive", a.guarded(a.archiveAccount))
	mux.HandleFunc("GET /catalogue/search", a.guarded(a.catalogueSearch))
	mux.HandleFunc("GET /checkins/new", a.guarded(a.checkinNew))
	mux.HandleFunc("GET /checkins/rows/{kind}", a.guarded(a.rows))
	mux.HandleFunc("GET /checkins/{id}", a.guarded(a.checkinEdit))
	mux.HandleFunc("POST /checkins/preview", a.guarded(a.preview))
	mux.HandleFunc("POST /checkins/{id}/delete", a.guarded(a.deleteCheckin))
	mux.HandleFunc("POST /checkins", a.guarded(a.saveCheckin))
	mux.HandleFunc("/", a.guarded(a.page))
	return mux
}

func (a *app) render(w http.ResponseWriter, status int, page string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := view.Render(w, web.FS, page, data); err != nil {
		log.Println(err)
	}
}

// signIn starts a fake session; the cookie value is the username.
func (a *app) signIn(w http.ResponseWriter, user string) {
	a.mu.Lock()
	a.sessions[user] = a.now()
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "session", Value: user, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// user returns the signed-in username; a session idle for 7 days is dead (D-021).
func (a *app) user(r *http.Request) (string, bool) {
	c, err := r.Cookie("session")
	if err != nil {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	last, ok := a.sessions[c.Value]
	if !ok || a.now().Sub(last) >= idleLimit {
		delete(a.sessions, c.Value)
		return "", false
	}
	a.sessions[c.Value] = a.now()
	return c.Value, true
}

// safeNext only allows paths on this site.
func safeNext(n string) string {
	if !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.HasPrefix(n, "/\\") {
		return "/"
	}
	return n
}

// guarded sends visitors without a session to setup or login first (X-02).
func (a *app) guarded(h func(w http.ResponseWriter, r *http.Request, user string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := a.user(r)
		switch {
		case ok:
			h(w, r, user)
		case !a.setupDone:
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
		default:
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		}
	}
}

type navItem struct {
	Href, Label string
	Divider     bool
}

var nav = []navItem{
	{"/", "Dashboard", false}, {"/checkins", "Check-ins", false}, {"/accounts", "Accounts", false},
	{"/transactions", "Transactions", false}, {"/loans", "Loans", false}, {"/goals", "Goals", false},
	{"/reports", "Reports", false}, {"/settings", "Settings", true},
}

// placeholders: the task that builds each page.
var tasks = map[string]string{
	"/checkins": "U-4", "/transactions": "U-6",
	"/settings": "U-10",
}

type scopeOpt struct{ Slug, Name string }

// shellPage is what every signed-in page renders with; later pages add their own fields.
type shellPage struct {
	Title, Task, Path, ScopeName, CheckinHref, Initials, For string
	Nav                                                      []navItem
	Scopes                                                   []scopeOpt
	Accounts                                                 []fixtures.Account
	Profiles                                                 []fixtures.Profile
}

// currentScope reads the scope cookie; anything unknown or archived means Household.
func currentScope(r *http.Request) (slug, name string) {
	if c, err := r.Cookie("scope"); err == nil {
		if p, ok := fixtures.ProfileBySlug(c.Value); ok {
			return p.Slug(), p.Name
		}
	}
	return "household", "Household"
}

func newShell(r *http.Request, user string) shellPage {
	slug, name := currentScope(r)
	sp := shellPage{Path: r.URL.Path, ScopeName: name, Nav: nav, Initials: strings.ToUpper(user[:min(2, len(user))]),
		CheckinHref: "/checkins/new", Accounts: fixtures.AccountsIn(slug), Profiles: fixtures.ActiveProfiles()}
	if slug != "household" {
		sp.CheckinHref += "?profile=" + slug
	}
	sp.Scopes = []scopeOpt{{"household", "Household"}}
	for _, p := range sp.Profiles {
		sp.Scopes = append(sp.Scopes, scopeOpt{p.Slug(), p.Name})
	}
	return sp
}

func (a *app) page(w http.ResponseWriter, r *http.Request, user string) {
	sp := newShell(r, user)
	task, ok := tasks[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	for _, n := range nav {
		if n.Href == r.URL.Path {
			sp.Title = n.Label
		}
	}
	sp.Task = task
	a.render(w, 200, "placeholder.html", sp)
}

// setScope stores the Scope in a cookie and returns to the page (D-023).
func (a *app) setScope(w http.ResponseWriter, r *http.Request, _ string) {
	to := "household"
	if p, ok := fixtures.ProfileBySlug(r.FormValue("to")); ok {
		to = p.Slug()
	}
	http.SetCookie(w, &http.Cookie{Name: "scope", Value: to, Path: "/", SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}

func (a *app) logout(w http.ResponseWriter, r *http.Request, user string) {
	a.mu.Lock()
	delete(a.sessions, user)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *app) setup(w http.ResponseWriter, r *http.Request) {
	if a.setupDone {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if r.Method == "GET" {
		step := 1
		if r.URL.Query().Get("step") == "2" {
			step = 2
		}
		a.render(w, 200, "setup.html", authPage{Step: step})
		return
	}
	user, pass := strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	msg := ""
	switch {
	case user == "":
		msg = "Username is required"
	case len(pass) < minPassword:
		msg = "Password must be at least 10 characters"
	case pass != r.FormValue("confirm"):
		msg = "Passwords do not match"
	}
	if msg != "" {
		a.render(w, http.StatusUnprocessableEntity, "setup.html", authPage{Step: 2, Username: user, Error: msg})
		return
	}
	a.mu.Lock()
	a.setupDone = true
	a.mu.Unlock()
	a.signIn(w, strings.ToLower(user))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	if !a.setupDone {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	next := safeNext(r.FormValue("next"))
	if r.Method == "GET" {
		a.render(w, 200, "login.html", authPage{Next: next})
		return
	}
	user := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
	page := authPage{Username: user, Next: next}

	a.mu.Lock()
	recent := a.failed[user][:0]
	for _, t := range a.failed[user] {
		if a.now().Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	locked := len(recent) >= maxFailed
	ok := false
	for _, l := range fixtures.Logins {
		ok = ok || (l.Username == user && r.FormValue("password") == goodPass)
	}
	if !locked && !ok {
		recent = append(recent, a.now())
	}
	a.failed[user] = recent
	a.mu.Unlock()

	switch {
	case locked:
		page.Error = "Too many attempts, try again in a minute"
		a.render(w, http.StatusTooManyRequests, "login.html", page)
	case !ok:
		page.Error = "Username or password is wrong"
		a.render(w, http.StatusUnauthorized, "login.html", page)
	default:
		a.signIn(w, user)
		http.Redirect(w, r, next, http.StatusSeeOther)
	}
}

func main() {
	fresh := flag.Bool("fresh", false, "start as a fresh install (shows setup)")
	flag.Parse()
	addr := "127.0.0.1:7071"
	log.Println("uipreview on http://" + addr)
	log.Fatal(http.ListenAndServe(addr, newApp(!*fresh, time.Now).handler()))
}
