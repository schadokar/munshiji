// Command uipreview serves the UI from dummy data on 127.0.0.1:7071. Not part of the product binary.
// Auth here is a fake: any "session" cookie signs you in; real auth arrives in step 13.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/version"
	"github.com/schadokar/munshiji/web"
)

const (
	goodPass    = fixtures.Password
	minPassword = 8
	maxFailed   = 5 // failed logins per minute per username (D-021)
	idleLimit   = 7 * 24 * time.Hour
)

type authPage struct {
	Step                  int
	Username, Next, Error string
	Folder, Notice, Moved string // used by the real server only
	Pick                  bool
}

type sess struct {
	user string
	last time.Time
}

// account is a login: the owner manages logins and backups (D-022).
type account struct {
	owner bool
	pass  string
	last  time.Time
}

type backupItem struct {
	name string
	at   time.Time
}

type app struct {
	now       func() time.Time
	mu        sync.Mutex
	setupDone bool
	failed    map[string][]time.Time
	sessions  map[string]sess // token -> who and when last seen
	users     map[string]*account
	nextToken int
	empty     bool         // start as a brand-new install with no check-ins
	catVer    string       // the embedded catalogue's version
	backups   []backupItem // newest first
	autoDir   string
	autoKeep  int
	goals     []fixtures.Goal // the Goals page's data, edited in memory
	loans     []fixtures.Loan // the Loans page's data; rate changes are kept in memory
	accts     []fixtures.Acct // the Accounts page's data; the preview adds, edits and archives in memory
	kindList  []models.Kind   // the India pack's kinds (D-008)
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
	a := &app{now: now, setupDone: setupDone, failed: map[string][]time.Time{}, sessions: map[string]sess{}, users: map[string]*account{}, catVer: snap.Version,
		autoDir: "~/Library/Application Support/munshiji/backups", autoKeep: 3,
		accts: fixtures.SeedAccounts(), loans: fixtures.SeedLoans(), goals: fixtures.SeedGoals(), kindList: pack.Kinds, kinds: map[string]models.Kind{}, catalogue: snap.Items}
	for _, k := range pack.Kinds {
		a.kinds[k.ID] = k
	}
	fixtures.ResetSettings()
	for _, l := range fixtures.Logins {
		a.users[l.Username] = &account{owner: l.Owner, pass: fixtures.Password}
	}
	a.users["shubham"].last = time.Date(2026, 12, 8, 9, 10, 0, 0, time.UTC)
	a.users["priya"].last = time.Date(2026, 11, 28, 20, 5, 0, 0, time.UTC)
	for _, at := range []time.Time{time.Date(2026, 12, 8, 9, 12, 0, 0, time.UTC), time.Date(2026, 12, 7, 8, 55, 0, 0, time.UTC),
		time.Date(2026, 12, 6, 10, 3, 0, 0, time.UTC), time.Date(2026, 12, 5, 9, 40, 0, 0, time.UTC)} {
		a.backups = append(a.backups, backupItem{"munshiji-" + at.Format("20060102-1504") + ".zip", at})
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
	if transactionsEnabled {
		mux.HandleFunc("GET /transactions", a.guarded(a.transactions))
	}
	mux.HandleFunc("GET /settings", a.guarded(a.settingsPage))
	mux.HandleFunc("GET /settings/{section}", a.guarded(a.settingsPage))
	mux.HandleFunc("GET /settings/drawer", a.guarded(a.settingsDrawer))
	mux.HandleFunc("POST /settings/mylogin/password", a.guarded(a.changePassword))
	mux.HandleFunc("POST /settings/mylogin/signout-others", a.guarded(a.signOutOthers))
	mux.HandleFunc("POST /settings/profiles", a.guarded(a.saveProfile))
	mux.HandleFunc("POST /settings/profiles/archive", a.guarded(a.archiveProfile))
	mux.HandleFunc("POST /settings/tags", a.guarded(a.saveTag))
	mux.HandleFunc("POST /settings/tags/archive", a.guarded(a.archiveTag))
	mux.HandleFunc("POST /settings/categories", a.guarded(a.saveCategory))
	mux.HandleFunc("POST /settings/categories/archive", a.guarded(a.archiveCategory))
	mux.HandleFunc("POST /settings/kinds", a.settingsGuard(true, a.saveKind))
	mux.HandleFunc("POST /settings/kinds/archive", a.settingsGuard(true, a.archiveKind))
	mux.HandleFunc("POST /settings/kinds/delete", a.settingsGuard(true, a.deleteKind))
	mux.HandleFunc("POST /settings/logins", a.settingsGuard(true, a.addLogin))
	mux.HandleFunc("POST /settings/logins/reset", a.settingsGuard(true, a.resetLogin))
	mux.HandleFunc("POST /settings/logins/remove", a.settingsGuard(true, a.removeLogin))
	mux.HandleFunc("GET /settings/backup/download", a.settingsGuard(true, a.downloadBackup))
	mux.HandleFunc("GET /settings/backup/export", a.settingsGuard(true, a.exportCSV))
	mux.HandleFunc("POST /settings/backup/auto", a.settingsGuard(true, a.saveAuto))
	mux.HandleFunc("POST /settings/backup/restore", a.settingsGuard(true, a.restore))
	mux.HandleFunc("GET /reports", a.guarded(a.reportsPage))
	mux.HandleFunc("GET /insights", a.guarded(a.insightsPage))
	mux.HandleFunc("POST /insights/{what}", a.guarded(a.insightsSave))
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
	mux.HandleFunc("GET /checkins", a.guarded(a.checkinsRedirect))
	mux.HandleFunc("GET /checkins/new", a.guarded(a.checkinNew))
	mux.HandleFunc("GET /checkins/rows/{kind}", a.guarded(a.rows))
	mux.HandleFunc("GET /checkins/{id}", a.guarded(a.checkinEdit))
	mux.HandleFunc("POST /checkins/preview", a.guarded(a.preview))
	mux.HandleFunc("POST /checkins/{id}/delete", a.guarded(a.deleteCheckin))
	mux.HandleFunc("POST /checkins", a.guarded(a.saveCheckin))
	mux.HandleFunc("/", a.guarded(a.notFound))
	return mux
}

func (a *app) render(w http.ResponseWriter, status int, page string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := view.Render(w, web.FS, page, data, false, transactionsEnabled); err != nil {
		log.Println(err)
	}
}

// signIn starts a fake session: a new token per browser, so "sign out other sessions" has something to end.
func (a *app) signIn(w http.ResponseWriter, user string) {
	a.mu.Lock()
	a.nextToken++
	token := user + "." + strconv.Itoa(a.nextToken)
	a.sessions[token] = sess{user, a.now()}
	if u := a.users[user]; u != nil {
		u.last = a.now()
	}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// endSessions ends a user's sessions, except the one token given (empty keeps none).
func (a *app) endSessions(user, except string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for t, s := range a.sessions {
		if s.user == user && t != except {
			delete(a.sessions, t)
		}
	}
}

// user returns the signed-in username; a session idle for 7 days is dead (D-021).
func (a *app) user(r *http.Request) (string, bool) {
	c, err := r.Cookie("session")
	if err != nil {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[c.Value]
	if !ok || a.now().Sub(s.last) >= idleLimit || a.users[s.user] == nil {
		delete(a.sessions, c.Value)
		return "", false
	}
	s.last = a.now()
	a.sessions[c.Value] = s
	return s.user, true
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
	Href, Label, Icon string
	Divider           bool
}

var nav = []navItem{
	{"/", "Dashboard", "layout-dashboard", false}, {"/accounts", "Snapshot", "landmark", false},
	{"/transactions", "Transactions", "arrow-left-right", false}, {"/loans", "Loans", "badge-indian-rupee", false}, {"/goals", "Goals", "target", false},
	{"/reports", "Reports", "chart-column", false}, {"/insights", "Insights", "trending-up", false}, {"/settings", "Settings", "settings", true},
}

// transactionsEnabled mirrors the app's switch (D-121).
var transactionsEnabled = false

type scopeOpt struct {
	Slug, Name string
	Current    bool
}

// shellPage is what every signed-in page renders with; later pages add their own fields.
type shellPage struct {
	Solo                                                                                           bool // single-profile Scope (templates hide owners)
	Title, Path, Here, Flash, ScopeName, CheckinHref, Initials, Username, For, Version, LastBackup string
	Nav                                                                                            []navItem
	Scopes                                                                                         []scopeOpt
	Profiles                                                                                       []fixtures.Profile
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
	sp := shellPage{Path: r.URL.Path, Here: r.URL.Path, ScopeName: name, Nav: nav, Username: user, Initials: strings.ToUpper(user[:min(2, len(user))]),
		CheckinHref: "/checkins/new", Version: versionLabel(), LastBackup: "today 09:12", Profiles: fixtures.ActiveProfiles()}
	if slug != "household" {
		sp.Solo = true
		sp.CheckinHref += "?profile=" + slug
	}
	sp.Scopes = []scopeOpt{{"household", "Household", slug == "household"}}
	for _, p := range sp.Profiles {
		sp.Scopes = append(sp.Scopes, scopeOpt{p.Slug(), p.Name, p.Slug() == slug})
	}
	return sp
}

// notFound handles every other signed-in URL.
func (a *app) notFound(w http.ResponseWriter, r *http.Request, _ string) { http.NotFound(w, r) }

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
	if c, err := r.Cookie("session"); err == nil {
		delete(a.sessions, c.Value)
	}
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
		msg = "Password must be at least 8 characters"
	case pass != r.FormValue("confirm"):
		msg = "Passwords do not match"
	}
	if msg != "" {
		a.render(w, http.StatusUnprocessableEntity, "setup.html", authPage{Step: 2, Username: user, Error: msg})
		return
	}
	a.mu.Lock()
	a.setupDone = true
	a.users[strings.ToLower(user)] = &account{owner: true, pass: pass}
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
	acct := a.users[user]
	ok := acct != nil && r.FormValue("password") == acct.pass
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
	empty := flag.Bool("empty", false, "start with no check-ins (shows the dashboard welcome)")
	flag.Parse()
	addr := "127.0.0.1:7071"
	log.Println("uipreview on http://" + addr)
	app := newApp(!*fresh, time.Now)
	app.empty = *empty
	log.Fatal(http.ListenAndServe(addr, app.handler()))
}

// versionLabel is the sidebar footer: app version from the git tag plus the short commit (C-10).
func versionLabel() string {
	commit := "no-commit"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, kv := range bi.Settings {
			if kv.Key == "vcs.revision" && len(kv.Value) >= 7 {
				commit = kv.Value[:7]
			}
		}
	}
	return version.Version + " · " + commit
}
