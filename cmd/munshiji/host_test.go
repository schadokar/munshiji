package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/adapters/datalock"
	"github.com/schadokar/munshiji/internal/adapters/folderpick"
	"github.com/schadokar/munshiji/internal/config"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

const hostPW = "correct-horse-1"

// fixture is a running host in the default folder (inside a temp HOME), served over HTTP.
type fixture struct {
	t      *testing.T
	h      *host
	ts     *httptest.Server
	client *http.Client // follows redirects, keeps cookies
	def    string       // the default data folder, where the pointer lives
	pick   *fakePicker
}

// fakePicker stands in for the OS dialog.
type fakePicker struct {
	avail, cancel bool
	path          string
	err           error
}

func (p *fakePicker) Available() bool { return p.avail }
func (p *fakePicker) Pick(context.Context, string, string) (string, bool, error) {
	return p.path, !p.cancel && p.err == nil, p.err
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("MUNSHIJI_DATA_DIR", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return startFixture(t, cfg.DataDir)
}

func startFixture(t *testing.T, dir string) *fixture {
	t.Helper()
	ctx := context.Background()
	lock, err := datalock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newApp(ctx, config.Config{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := prepare(ctx, a, dir); err != nil {
		t.Fatal(err)
	}
	pick := &fakePicker{avail: true, path: "/Users/x/munshiji-data"}
	a.web.FolderPicker = pick
	h := &host{ctx: ctx}
	h.install(a, dir, lock)
	ts := httptest.NewServer(h)
	t.Cleanup(func() { ts.Close(); h.stop(); h.app.db.Close(); h.lock.Release() })
	jar, _ := cookiejar.New(nil)
	def, _ := config.DefaultDir()
	return &fixture{t: t, h: h, ts: ts, client: &http.Client{Jar: jar}, def: def, pick: pick}
}

func (f *fixture) do(method, path string, form url.Values, hx bool) (*http.Response, string) {
	f.t.Helper()
	req, _ := http.NewRequest(method, f.ts.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	resp, err := f.client.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

// setup runs the real /setup page, adds a savings account holding ₹50,000 and returns the owner's ID.
func (f *fixture) setup() models.ID {
	f.t.Helper()
	ctx := context.Background()
	if resp, body := f.do("POST", "/setup", url.Values{"username": {"shubham"}, "password": {hostPW}, "confirm": {hostPW}}, false); resp.StatusCode != 200 {
		f.t.Fatalf("setup: %d %s", resp.StatusCode, body)
	}
	w := f.h.app.web
	ps, _ := w.Household.ListProfiles(ctx, false)
	acc, err := w.Ledger.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: ps[0].ID, Name: "HDFC Savings", Kind: "savings"})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := w.Checkins.Create(ctx, models.Checkin{ProfileID: ps[0].ID, CheckedOn: "2027-01-31", Balances: []models.CheckinBalance{{AccountID: acc.ID, Amount: 5_000_000}}}); err != nil {
		f.t.Fatal(err)
	}
	owner, err := sqlite.NewAuthStore(f.h.app.db).LoginByUsername(ctx, "shubham")
	if err != nil {
		f.t.Fatal(err)
	}
	return owner.ID
}

func (f *fixture) signIn(user string) {
	f.t.Helper()
	if resp, body := f.do("POST", "/login", url.Values{"username": {user}, "password": {hostPW}}, false); resp.StatusCode != 200 {
		f.t.Fatalf("login: %d %s", resp.StatusCode, body)
	}
}

func (f *fixture) sees50k() {
	f.t.Helper()
	if resp, body := f.do("GET", "/accounts", nil, false); resp.StatusCode != 200 || !strings.Contains(body, "50,000") {
		f.t.Fatalf("accounts after: %d, no ₹50,000", resp.StatusCode)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func pointer(t *testing.T) string {
	b, _ := os.ReadFile(filepath.Join(mustDefault(t), "location"))
	return strings.TrimSpace(string(b))
}

func mustDefault(t *testing.T) string {
	d, err := config.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func sessions(t *testing.T, f *fixture) (n int) {
	if err := f.h.app.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T-88.2 / T-100.11: a Settings move copies db and default backups/ (not overlay.yaml, which is only deleted), deletes the old copy, signs everyone out.
func TestMove_T88_2_NewFolder(t *testing.T) {
	f := newFixture(t)
	f.setup()
	os.WriteFile(filepath.Join(f.def, "overlay.yaml"), []byte("kinds: []\n"), 0o600)
	os.MkdirAll(filepath.Join(f.def, "backups"), 0o700)
	os.WriteFile(filepath.Join(f.def, "backups", "munshiji-20270101-090000.zip"), []byte("z"), 0o600)
	os.MkdirAll(filepath.Join(f.def, "demo"), 0o700)
	to := filepath.Join(t.TempDir(), "new")

	resp, _ := f.do("POST", "/settings/datafolder", url.Values{"folder": {to}}, true)
	if resp.StatusCode != 200 || resp.Header.Get("HX-Redirect") != "/login?moved=1" {
		t.Fatalf("move: %d %q", resp.StatusCode, resp.Header.Get("HX-Redirect"))
	}
	for _, n := range []string{"munshiji.db", "backups/munshiji-20270101-090000.zip"} {
		if !exists(filepath.Join(to, n)) {
			t.Errorf("target lacks %s", n)
		}
	}
	if exists(filepath.Join(to, "overlay.yaml")) {
		t.Error("overlay.yaml was copied")
	}
	for _, n := range []string{"munshiji.db", "munshiji.db-wal", "overlay.yaml", "backups", "demo", "munshiji.lock"} {
		if exists(filepath.Join(f.def, n)) {
			t.Errorf("old folder still has %s", n)
		}
	}
	if pointer(t) != to {
		t.Errorf("pointer = %q", pointer(t))
	}
	if n := sessions(t, f); n != 0 {
		t.Errorf("%d sessions left", n)
	}
	if _, body := f.do("GET", "/login?moved=1", nil, false); !strings.Contains(body, `Your data is now in <b title="`+to+`">new</b>. Sign in again.`) {
		t.Error("login page lacks the moved notice")
	}
	if resp, _ := f.do("GET", "/accounts", nil, false); resp.Request.URL.Path != "/login" {
		t.Error("old session still works")
	}
	f.signIn("shubham")
	f.sees50k()
	if cfg, _ := config.Load(); cfg.DataDir != to {
		t.Errorf("Load = %q", cfg.DataDir)
	}
}

func TestMove_T88_2_CustomBackupDirStays(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	custom := t.TempDir()
	os.WriteFile(filepath.Join(custom, "munshiji-20270101-090000.zip"), []byte("z"), 0o600)
	os.MkdirAll(filepath.Join(f.def, "backups"), 0o700) // a stale default folder: must not be copied
	if err := f.h.app.backup.SaveSettings(context.Background(), owner, custom, 7); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "new")
	if err := f.h.Move(context.Background(), owner, to); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(to, "backups")) { // older default-folder backups move too (see CustomBackupDirKeepsOldBackups)
		t.Error("old backups/ not copied")
	}
	if es, _ := os.ReadDir(custom); len(es) != 1 {
		t.Errorf("custom folder changed: %d entries", len(es))
	}
}

// T-88.3: a target that already has munshiji.db is refused; nothing changes.
func TestMove_T88_3_TargetHasData(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	to := t.TempDir()
	os.WriteFile(filepath.Join(to, "munshiji.db"), []byte("x"), 0o600)
	err := f.h.Move(context.Background(), owner, to)
	if !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "already has munshiji files") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "munshiji.db")); string(b) != "x" || pointer(t) != "" || !exists(filepath.Join(f.def, "munshiji.db")) {
		t.Error("something changed")
	}
	f.sees50k()
}

// T-88.4: a failure after the copy cleans the target and leaves the old app serving.
func TestMove_T88_4_FaultBeforePointer(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	f.h.Fault = func() error { return errors.New("disk fell over") }
	to := filepath.Join(t.TempDir(), "new")
	if err := f.h.Move(context.Background(), owner, to); err == nil {
		t.Fatal("fault ignored")
	}
	if exists(filepath.Join(to, "munshiji.db")) || pointer(t) != "" {
		t.Error("target or pointer left behind")
	}
	l, err := datalock.Acquire(to)
	if err != nil {
		t.Fatalf("target still locked: %v", err)
	}
	l.Release()
	f.sees50k() // the signed-in session still works
}

// T-88.5: only the owner moves; MUNSHIJI_DATA_DIR and demo mode refuse.
func TestMove_T88_5_OwnerAndLocked(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	member, err := f.h.app.auth.AddLogin(context.Background(), owner, "maya", hostPW)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "new")
	if err := f.h.Move(context.Background(), member.ID, to); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("member move: %v", err)
	}
	f.h.locked = true
	if !f.h.Locked() || !errors.Is(f.h.Move(context.Background(), owner, to), models.ErrForbidden) {
		t.Fatal("locked host moved")
	}
	if _, body := f.do("GET", "/settings/backup", nil, false); !strings.Contains(body, "MUNSHIJI_DATA_DIR") || strings.Contains(body, "datafolder-change") {
		t.Error("locked Settings should show the path read-only")
	}
	if resp, _ := f.do("POST", "/settings/datafolder", url.Values{"folder": {to}}, true); resp.StatusCode != 403 {
		t.Errorf("locked POST = %d", resp.StatusCode)
	}
	f.h.locked, f.h.demo = false, true
	f.h.app.web.DataFolder = nil
	f.h.handler = nil
	f.h.install(f.h.app, f.h.dir, f.h.lock)
	if _, body := f.do("GET", "/settings/backup", nil, false); strings.Contains(body, "datafolder") {
		t.Error("demo shows the data folder section")
	}
}

// T-88.6: moving to a custom folder and back to the default removes the pointer.
func TestMove_T88_6_BackToDefault(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	away := filepath.Join(t.TempDir(), "away")
	if err := f.h.Move(context.Background(), owner, away); err != nil {
		t.Fatal(err)
	}
	if err := f.h.Move(context.Background(), owner, f.def); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(f.def, "location")) || exists(away) {
		t.Error("pointer or the custom folder left behind")
	}
	f.signIn("shubham")
	f.sees50k()
}

// T-88.7: onboarding with a new folder sets the household up there.
func TestSetup_T88_7_NewFolder(t *testing.T) {
	f := newFixture(t)
	_, body := f.do("GET", "/setup", nil, false)
	if !strings.Contains(body, `name="folder" value="`+f.def+`"`) {
		t.Fatalf("step 1 lacks the prefilled folder %q", f.def)
	}
	to := filepath.Join(t.TempDir(), "mine")
	resp, _ := f.do("POST", "/setup", url.Values{"folder": {to}, "username": {"shubham"}, "password": {hostPW}, "confirm": {hostPW}}, false)
	if resp.StatusCode != 200 || resp.Request.URL.Path != "/" {
		t.Fatalf("setup landed on %s (%d)", resp.Request.URL.Path, resp.StatusCode)
	}
	if pointer(t) != to || !exists(filepath.Join(to, "munshiji.db")) || exists(filepath.Join(f.def, "munshiji.db")) {
		t.Error("data not moved to the chosen folder")
	}
	if ok, _ := f.h.app.auth.IsSetUp(context.Background()); !ok || f.h.Path() != to {
		t.Error("household not set up in the new folder")
	}
}

// T-88.8: onboarding onto a folder that already holds munshiji data adopts it.
func TestSetup_T88_8_AdoptExisting(t *testing.T) {
	existing := t.TempDir()
	ctx := context.Background()
	a, err := newApp(ctx, config.Config{DataDir: existing})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.auth.Setup(ctx, "maya", hostPW); err != nil {
		t.Fatal(err)
	}
	a.db.Close()

	f := newFixture(t)
	f.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, _ := f.do("POST", "/setup", url.Values{"folder": {existing}, "username": {"x"}, "password": {hostPW}, "confirm": {hostPW}}, false)
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?found=1" {
		t.Fatalf("adopt: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if _, body := f.do("GET", "/login?found=1", nil, false); !strings.Contains(body, "Found munshiji data here, sign in") {
		t.Error("no found notice")
	}
	f.client.CheckRedirect = nil
	f.signIn("maya")
	if pointer(t) != existing {
		t.Errorf("pointer = %q", pointer(t))
	}
}

// T-88.9: bad paths are refused with the app's own message and change nothing.
func TestMove_T88_9_BadPaths(t *testing.T) {
	f := newFixture(t)
	f.setup()
	readonly := t.TempDir()
	os.Chmod(readonly, 0o500)
	defer os.Chmod(readonly, 0o700)
	for _, c := range []struct{ name, path, want string }{
		{"relative", "some/where", "full folder path"},
		{"unwritable", filepath.Join(readonly, "x"), "Cannot create"},
		{"current", f.def, "different folder"},
		{"inside", filepath.Join(f.def, "sub"), "different folder"},
		{"holding", filepath.Dir(f.def), "different folder"},
	} {
		resp, body := f.do("POST", "/settings/datafolder", url.Values{"folder": {c.path}}, true)
		if resp.StatusCode != 422 || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %q", c.name, resp.StatusCode, body)
		}
	}
	if pointer(t) != "" || !exists(filepath.Join(f.def, "munshiji.db")) || exists(filepath.Join(f.def, "sub")) {
		t.Error("something changed")
	}
	home, _ := os.UserHomeDir()
	if got, err := f.h.target("~/x"); err != nil || got != filepath.Join(home, "x") {
		t.Errorf("~ expansion: %q %v", got, err)
	}
}

// Setup with "~/mj" lands on the dashboard: the repeated POST finds itself already in that folder.
func TestSetup_Tilde(t *testing.T) {
	f := newFixture(t)
	home, _ := os.UserHomeDir()
	resp, _ := f.do("POST", "/setup", url.Values{"folder": {"~/mj"}, "username": {"shubham"}, "password": {hostPW}, "confirm": {hostPW}}, false)
	if resp.StatusCode != 200 || resp.Request.URL.Path != "/" {
		t.Fatalf("setup landed on %s (%d)", resp.Request.URL.Path, resp.StatusCode)
	}
	if pointer(t) != filepath.Join(home, "mj") {
		t.Errorf("pointer = %q", pointer(t))
	}
}

// A target holding a folder of the user's own named like ours is refused, and the folder survives.
func TestMove_ExistingBackupsFolderSurvives(t *testing.T) {
	f := newFixture(t)
	f.setup()
	to := t.TempDir()
	os.MkdirAll(filepath.Join(to, "backups"), 0o700)
	os.WriteFile(filepath.Join(to, "backups", "keep.txt"), []byte("mine"), 0o600)
	resp, body := f.do("POST", "/settings/datafolder", url.Values{"folder": {to}}, true)
	if resp.StatusCode != 422 || !strings.Contains(body, "already has munshiji files") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if !exists(filepath.Join(to, "backups", "keep.txt")) || !exists(filepath.Join(f.def, "munshiji.db")) {
		t.Error("something was deleted")
	}
}

func TestAdopt_ExistingBackupsFolderRefused(t *testing.T) {
	f := newFixture(t) // not set up yet
	to := t.TempDir()
	os.MkdirAll(filepath.Join(to, "backups"), 0o700)
	if _, err := f.h.Adopt(context.Background(), to); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("adopt: %v", err)
	}
	if !exists(filepath.Join(to, "backups")) || pointer(t) != "" {
		t.Error("something changed")
	}
}

// Older backups made before a custom folder was set move along; a custom folder elsewhere is untouched.
func TestMove_CustomBackupDirKeepsOldBackups(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	custom := t.TempDir()
	os.WriteFile(filepath.Join(custom, "new.zip"), []byte("n"), 0o600)
	os.MkdirAll(filepath.Join(f.def, "backups"), 0o700)
	os.WriteFile(filepath.Join(f.def, "backups", "old.zip"), []byte("o"), 0o600)
	if err := f.h.app.backup.SaveSettings(context.Background(), owner, custom, 7); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "new")
	if err := f.h.Move(context.Background(), owner, to); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(to, "backups", "old.zip")) || !exists(filepath.Join(custom, "new.zip")) {
		t.Error("old backups not copied or custom folder touched")
	}
}

// A custom folder inside the old data folder is neither copied nor deleted, so the old folder stays.
func TestMove_CustomBackupDirInsideOldStays(t *testing.T) {
	f := newFixture(t)
	owner := f.setup()
	custom := filepath.Join(f.def, "mybk")
	os.MkdirAll(custom, 0o700)
	os.WriteFile(filepath.Join(custom, "a.zip"), []byte("a"), 0o600)
	if err := f.h.app.backup.SaveSettings(context.Background(), owner, custom, 7); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "new")
	if err := f.h.Move(context.Background(), owner, to); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(custom, "a.zip")) || exists(filepath.Join(f.def, "munshiji.db")) {
		t.Error("custom folder deleted or old database left")
	}
	if exists(filepath.Join(to, "mybk")) {
		t.Error("custom folder copied")
	}
}

// T-89.3, T-89.4: the pick fragment, cancel, busy, and who may ask.
func TestPick_T89_3_Fragment(t *testing.T) {
	f := newFixture(t)
	// before setup: open to anyone
	resp, body := f.do("POST", "/datafolder/pick", url.Values{"go": {"Next"}}, true)
	if resp.StatusCode != 200 || !strings.Contains(body, `<b data-testid="folder-name" title="/Users/x/munshiji-data">munshiji-data</b>`) || !strings.Contains(body, `<input type="hidden" name="folder" value="/Users/x/munshiji-data">`) || !strings.Contains(body, `id="folder-go"`) || strings.Contains(body, "disabled") {
		t.Fatalf("pick: %d %s", resp.StatusCode, body)
	}
	f.pick.cancel = true
	if resp, body := f.do("POST", "/datafolder/pick", nil, true); resp.StatusCode != 204 || body != "" {
		t.Errorf("cancel: %d %q", resp.StatusCode, body)
	}
	f.pick.cancel, f.pick.err = false, folderpick.ErrBusy
	if resp, _ := f.do("POST", "/datafolder/pick", nil, true); resp.StatusCode != 409 {
		t.Errorf("busy = %d", resp.StatusCode)
	}
	f.pick.err = nil

	owner := f.setup()
	f.client.Jar, _ = cookiejar.New(nil) // setup signed the owner in
	if resp, _ := f.do("POST", "/datafolder/pick", nil, false); resp.Request.URL.Path != "/login" {
		t.Errorf("signed out should reach login, got %s", resp.Request.URL.Path)
	}
	if _, err := f.h.app.auth.AddLogin(context.Background(), owner, "maya", hostPW); err != nil {
		t.Fatal(err)
	}
	f.signIn("maya")
	if resp, _ := f.do("POST", "/datafolder/pick", nil, true); resp.StatusCode != 403 {
		t.Errorf("member = %d", resp.StatusCode)
	}
	f.signIn("shubham")
	// the current folder stays disabled in the drawer flow
	f.pick.path = f.h.dir
	if _, body := f.do("POST", "/datafolder/pick", url.Values{"go": {"Move data"}}, true); !strings.Contains(body, "disabled") {
		t.Error("picking the current folder should keep Move data disabled")
	}
	f.h.locked = true
	if resp, _ := f.do("POST", "/datafolder/pick", nil, true); resp.StatusCode != 404 {
		t.Errorf("locked = %d", resp.StatusCode)
	}
}

// T-89.5, T-89.6: the text input is the only control without a dialog; names carry the path in title.
func TestPick_T89_5_Display(t *testing.T) {
	f := newFixture(t)
	f.setup()
	f.signIn("shubham")
	_, body := f.do("GET", "/settings/backup", nil, false)
	if !strings.Contains(body, `title="`+f.h.dir+`">`+filepath.Base(f.h.dir)+"</p>") {
		t.Errorf("section lacks name with title: %s", body)
	}
	_, drawer := f.do("GET", "/settings/drawer?kind=datafolder", nil, true)
	if !strings.Contains(drawer, "Choose folder…") || !strings.Contains(drawer, `<small class="muted">`+f.h.dir) || !strings.Contains(drawer, "disabled") {
		t.Errorf("drawer: %s", drawer)
	}
	noTypePath(t, drawer)
	f.pick.avail = false
	_, drawer = f.do("GET", "/settings/drawer?kind=datafolder", nil, true)
	if strings.Contains(drawer, "Choose folder…") || !strings.Contains(drawer, `<input name="folder"`) || strings.Contains(drawer, "disabled") {
		t.Errorf("unavailable drawer: %s", drawer)
	}
}

func TestPick_T89_5_Setup(t *testing.T) {
	f := newFixture(t)
	_, body := f.do("GET", "/setup", nil, false)
	if !strings.Contains(body, "Choose folder…") || !strings.Contains(body, `type="hidden" name="folder"`) || !strings.Contains(body, `title="`+f.h.dir+`"`) {
		t.Errorf("setup step 1: %s", body)
	}
	noTypePath(t, body)
	f.pick.avail = false
	if _, body = f.do("GET", "/setup", nil, false); strings.Contains(body, "Choose folder…") || !strings.Contains(body, `<input name="folder"`) {
		t.Errorf("setup step 1 without dialog: %s", body)
	}
}

// T-89.9: with a picker, Choose folder… is the only control and shows a spinner while open.
func noTypePath(t *testing.T, html string) {
	t.Helper()
	for _, bad := range []string{"data-typepath", "Type a path instead", `type="text" name="folder"`, `<input name="folder"`} {
		if strings.Contains(html, bad) {
			t.Errorf("unexpected %q: %s", bad, html)
		}
	}
	if !strings.Contains(html, `hx-disabled-elt="this"`) || !strings.Contains(html, `class="spinner"`) {
		t.Errorf("Choose button lacks disabled-elt or spinner: %s", html)
	}
}
