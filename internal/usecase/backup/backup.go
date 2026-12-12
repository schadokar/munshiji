// Package backup makes, schedules and restores backups (D-018, D-020, C-3).
//
// A backup is one zip: db.sqlite (a VACUUM INTO snapshot), overlay.yaml if present, and
// manifest.json. Restore replaces all rows of the live database inside one transaction, so a
// failure at any point leaves the current data as it was. Sessions come from the restored
// data: anyone signed in at the moment of the restore may have to sign in again.
package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

const (
	dbEntry       = "db.sqlite"
	overlayEntry  = "overlay.yaml"
	manifestEntry = "manifest.json"
	nameLayout    = "20060102-150405"

	maxAge        = 24 * time.Hour // C-3: a backup is due when the newest is older than this
	checkInterval = time.Hour
	defaultKeep   = 7

	// Fault-injection stages (see Service.Fault).
	StageAfterSnapshot = "after-snapshot"
	StageBeforeCommit  = "before-commit"
)

type Manifest struct {
	AppVersion       string `json:"app_version"`
	SchemaVersion    int    `json:"schema_version"`
	CatalogueVersion string `json:"catalogue_version"`
	CreatedAt        string `json:"created_at"`
	SHA256           string `json:"sha256"` // of db.sqlite
}

// Settings come from the household row; Found is false before setup.
type Settings struct {
	Dir   string // "" = <data dir>/backups
	Keep  int
	Found bool
}

type Database interface {
	VacuumInto(ctx context.Context, path string) error
	SchemaVersion(ctx context.Context) (int, error)
	CatalogueVersion(ctx context.Context) (string, error)
	BackupSettings(ctx context.Context) (Settings, error)
	SetBackupSettings(ctx context.Context, dir string, keep int, now time.Time) error
	// Inspect opens a database file read-only, runs the integrity check and returns its schema version.
	Inspect(ctx context.Context, path string) (schemaVersion int, err error)
	// ReplaceFrom replaces every row of the live database with the file's, in one transaction.
	// beforeCommit may fail to abort (used by fault-injection tests).
	ReplaceFrom(ctx context.Context, path string, beforeCommit func() error) error
}

type Files interface {
	Write(dir, name string, fill func(io.Writer) error) (string, error)
	List(dir string) ([]string, error)    // backup names only, oldest first (what retention counts)
	ListAll(dir string) ([]string, error) // backups and pre-restore snapshots, for display
	Remove(dir, name string) error
	RemoveParts(dir string) error // deletes leftover *.part files
}

type Logins interface {
	LoginByID(ctx context.Context, id models.ID) (models.Login, error)
}

// PackReloader reloads the market pack so a restored overlay.yaml takes effect (market.Service).
type PackReloader interface {
	Load(ctx context.Context) error
}

// CatalogueImporter brings the catalogue up to the embedded version; a no-op when versions match.
type CatalogueImporter interface {
	Import(ctx context.Context) error
}

type Config struct {
	DataDir    string
	AppVersion string
}

type Service struct {
	cfg    Config
	db     Database
	files  Files
	logins Logins
	clock  models.Clock
	pack   PackReloader      // may be nil
	cat    CatalogueImporter // may be nil

	// Fault, if set, is called at StageAfterSnapshot and StageBeforeCommit of a restore;
	// an error aborts it. For tests.
	Fault func(stage string) error
}

func New(cfg Config, db Database, logins Logins, files Files, clock models.Clock, pack PackReloader, cat CatalogueImporter) *Service {
	return &Service{cfg: cfg, db: db, logins: logins, files: files, clock: clock, pack: pack, cat: cat}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

func (s *Service) requireOwner(ctx context.Context, actor models.ID) error {
	l, err := s.logins.LoginByID(ctx, actor)
	if err != nil {
		return err
	}
	if !l.IsOwner {
		return fmt.Errorf("only the owner can back up or restore: %w", models.ErrForbidden)
	}
	return nil
}

func (s *Service) dir(set Settings) string {
	if set.Dir != "" {
		return set.Dir
	}
	return filepath.Join(s.cfg.DataDir, "backups")
}

func (s *Service) overlayPath() string { return filepath.Join(s.cfg.DataDir, overlayEntry) }

func (s *Service) stamp() string { return s.clock.Now().UTC().Format(nameLayout) }

// writeZip snapshots the database and writes the zip to w.
func (s *Service) writeZip(ctx context.Context, w io.Writer) error {
	tmp, err := os.MkdirTemp(s.cfg.DataDir, ".backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, dbEntry)
	if err := s.db.VacuumInto(ctx, snap); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	sum, err := fileSHA(snap)
	if err != nil {
		return err
	}
	schema, err := s.db.SchemaVersion(ctx)
	if err != nil {
		return err
	}
	cat, err := s.db.CatalogueVersion(ctx)
	if err != nil {
		return err
	}
	manifest, _ := json.MarshalIndent(Manifest{AppVersion: s.cfg.AppVersion, SchemaVersion: schema, CatalogueVersion: cat,
		CreatedAt: s.clock.Now().UTC().Format(time.RFC3339), SHA256: sum}, "", "  ")

	zw := zip.NewWriter(w)
	if err := addFile(zw, dbEntry, snap); err != nil {
		return err
	}
	if err := addFile(zw, overlayEntry, s.overlayPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	mw, err := zw.Create(manifestEntry)
	if err != nil {
		return err
	}
	if _, err := mw.Write(manifest); err != nil {
		return err
	}
	return zw.Close()
}

func addFile(zw *zip.Writer, name, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

func fileSHA(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// snapshot writes a backup named prefix+timestamp into the backup folder (atomically) and returns its path.
func (s *Service) snapshot(ctx context.Context, prefix string, set Settings) (string, error) {
	return s.files.Write(s.dir(set), prefix+s.stamp()+".zip", func(w io.Writer) error { return s.writeZip(ctx, w) })
}

// BackupNow (owner only) writes a backup to the backup folder, then applies retention.
func (s *Service) BackupNow(ctx context.Context, actor models.ID) (string, error) {
	if err := s.requireOwner(ctx, actor); err != nil {
		return "", err
	}
	return s.backupAndPrune(ctx)
}

func (s *Service) backupAndPrune(ctx context.Context) (string, error) {
	set, err := s.db.BackupSettings(ctx)
	if err != nil {
		return "", err
	}
	path, err := s.snapshot(ctx, "munshiji-", set)
	if err != nil {
		return "", err
	}
	return path, s.prune(set) // only after the new backup exists
}

// prune keeps the newest `keep` scheduled/manual backups. Other files are never touched.
func (s *Service) prune(set Settings) error {
	keep := set.Keep
	if keep <= 0 {
		keep = defaultKeep
	}
	names, err := s.files.List(s.dir(set))
	if err != nil {
		return err
	}
	for len(names) > keep {
		if err := s.files.Remove(s.dir(set), names[0]); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// WriteBackup (owner only) streams a backup zip to w for a download. Nothing is stored or pruned.
func (s *Service) WriteBackup(ctx context.Context, actor models.ID, w io.Writer) (name string, err error) {
	if err := s.requireOwner(ctx, actor); err != nil {
		return "", err
	}
	return "munshiji-" + s.stamp() + ".zip", s.writeZip(ctx, w)
}

// RunDue makes a backup if the newest one is older than 24 hours (or there is none). It does
// nothing before setup. It reports whether it made one.
func (s *Service) RunDue(ctx context.Context) (bool, error) {
	set, err := s.db.BackupSettings(ctx)
	if err != nil || !set.Found {
		return false, err
	}
	names, err := s.files.List(s.dir(set))
	if err != nil {
		return false, err
	}
	if len(names) > 0 {
		newest := names[len(names)-1]
		t, err := time.Parse(nameLayout, strings.TrimSuffix(strings.TrimPrefix(newest, "munshiji-"), ".zip"))
		if err == nil && s.clock.Now().Sub(t) < maxAge {
			return false, nil
		}
	}
	_, err = s.backupAndPrune(ctx)
	return err == nil, err
}

// Start runs RunDue once now and then every hour until ctx ends. A laptop is often off at a
// fixed hour, so it asks "is the last backup old?" instead of firing at a set time (C-3).
func (s *Service) Start(ctx context.Context, logf func(msg string, err error)) {
	go func() {
		// The data-dir lock means no other writer, so any .part file is a leftover (D-060).
		if set, err := s.db.BackupSettings(ctx); err == nil && set.Found {
			if err := s.files.RemoveParts(s.dir(set)); err != nil && logf != nil {
				logf("could not remove stale backup parts", err)
			}
		}
		t := time.NewTicker(checkInterval)
		defer t.Stop()
		for {
			if _, err := s.RunDue(ctx); err != nil && logf != nil {
				logf("scheduled backup failed", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// ---- restore ----

// validated is a backup unpacked and checked, ready to restore.
type validated struct {
	dbFile  string // extracted database
	overlay []byte // nil = the backup had none
}

// open unpacks and checks a backup zip into tmp: manifest, checksum, schema version, SQLite integrity.
func (s *Service) open(ctx context.Context, zipPath, tmp string) (validated, error) {
	var v validated
	zr, err := zip.OpenReader(zipPath)
	if errors.Is(err, os.ErrNotExist) {
		return v, err
	} else if err != nil {
		return v, invalid("not a valid backup zip (%v)", err)
	}
	defer zr.Close()
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	mf, ok := entries[manifestEntry]
	if !ok {
		return v, invalid("backup has no %s", manifestEntry)
	}
	dbf, ok := entries[dbEntry]
	if !ok {
		return v, invalid("backup has no %s", dbEntry)
	}
	var m Manifest
	if err := readJSON(mf, &m); err != nil {
		return v, invalid("unreadable manifest (%v)", err)
	}

	v.dbFile = filepath.Join(tmp, dbEntry)
	sum, err := extract(dbf, v.dbFile)
	if err != nil {
		return v, invalid("unreadable database in backup (%v)", err)
	}
	if sum != m.SHA256 {
		return v, invalid("backup is damaged: checksum does not match")
	}
	cur, err := s.db.SchemaVersion(ctx)
	if err != nil {
		return v, err
	}
	if m.SchemaVersion > cur {
		return v, invalid("backup is from a newer version (schema %d, this app is %d)", m.SchemaVersion, cur)
	}
	got, err := s.db.Inspect(ctx, v.dbFile)
	if err != nil {
		return v, invalid("backup database is not usable (%v)", err)
	}
	if got != m.SchemaVersion {
		return v, invalid("manifest says schema %d but the database is schema %d", m.SchemaVersion, got)
	}
	if of, ok := entries[overlayEntry]; ok {
		rc, err := of.Open()
		if err != nil {
			return v, invalid("unreadable overlay (%v)", err)
		}
		defer rc.Close()
		if v.overlay, err = io.ReadAll(rc); err != nil {
			return v, invalid("unreadable overlay (%v)", err)
		}
	}
	return v, nil
}

func readJSON(f *zip.File, v any) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return json.NewDecoder(rc).Decode(v)
}

// extract copies a zip entry to path and returns its sha256.
func extract(f *zip.File, path string) (string, error) {
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(out, h), rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return hex.EncodeToString(h.Sum(nil)), err
}

func (s *Service) fault(stage string) error {
	if s.Fault == nil {
		return nil
	}
	return s.Fault(stage)
}

// Restore (owner only) replaces all data with the backup's. Order: validate the zip, take a
// "pre-restore" safety snapshot (excluded from retention), replace the database rows in one
// transaction, then swap overlay.yaml. Anything that fails before the commit leaves the current
// data as it was. Restoring a backup from an older schema needs the migration step that arrives
// with the first schema migration.
func (s *Service) Restore(ctx context.Context, actor models.ID, zipPath string) error {
	if err := s.requireOwner(ctx, actor); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.cfg.DataDir, ".restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	v, err := s.open(ctx, zipPath, tmp)
	if err != nil {
		return err
	}

	set, err := s.db.BackupSettings(ctx)
	if err != nil {
		return err
	}
	if _, err := s.snapshot(ctx, "munshiji-pre-restore-", set); err != nil {
		return fmt.Errorf("safety snapshot: %w", err)
	}
	if err := s.fault(StageAfterSnapshot); err != nil {
		return err
	}
	if err := s.db.ReplaceFrom(ctx, v.dbFile, func() error { return s.fault(StageBeforeCommit) }); err != nil {
		return err
	}
	if err := s.swapOverlay(v.overlay); err != nil {
		return err
	}
	// The data is restored; bring the running app in line with it.
	if s.pack != nil {
		if err := s.pack.Load(ctx); err != nil {
			return fmt.Errorf("restore done, but reloading the market pack failed: %w", err)
		}
	}
	if s.cat != nil {
		if err := s.cat.Import(ctx); err != nil {
			return fmt.Errorf("restore done, but the catalogue import failed: %w", err)
		}
	}
	return nil
}

// swapOverlay installs the backup's overlay (temp file + rename) or removes the current one if the backup had none.
func (s *Service) swapOverlay(data []byte) error {
	if data == nil {
		if err := os.Remove(s.overlayPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	tmp := s.overlayPath() + ".part"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.overlayPath())
}

// Item is a backup file in the backup folder.
type Item struct {
	Name     string
	At       time.Time // from the UTC timestamp in the name
	Snapshot bool      // a pre-restore safety snapshot: listed, never pruned
}

const snapshotPrefix = "munshiji-pre-restore-"

// Recent lists the backups and pre-restore snapshots in the folder, newest first.
func (s *Service) Recent(ctx context.Context) ([]Item, error) {
	set, err := s.db.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.files.ListAll(s.dir(set))
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(names))
	for _, n := range names {
		it := Item{Name: n, Snapshot: strings.HasPrefix(n, snapshotPrefix)}
		stamp := strings.TrimPrefix(n, "munshiji-")
		if it.Snapshot {
			stamp = strings.TrimPrefix(n, snapshotPrefix)
		}
		it.At, _ = time.Parse(nameLayout, strings.TrimSuffix(stamp, ".zip"))
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].At.After(items[j].At) })
	return items, nil
}

// Settings returns the backup folder (the default if none is set) and how many backups are kept.
func (s *Service) Settings(ctx context.Context) (dir string, keep int, err error) {
	set, err := s.db.BackupSettings(ctx)
	if set.Keep <= 0 {
		set.Keep = defaultKeep
	}
	return s.dir(set), set.Keep, err
}

// SaveSettings (owner only) sets the backup folder and the number kept, then prunes to the new number.
func (s *Service) SaveSettings(ctx context.Context, actor models.ID, dir string, keep int) error {
	if err := s.requireOwner(ctx, actor); err != nil {
		return err
	}
	if dir = strings.TrimSpace(dir); dir == "" || keep < 1 || keep > 365 {
		return invalid("choose a folder and keep between 1 and 365 backups")
	}
	if err := s.db.SetBackupSettings(ctx, dir, keep, s.clock.Now()); err != nil {
		return err
	}
	set, err := s.db.BackupSettings(ctx)
	if err != nil {
		return err
	}
	return s.prune(set)
}
