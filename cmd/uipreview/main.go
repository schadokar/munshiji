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

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/web"
)

const (
	goodPass    = fixtures.Password
	minPassword = 10
	maxFailed   = 5 // failed logins per minute per username (D-021)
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
}

func newApp(setupDone bool, now func() time.Time) *app {
	return &app{now: now, setupDone: setupDone, failed: map[string][]time.Time{}}
}

func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(web.FS))
	mux.HandleFunc("/setup", a.setup)
	mux.HandleFunc("/login", a.login)
	mux.HandleFunc("/", a.page)
	return mux
}

func (a *app) render(w http.ResponseWriter, status int, page string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := view.Render(w, web.FS, page, data); err != nil {
		log.Println(err)
	}
}

func signIn(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "preview", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// safeNext only allows paths on this site.
func safeNext(n string) string {
	if !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.HasPrefix(n, "/\\") {
		return "/"
	}
	return n
}

// page is every signed-in URL: no cookie means setup or login first (X-02).
func (a *app) page(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie("session"); err != nil {
		if !a.setupDone {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data := map[string]any{
		"NetWorth":    int64(123456700),
		"SavingsRate": 8.5,
		"AsOf":        time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC),
		"Rows": []struct {
			Name  string
			Paise int64
		}{{"HDFC Savings", 18420000}, {"FD 2027", 20000000}, {"ICICI Amazon Card", -500000}},
	}
	a.render(w, 200, "home.html", data)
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
	signIn(w)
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
		signIn(w)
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
