package handlers

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
	"github.com/schadokar/munshiji/internal/usecase/auth"
	"github.com/schadokar/munshiji/internal/usecase/backup"
	"github.com/schadokar/munshiji/internal/usecase/catalogue"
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
	"github.com/schadokar/munshiji/web"
)

// Deps are the usecases the handlers call. Handlers fill the view models the UI was built
// against (internal/handlers/http/view) and render the templates in web/templates.
type Deps struct {
	Auth         *auth.Service
	Household    *household.Service
	Ledger       *ledger.Service
	Checkins     *checkin.Service
	Loans        *loan.Service
	Records      *record.Service
	Commitments  *commitment.Service
	Goals        *goal.Service
	Report       *report.Service
	Insights     *insight.Service
	AssetMix     *assetmix.Service
	Catalogue    *catalogue.Service
	Market       *market.Service
	Backup       *backup.Service
	Export       *export.Service
	Kinds        *kinds.Service
	DataFolder   DataFolder   // nil in demo mode: no folder control
	FolderPicker FolderPicker // nil in demo mode
	Clock        models.Clock
	Version      string
	Demo         bool // `munshiji demo`: banner on every page, credentials hint on sign-in
	Log          *slog.Logger
}

// DataFolder is where the data lives and how it moves (D-137); the host in cmd/munshiji implements it.
type DataFolder interface {
	Path() string
	Locked() bool // MUNSHIJI_DATA_DIR fixes the folder
	Move(ctx context.Context, actor models.ID, to string) error
	Adopt(ctx context.Context, to string) (setUp bool, err error)
}

// FolderPicker opens the OS folder dialog on this machine (D-138); ok is false when the user cancelled.
type FolderPicker interface {
	Available() bool
	Pick(ctx context.Context, prompt, start string) (path string, ok bool, err error)
}

type Server struct{ Deps }

func NewServer(d Deps) *Server {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Server{d}
}

// reqCtx is what a signed-in request knows: who is signed in and which Scope the pages cover (D-023).
type reqCtx struct {
	Login     models.Login
	Token     string
	Scope     models.Scope // zero when the household has no active profile yet
	ScopeID   string       // "household" or a profile ID
	ScopeName string
	Profiles  []models.Profile // active
}

// ownerLabel is the owner name to show: blank when the Scope is one profile (Sir's rule).
func (c *reqCtx) ownerLabel(name string) string {
	if c.ScopeID != "household" {
		return ""
	}
	return name
}

// handler returns an error for the central mapping; pages that re-render a form on bad input
// handle ErrInvalid themselves and return nil.
type handler func(w http.ResponseWriter, r *http.Request, c *reqCtx) error

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /healthz", New(s.Version))
	mux.Handle("GET /static/", http.FileServerFS(web.FS))
	mux.HandleFunc("/setup", s.setup)
	mux.HandleFunc("POST /datafolder/pick", s.pickFolder)
	mux.HandleFunc("/login", s.login)
	mux.HandleFunc("GET /scope", s.guarded(s.setScope))
	mux.HandleFunc("POST /logout", s.guarded(s.logout))

	mux.HandleFunc("GET /{$}", s.guarded(s.dashboard))
	if transactionsEnabled {
		mux.HandleFunc("GET /transactions", s.guarded(s.transactions))
		mux.HandleFunc("GET /transactions/drawer", s.guarded(s.txDrawerGet))
		mux.HandleFunc("POST /transactions", s.guarded(s.txSave))
		mux.HandleFunc("POST /transactions/{id}/delete", s.guarded(s.txDelete))
	}

	mux.HandleFunc("GET /checkins/new", s.guarded(s.checkinNew))
	mux.HandleFunc("GET /checkins/rows/{kind}", s.guarded(s.checkinRows))
	mux.HandleFunc("GET /checkins/{id}", s.guarded(s.checkinEdit))
	mux.HandleFunc("POST /checkins/preview", s.guarded(s.checkinPreview))
	mux.HandleFunc("POST /checkins/{id}/delete", s.guarded(s.checkinDelete))
	mux.HandleFunc("POST /checkins", s.guarded(s.checkinSave))

	mux.HandleFunc("GET /accounts", s.guarded(s.accountsPage))
	mux.HandleFunc("GET /accounts/drawer", s.guarded(s.drawerGet))
	mux.HandleFunc("GET /accounts/emi", s.guarded(s.emiGet))
	mux.HandleFunc("GET /accounts/{id}/edit", s.guarded(s.editGet))
	mux.HandleFunc("POST /accounts", s.guarded(s.accountSave))
	mux.HandleFunc("POST /accounts/{id}/archive", s.guarded(s.accountArchive))
	mux.HandleFunc("POST /accounts/{id}/entries", s.guarded(s.entryAdd))
	mux.HandleFunc("POST /accounts/{id}/entries/{eid}/delete", s.guarded(s.entryDelete))
	mux.HandleFunc("GET /catalogue/search", s.guarded(s.catalogueSearch))
	mux.HandleFunc("POST /catalogue/items", s.guarded(s.catalogueAdd))

	mux.HandleFunc("GET /loans", s.guarded(s.loansPage))
	mux.HandleFunc("GET /loans/{id}/rate", s.guarded(s.rateGet))
	mux.HandleFunc("POST /loans/{id}/rate", s.guarded(s.rateSave))

	mux.HandleFunc("GET /goals", s.guarded(s.goalsPage))
	mux.HandleFunc("GET /goals/drawer", s.guarded(s.goalDrawerGet))
	mux.HandleFunc("POST /goals/preview", s.guarded(s.goalPreview))
	mux.HandleFunc("POST /goals", s.guarded(s.goalSave))
	mux.HandleFunc("POST /goals/{id}/archive", s.guarded(s.goalArchive(true)))
	mux.HandleFunc("POST /goals/{id}/unarchive", s.guarded(s.goalArchive(false)))

	mux.HandleFunc("GET /commitments", s.guarded(s.commitmentsPage))
	mux.HandleFunc("GET /commitments/drawer", s.guarded(s.commitmentDrawerGet))
	mux.HandleFunc("POST /commitments", s.guarded(s.commitmentSave))
	mux.HandleFunc("POST /commitments/{id}/delete", s.guarded(s.commitmentDelete))

	mux.HandleFunc("GET /reports", s.guarded(s.reportsPage))

	mux.HandleFunc("GET /insights", s.guarded(s.insightsPage))
	mux.HandleFunc("POST /insights/assumptions", s.guarded(s.saveAssumptions))
	mux.HandleFunc("POST /insights/emergency", s.guarded(s.saveEmergency))

	mux.HandleFunc("GET /settings", s.guarded(s.settingsPage))
	mux.HandleFunc("GET /settings/{section}", s.guarded(s.settingsPage))
	mux.HandleFunc("GET /settings/drawer", s.guarded(s.settingsDrawer))
	mux.HandleFunc("POST /settings/mylogin/password", s.guarded(s.changePassword))
	mux.HandleFunc("POST /settings/mylogin/signout-others", s.guarded(s.signOutOthers))
	mux.HandleFunc("POST /settings/profiles", s.guarded(s.saveProfile))
	mux.HandleFunc("POST /settings/profiles/archive", s.guarded(s.archiveProfile))
	mux.HandleFunc("POST /settings/profiles/household", s.guarded(s.householdProfile))
	mux.HandleFunc("POST /settings/tags", s.guarded(s.saveTag))
	mux.HandleFunc("POST /settings/tags/archive", s.guarded(s.archiveTag))
	mux.HandleFunc("POST /settings/categories", s.guarded(s.saveCategory))
	mux.HandleFunc("POST /settings/categories/archive", s.guarded(s.archiveCategory))
	// owner only (D-022): a member gets 403
	mux.HandleFunc("POST /settings/kinds", s.guarded(ownerOnly(s.saveKind)))
	mux.HandleFunc("POST /settings/kinds/archive", s.guarded(ownerOnly(s.archiveKind)))
	mux.HandleFunc("POST /settings/kinds/delete", s.guarded(ownerOnly(s.deleteKind)))
	mux.HandleFunc("POST /settings/logins", s.guarded(ownerOnly(s.addLogin)))
	mux.HandleFunc("POST /settings/logins/reset", s.guarded(ownerOnly(s.resetLogin)))
	mux.HandleFunc("POST /settings/logins/remove", s.guarded(ownerOnly(s.removeLogin)))
	mux.HandleFunc("GET /settings/backup/download", s.guarded(ownerOnly(s.downloadBackup)))
	mux.HandleFunc("GET /settings/backup/export", s.guarded(ownerOnly(s.exportCSV)))
	mux.HandleFunc("POST /settings/backup/auto", s.guarded(ownerOnly(s.saveAuto)))
	mux.HandleFunc("POST /settings/backup/restore", s.guarded(ownerOnly(s.restore)))
	mux.HandleFunc("POST /settings/datafolder", s.guarded(ownerOnly(s.moveDataFolder)))

	mux.HandleFunc("GET /checkins", s.guarded(s.checkinsRedirect))
	mux.HandleFunc("/", s.guarded(func(http.ResponseWriter, *http.Request, *reqCtx) error { return models.ErrNotFound }))
	return s.recoverer(s.logRequests(s.securityHeaders(s.sameOrigin(mux))))
}

// ---- middleware ----

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(sw, r)
		s.Log.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.Log.Error("panic", "path", r.URL.Path, "value", v, "stack", string(debug.Stack()))
				s.errorPage(w, http.StatusInternalServerError, "Something went wrong. It has been logged.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// securityHeaders: no inline scripts anywhere (the templates only load /static scripts and
// application/json data blocks). style-src allows inline style attributes: the templates set
// bar widths and colours that way.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// sameOrigin is the CSRF check for a localhost app: the session cookie is SameSite=Strict, and
// on top of that a state-changing request whose Origin (or, without one, Referer) names another
// host is refused. A request with neither header (curl, tests) is allowed: browsers always send
// Origin on cross-site POSTs.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			from := r.Header.Get("Origin")
			if from == "" {
				from = r.Header.Get("Referer")
			}
			if from != "" {
				u, err := url.Parse(from)
				if err != nil || u.Host != r.Host {
					s.errorPage(w, http.StatusForbidden, "Cross-site request refused.")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---- sessions and Scope ----

const sessionCookie, scopeCookie = "session", "scope"

// demoProfile is the Scope a demo sign-in starts on: Arjun, from demo.sql.
const demoProfile = "p-2-arjun"

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, MaxAge: maxAge})
}

// safeNext only allows paths on this site.
func safeNext(n string) string {
	if !strings.HasPrefix(n, "/") || strings.HasPrefix(n, "//") || strings.HasPrefix(n, "/\\") {
		return "/"
	}
	return n
}

// guarded sends visitors to setup or login first (T-13.1, T-13.2), then builds the request context.
func (s *Server) guarded(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Signed-in pages are never cached, so Back after signing out cannot show them.
		w.Header().Set("Cache-Control", "no-store")
		ctx := r.Context()
		ok, err := s.Auth.IsSetUp(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		cookie, err := r.Cookie(sessionCookie)
		var login models.Login
		if err == nil {
			login, err = s.Auth.Validate(ctx, cookie.Value)
		}
		if err != nil {
			if cookie != nil && !errors.Is(err, auth.ErrUnauthenticated) {
				s.fail(w, r, err)
				return
			}
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		c, err := s.requestContext(r, login, cookie.Value)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if err := h(w, r, c); err != nil {
			s.fail(w, r, err)
		}
	}
}

// ownerOnly refuses members (T-13.5).
func ownerOnly(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
		if !c.Login.IsOwner {
			return models.ErrForbidden
		}
		return h(w, r, c)
	}
}

// requestContext resolves the Scope from the cookie: a profile ID, or anything else (unknown,
// archived, empty) means the Household (D-023, D-042). With no cookie yet, the profile named
// like the login is the default (D-062).
func (s *Server) requestContext(r *http.Request, login models.Login, token string) (*reqCtx, error) {
	ctx := r.Context()
	profiles, err := s.Household.ListProfiles(ctx, false)
	if err != nil {
		return nil, err
	}
	c := &reqCtx{Login: login, Token: token, ScopeID: "household", ScopeName: "Household", Profiles: profiles}
	want := "household"
	if ck, err := r.Cookie(scopeCookie); err == nil {
		want = ck.Value
	} else {
		if s.Demo {
			want = demoProfile
		}
		for _, p := range profiles { // no choice yet: the profile named like the login (D-062)
			if strings.EqualFold(p.Name, login.Username) {
				want = string(p.ID)
			}
		}
	}
	if want != "household" {
		if sc, err := s.Household.Profile(ctx, models.ID(want)); err == nil {
			c.Scope, c.ScopeID = sc, want
			for _, p := range profiles {
				if string(p.ID) == want {
					c.ScopeName = p.Name
				}
			}
			return c, nil
		}
	}
	if sc, err := s.Household.Household(ctx); err == nil {
		c.Scope = sc
	} else if !errors.Is(err, models.ErrNotFound) {
		return nil, err
	}
	return c, nil
}

// ---- rendering and errors ----

func (s *Server) render(w http.ResponseWriter, status int, page string, data any) error {
	var buf bytes.Buffer
	if err := view.Render(&buf, web.FS, page, data, s.Demo, transactionsEnabled); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

func (s *Server) block(w http.ResponseWriter, status int, name string, data any) error {
	var buf bytes.Buffer
	if err := view.RenderBlock(&buf, web.FS, name, data, transactionsEnabled); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}

var errorTmpl = template.Must(template.New("err").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8">
<title>{{.Status}} · munshiji</title><link rel="stylesheet" href="/static/css/app.css"></head>
<body><main class="page"><div class="screen"><div class="authbox"><h1>{{.Status}}</h1><p data-testid="error-message">{{.Message}}</p><p><a href="/">Back to the dashboard</a></p></div></div></main></body></html>`))

func (s *Server) errorPage(w http.ResponseWriter, status int, msg string) {
	var buf bytes.Buffer
	errorTmpl.Execute(&buf, map[string]any{"Status": status, "Message": msg})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// fail maps a domain error to a status: ErrInvalid 422, ErrConflict 409, ErrNotFound 404,
// ErrForbidden 403, anything else a generic 500 whose detail goes to the log only.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, models.ErrNotFound):
		s.errorPage(w, http.StatusNotFound, "That page or record does not exist.")
	case errors.Is(err, models.ErrForbidden):
		s.errorPage(w, http.StatusForbidden, "Only the owner can do that.")
	case errors.Is(err, models.ErrConflict):
		s.errorPage(w, http.StatusConflict, cleanMessage(err))
	case errors.Is(err, models.ErrInvalid):
		s.errorPage(w, http.StatusUnprocessableEntity, cleanMessage(err))
	default:
		s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		s.errorPage(w, http.StatusInternalServerError, "Something went wrong. It has been logged.")
	}
}

// cleanMessage drops the sentinel suffix ("...: invalid") that wrapping adds.
func cleanMessage(err error) string {
	m := err.Error()
	for _, sentinel := range []error{models.ErrInvalid, models.ErrConflict, models.ErrNotFound, models.ErrForbidden} {
		m = strings.TrimSuffix(m, ": "+sentinel.Error())
	}
	return m
}

// redirect sends the browser on; htmx requests get HX-Redirect so the whole page navigates.
func redirect(w http.ResponseWriter, r *http.Request, to string) error {
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", to)
		return nil
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
	return nil
}
