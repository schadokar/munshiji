package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/schadokar/munshiji/internal/adapters/datalock"
	"github.com/schadokar/munshiji/internal/config"
	handlers "github.com/schadokar/munshiji/internal/handlers/http"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
)

// host owns the running app so the data folder can move while serving (D-137). It is the
// http.Handler and the handlers' DataFolder.
type host struct {
	ctx    context.Context
	locked bool // MUNSHIJI_DATA_DIR fixes the folder
	demo   bool // no folder control

	mu      sync.RWMutex // requests read-lock; the two that move the folder write-lock
	app     *app
	dir     string
	lock    *datalock.Lock
	handler http.Handler
	stop    context.CancelFunc // ends the current app's backup scheduler

	// Fault, if set, is called after the copy and before the pointer is written; an error aborts the move. For tests.
	Fault func() error
}

// install makes a the running app: handler, scheduler.
func (h *host) install(a *app, dir string, lock *datalock.Lock) {
	if !h.demo {
		a.web.DataFolder = h
	}
	h.app, h.dir, h.lock = a, dir, lock
	h.handler = handlers.NewServer(a.web).Handler()
	h.startBackups()
}

func (h *host) startBackups() {
	ctx, stop := context.WithCancel(h.ctx)
	h.stop = stop
	h.app.backup.Start(ctx, func(msg string, err error) {
		if !errors.Is(err, context.Canceled) { // a move or shutdown stopped it
			slog.Error(msg, "err", err)
		}
	})
}

// ServeHTTP runs a request on the current app. Moving the folder swaps the app, so those two
// requests hold the write lock for their whole run and Move/Adopt rely on that.
func (h *host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && (r.URL.Path == "/settings/datafolder" || r.URL.Path == "/setup") {
		h.mu.Lock()
		defer h.mu.Unlock()
	} else {
		h.mu.RLock()
		defer h.mu.RUnlock()
	}
	h.handler.ServeHTTP(w, r)
}

func (h *host) Path() string { return h.dir }
func (h *host) Locked() bool { return h.locked }

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// expand turns what was typed into a clean absolute path (~ expanded).
func expand(to string) (string, error) {
	to = strings.TrimSpace(to)
	if to == "~" || strings.HasPrefix(to, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		to = filepath.Join(home, to[1:])
	}
	if !filepath.IsAbs(to) {
		return "", invalid("Enter a full folder path, like /Users/you/munshiji")
	}
	return filepath.Clean(to), nil
}

// target checks and prepares the folder to move to: not the current folder or inside/around
// it, creatable and writable.
func (h *host) target(to string) (string, error) {
	to, err := expand(to)
	if err != nil {
		return "", err
	}
	if within(h.dir, to) || within(to, h.dir) {
		return "", invalid("Choose a different folder, not the current one or one inside or around it")
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return "", invalid("Cannot create that folder")
	}
	probe, err := os.CreateTemp(to, ".write-test-")
	if err != nil {
		return "", invalid("Cannot write to that folder")
	}
	probe.Close()
	os.Remove(probe.Name())
	return to, nil
}

// dataNames is what munshiji keeps in a data folder, and nothing else.
var dataNames = []string{"munshiji.db", "munshiji.db-wal", "munshiji.db-shm", "overlay.yaml", "backups", "demo"}

// holdsData reports whether dir has any of dataNames, other than the ones in except.
func holdsData(dir string, except ...string) bool {
	for _, n := range dataNames {
		if !slices.Contains(except, n) && fileExists(filepath.Join(dir, n)) {
			return true
		}
	}
	return false
}

const filesMsg = "That folder already has munshiji files; choose an empty folder or a new one"

// within reports whether p is dir or below it.
func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Move copies everything to the empty folder `to`, switches to it, signs everyone out and
// deletes the old copy. The caller holds the write lock (see ServeHTTP). Order is D-137's:
// nothing old is deleted before the copy is verified and the pointer written.
func (h *host) Move(ctx context.Context, actor models.ID, to string) error {
	if h.locked || h.demo {
		return fmt.Errorf("The data folder is set by MUNSHIJI_DATA_DIR: %w", models.ErrForbidden)
	}
	if l, err := sqlite.NewAuthStore(h.app.db).LoginByID(ctx, actor); err != nil {
		return err
	} else if !l.IsOwner {
		return fmt.Errorf("only the owner can move the data folder: %w", models.ErrForbidden)
	}
	to, err := h.target(to)
	if err != nil {
		return err
	}
	if holdsData(to) {
		return invalid(filesMsg)
	}
	custom, err := h.customBackupDir(ctx)
	if err != nil {
		return err
	}
	na, nlock, err := h.switchTo(ctx, to, func() error { return h.copyTo(ctx, to, custom) })
	if err != nil {
		return err
	}
	if err := na.auth.SignOutAll(ctx); err != nil { // after the pointer: a failed sign-out only leaves sessions valid
		slog.Error("could not sign out after the move", "err", err)
	}
	h.finish(na, to, nlock, custom)
	return nil
}

// Adopt switches to `to` without copying: the existing munshiji data there, or a new empty
// database. Only before setup, so nothing of value sits in the old folder.
func (h *host) Adopt(ctx context.Context, to string) (bool, error) {
	if h.locked || h.demo {
		return false, fmt.Errorf("The data folder is set by MUNSHIJI_DATA_DIR: %w", models.ErrForbidden)
	}
	if cur, err := expand(to); err != nil {
		return false, err
	} else if cur == h.dir { // already here: nothing to switch
		return false, nil
	}
	if ok, err := h.app.auth.IsSetUp(ctx); err != nil || ok {
		return false, errors.Join(err, models.ErrForbidden)
	}
	to, err := h.target(to)
	if err != nil {
		return false, err
	}
	statErr := error(nil)
	if !fileExists(filepath.Join(to, "munshiji.db")) {
		statErr = fs.ErrNotExist
		if holdsData(to) {
			return false, invalid(filesMsg)
		}
	}
	na, nlock, err := h.switchTo(ctx, to, nil)
	if err != nil {
		return false, err
	}
	h.finish(na, to, nlock, "")
	setUp := statErr == nil
	if setUp {
		setUp, err = na.auth.IsSetUp(ctx)
	}
	return setUp, err
}

// switchTo locks the target, runs copy into it, opens and checks the app there and writes
// the pointer. Any failure cleans what it made and leaves the old app running.
func (h *host) switchTo(ctx context.Context, to string, copy func() error) (*app, *datalock.Lock, error) {
	nlock, err := datalock.Acquire(to)
	if err != nil {
		return nil, nil, err
	}
	h.stop()                 // the scheduler must not write while the folder is copied
	had := map[string]bool{} // never delete what was there before
	for _, n := range dataNames {
		had[n] = fileExists(filepath.Join(to, n))
	}
	var na *app
	fail := func(err error) (*app, *datalock.Lock, error) {
		if na != nil {
			na.db.Close()
		}
		for _, n := range dataNames {
			if !had[n] {
				os.RemoveAll(filepath.Join(to, n))
			}
		}
		nlock.Release()
		os.Remove(filepath.Join(to, "munshiji.lock"))
		h.startBackups()
		return nil, nil, err
	}
	if copy != nil {
		if err := copy(); err != nil {
			return fail(err)
		}
		if h.Fault != nil {
			if err := h.Fault(); err != nil {
				return fail(err)
			}
		}
	}
	if na, err = newApp(ctx, config.Config{DataDir: to}); err != nil {
		return fail(err)
	}
	if err := prepare(ctx, na, to); err != nil {
		return fail(err)
	}
	if err := config.SetLocation(to); err != nil {
		return fail(err)
	}
	return na, nlock, nil
}

// finish swaps to the new app and deletes the old folder's data, except anything at or around keep (a custom backup folder).
func (h *host) finish(na *app, to string, nlock *datalock.Lock, keep string) {
	old, oldDir, oldLock := h.app, h.dir, h.lock
	h.install(na, to, nlock)
	old.db.Close()
	oldLock.Release()
	removeData(oldDir, keep)
	os.Remove(filepath.Join(oldDir, "munshiji.lock"))
	if def, err := config.DefaultDir(); err == nil && oldDir != def {
		os.Remove(oldDir) // only succeeds when empty
	}
}

// copyTo puts a snapshot of the database, the overlay and (for the default backup folder) backups/ into to.
func (h *host) copyTo(ctx context.Context, to, custom string) error {
	if err := sqlite.NewBackupStore(h.app.db).VacuumInto(ctx, filepath.Join(to, "munshiji.db")); err != nil {
		return fmt.Errorf("copy database: %w", err)
	}
	if b, err := os.ReadFile(filepath.Join(h.dir, "overlay.yaml")); err == nil {
		if err := os.WriteFile(filepath.Join(to, "overlay.yaml"), b, 0o600); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if within(custom, h.dir) && custom != "" { // a custom folder inside the old one stays where it is
		return nil
	}
	if !fileExists(filepath.Join(h.dir, "backups")) {
		return nil
	}
	return os.CopyFS(filepath.Join(to, "backups"), os.DirFS(filepath.Join(h.dir, "backups")))
}

// customBackupDir is the household's own backup folder, or "" for the default one.
func (h *host) customBackupDir(ctx context.Context) (string, error) {
	set, err := sqlite.NewBackupStore(h.app.db).BackupSettings(ctx)
	if err != nil || set.Dir == "" {
		return "", err
	}
	return filepath.Clean(set.Dir), nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// removeData deletes what munshiji keeps in a data folder, and nothing else; keep (if set) and
// whatever holds it survive.
func removeData(dir, keep string) {
	for _, n := range dataNames {
		p := filepath.Join(dir, n)
		if keep == "" || !within(keep, p) {
			os.RemoveAll(p)
		}
	}
}
