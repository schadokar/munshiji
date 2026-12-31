package sqlite

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/backupdir"
	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/auth"
	"github.com/schadokar/munshiji/internal/usecase/backup"
	"github.com/schadokar/munshiji/internal/usecase/kinds"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/market"
)

type backupEnv struct {
	*ckEnv
	svc    *backup.Service
	auth   *auth.Service
	owner  models.Login
	member models.Login
	market *market.Service // reloaded after a restore, like the running app
	kinds  *kinds.Service
	imp    *fakeImporter
}

func newBackupEnv(t *testing.T) *backupEnv {
	t.Helper()
	c := newCkEnv(t)
	a := auth.New(NewAuthStore(c.db), c.clk, fakePack{}, &fakeImporter{})
	owner, err := a.Setup(context.Background(), "sir", pw)
	if err != nil {
		t.Fatal(err)
	}
	member, err := a.AddLogin(context.Background(), owner.ID, "maya", pw)
	if err != nil {
		t.Fatal(err)
	}
	e := &backupEnv{ckEnv: c, auth: a, owner: owner, member: member, imp: &fakeImporter{}}
	e.market = c.packs // the one the ledger reads, so kind changes show in "+ Account"
	e.kinds = kinds.New(NewKindsStore(c.db), NewAuthStore(c.db), e.market, c.clk)
	e.svc = backup.New(backup.Config{DataDir: c.dir, AppVersion: "v1.2.3"}, NewBackupStore(c.db), NewAuthStore(c.db), backupdir.FS{}, c.clk, e.market, e.imp)
	c.create(t, c.jan())
	c.create(t, c.feb())
	return e
}

// dump renders every row of every table, so two states can be compared exactly.
func (e *backupEnv) dump(t *testing.T) string {
	t.Helper()
	var names []string
	rows, err := e.db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	var out strings.Builder
	for _, n := range names {
		r, err := e.db.Query(`SELECT * FROM ` + n + ` ORDER BY rowid`)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := r.Columns()
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			r.Scan(ptrs...)
			fmt.Fprintf(&out, "%s %v\n", n, vals)
		}
		r.Close()
	}
	return out.String()
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		out[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return out
}

// writeZip builds a zip from entries, for the fault-injection cases.
func writeZip(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, _ := zw.Create(name)
		w.Write(data)
	}
	zw.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e *backupEnv) backupDir() string { return filepath.Join(e.dir, "backups") }

func (e *backupEnv) listDir(t *testing.T) []string {
	t.Helper()
	entries, _ := os.ReadDir(e.backupDir())
	var names []string
	for _, x := range entries {
		names = append(names, x.Name())
	}
	sort.Strings(names)
	return names
}

func TestBackup_T11_01_ZipContents(t *testing.T) {
	e := newBackupEnv(t)
	path, err := e.svc.BackupNow(context.Background(), e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(e.backupDir(), "munshiji-20260101-000000.zip") {
		t.Fatalf("path = %s", path)
	}
	files := readZip(t, path)
	var m backup.Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(files["db.sqlite"])
	if m.AppVersion != "v1.2.3" || m.SchemaVersion != 1 || m.CreatedAt != "2026-01-01T00:00:00Z" || m.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("manifest = %+v", m)
	}
	// T-100.9: only db.sqlite and manifest.json, even with an overlay.yaml in the data folder
	os.WriteFile(filepath.Join(e.dir, "overlay.yaml"), []byte("kinds: []\n"), 0o600)
	e.clk.Advance(time.Second)
	path, _ = e.svc.BackupNow(context.Background(), e.owner.ID)
	if got := readZip(t, path); len(got) != 2 || len(got["db.sqlite"]) == 0 || len(got["manifest.json"]) == 0 {
		t.Fatalf("zip entries = %v", len(got))
	}
	// the download variant writes the same kind of zip to a writer
	var buf bytes.Buffer
	e.clk.Advance(time.Second)
	name, err := e.svc.WriteBackup(context.Background(), e.owner.ID, &buf)
	if err != nil || name != "munshiji-20260101-000002.zip" || buf.Len() == 0 {
		t.Fatalf("download = %q, %d bytes, %v", name, buf.Len(), err)
	}
	if _, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		t.Fatal(err)
	}
}

func TestBackup_T11_02_RestoreGivesIdenticalRows(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	before := e.dump(t)
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	// wipe and change: drop the check-ins, a tag, rename a profile
	for _, q := range []string{`DELETE FROM transactions`, `DELETE FROM checkins`, `UPDATE profiles SET name = 'renamed' WHERE name = 'Maya'`, `UPDATE accounts SET name = 'changed'`, `DELETE FROM categories`} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if e.dump(t) == before {
		t.Fatal("the wipe changed nothing")
	}

	e.clk.Advance(time.Minute)
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	if after := e.dump(t); after != before {
		t.Fatalf("rows differ after restore:\n--- before\n%s\n--- after\n%s", before, after)
	}
	// the restored database is usable and keeps its constraints
	if _, err := e.db.Exec(`INSERT INTO logins (id, username, password_hash, is_owner, created_at, updated_at) VALUES ('x','second','h',1,'t','t')`); err == nil {
		t.Fatal("second owner accepted after restore")
	}
	if _, err := e.svc.BackupNow(ctx, e.owner.ID); err != nil {
		t.Fatalf("backup after restore: %v", err)
	}
}

// T-100.9: a zip from before step 100 carries overlay.yaml; restore succeeds and ignores it.
func TestBackup_T100_09_RestoreIgnoresOverlayEntry(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	path, _ := e.svc.BackupNow(ctx, e.owner.ID)
	files := readZip(t, path)
	files["overlay.yaml"] = []byte("kinds: []\n")
	old := filepath.Join(t.TempDir(), "old.zip")
	writeZip(t, old, files)
	e.clk.Advance(time.Minute)
	if err := e.svc.Restore(ctx, e.owner.ID, old); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "overlay.yaml")); err == nil {
		t.Fatal("restore wrote overlay.yaml")
	}
}

func TestBackup_T11_03_to_04_BadBackupsAreRefusedAndDataIsUntouched(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	good, _ := e.svc.BackupNow(ctx, e.owner.ID)
	files := readZip(t, good)
	before := e.dump(t)
	dir := t.TempDir()

	manifest := func(edit func(*backup.Manifest)) []byte {
		var m backup.Manifest
		json.Unmarshal(files["manifest.json"], &m)
		edit(&m)
		b, _ := json.Marshal(m)
		return b
	}
	withManifest := func(b []byte) map[string][]byte {
		return map[string][]byte{"db.sqlite": files["db.sqlite"], "manifest.json": b}
	}
	garbageDB := []byte("this is not a database")
	garbageSum := sha256.Sum256(garbageDB)

	cases := map[string]func(path string){
		"corrupt zip":  func(p string) { os.WriteFile(p, []byte("PK garbage, not a zip"), 0o600) },
		"missing file": func(p string) { os.Remove(p) },
		"no manifest":  func(p string) { writeZip(t, p, map[string][]byte{"db.sqlite": files["db.sqlite"]}) },
		"no database":  func(p string) { writeZip(t, p, map[string][]byte{"manifest.json": files["manifest.json"]}) },
		"bad manifest": func(p string) { writeZip(t, p, withManifest([]byte("{not json"))) },
		"wrong sha": func(p string) {
			writeZip(t, p, withManifest(manifest(func(m *backup.Manifest) { m.SHA256 = strings.Repeat("0", 64) })))
		},
		"newer schema": func(p string) {
			writeZip(t, p, withManifest(manifest(func(m *backup.Manifest) { m.SchemaVersion = 99 })))
		},
		"manifest schema differs from the database": func(p string) {
			writeZip(t, p, withManifest(manifest(func(m *backup.Manifest) { m.SchemaVersion = 0 })))
		},
		"not an sqlite file": func(p string) {
			writeZip(t, p, map[string][]byte{"db.sqlite": garbageDB, "manifest.json": manifest(func(m *backup.Manifest) { m.SHA256 = hex.EncodeToString(garbageSum[:]) })})
		},
	}
	for name, build := range cases {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".zip")
		build(path)
		err := e.svc.Restore(ctx, e.owner.ID, path)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if name != "missing file" && !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if e.dump(t) != before {
		t.Fatal("a refused restore changed the data")
	}
	for _, n := range e.listDir(t) {
		if strings.Contains(n, "pre-restore") {
			t.Fatalf("a refused restore still took a safety snapshot: %s", n)
		}
	}
}

func TestBackup_T11_05_SafetySnapshot(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	path, _ := e.svc.BackupNow(ctx, e.owner.ID)
	e.db.Exec(`DELETE FROM checkins`) // the state the snapshot must capture
	e.clk.Advance(time.Hour)
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(e.backupDir(), "munshiji-pre-restore-20260101-010000.zip")
	files := readZip(t, snap) // exists and is a real backup of the state before the restore
	if len(files["db.sqlite"]) == 0 || len(files["manifest.json"]) == 0 {
		t.Fatalf("snapshot entries = %v", len(files))
	}
}

func TestBackup_FaultsLeaveCurrentDataIntact(t *testing.T) {
	boom := errors.New("simulated crash")
	for _, stage := range []string{backup.StageAfterSnapshot, backup.StageBeforeCommit} {
		e := newBackupEnv(t)
		ctx := context.Background()
		path, _ := e.svc.BackupNow(ctx, e.owner.ID)
		e.db.Exec(`UPDATE accounts SET name = 'edited since the backup'`)
		before := e.dump(t)

		e.clk.Advance(time.Minute)
		e.svc.Fault = func(s string) error {
			if s == stage {
				return boom
			}
			return nil
		}
		if err := e.svc.Restore(ctx, e.owner.ID, path); !errors.Is(err, boom) {
			t.Fatalf("%s: err = %v", stage, err)
		}
		if e.dump(t) != before {
			t.Fatalf("%s: current data changed", stage)
		}
		var found bool
		for _, n := range e.listDir(t) {
			found = found || strings.Contains(n, "pre-restore")
		}
		if !found {
			t.Fatalf("%s: no safety snapshot", stage)
		}
		// and the same restore works once the fault is gone
		e.svc.Fault = nil
		if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
			t.Fatalf("%s: retry: %v", stage, err)
		}
	}
}

func TestBackup_T11_06_Scheduler(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	e.db.Exec(`UPDATE household SET backup_keep = 3`)
	dir := e.backupDir()
	os.MkdirAll(dir, 0o700)
	at := func(ago time.Duration) string {
		return "munshiji-" + e.clk.Now().Add(-ago).Format("20060102-150405") + ".zip"
	}
	for _, ago := range []time.Duration{40 * time.Hour, 30 * time.Hour, 23 * time.Hour} {
		os.WriteFile(filepath.Join(dir, at(ago)), []byte("old"), 0o600)
	}
	// files the retention must never touch
	os.WriteFile(filepath.Join(dir, "notes.txt"), nil, 0o600)
	os.WriteFile(filepath.Join(dir, "munshiji-pre-restore-20200101-000000.zip"), nil, 0o600)
	oldest := at(40 * time.Hour)

	made, err := e.svc.RunDue(ctx)
	if err != nil || made {
		t.Fatalf("23 h old: made=%v err=%v", made, err)
	}
	e.clk.Advance(2 * time.Hour) // the newest backup is now 25 h old
	made, err = e.svc.RunDue(ctx)
	if err != nil || !made {
		t.Fatalf("25 h old: made=%v err=%v", made, err)
	}
	var backups int
	var hasOldest bool
	for _, n := range e.listDir(t) {
		if strings.HasPrefix(n, "munshiji-2") {
			backups++
		}
		hasOldest = hasOldest || n == oldest
	}
	if backups != 3 || hasOldest {
		t.Fatalf("after retention: %v", e.listDir(t))
	}
	for _, keep := range []string{"notes.txt", "munshiji-pre-restore-20200101-000000.zip"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Errorf("%s was deleted", keep)
		}
	}
	if made, _ := e.svc.RunDue(ctx); made { // a second check straight away does nothing
		t.Fatal("made a second backup immediately")
	}
}

func TestBackup_SchedulerNeedsASetUpHousehold(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dir := t.TempDir()
	svc := backup.New(backup.Config{DataDir: dir}, NewBackupStore(db), NewAuthStore(db), backupdir.FS{}, clock.NewFake(time.Now()), nil, nil)
	if made, err := svc.RunDue(context.Background()); made || err != nil {
		t.Fatalf("before setup: made=%v err=%v", made, err)
	}
}

func TestBackup_T11_07_OnlyTheOwner(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	path, _ := e.svc.BackupNow(ctx, e.owner.ID)
	before := e.dump(t)
	if _, err := e.svc.BackupNow(ctx, e.member.ID); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("member backup: %v", err)
	}
	if _, err := e.svc.WriteBackup(ctx, e.member.ID, io.Discard); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("member download: %v", err)
	}
	if err := e.svc.Restore(ctx, e.member.ID, path); !errors.Is(err, models.ErrForbidden) {
		t.Fatalf("member restore: %v", err)
	}
	if _, err := e.svc.BackupNow(ctx, "nobody"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown actor: %v", err)
	}
	if e.dump(t) != before {
		t.Fatal("refused calls changed data")
	}
}

// T-100.10: a backup with a user kind round-trips, and the market service is reloaded after the restore.
func TestBackup_RestoreReloadsPackAndCatalogue(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	if _, err := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Crypto wallet", Nature: "asset", Class: "investment"}); err != nil {
		t.Fatal(err)
	}
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.kinds.Add(ctx, e.owner.ID, models.Kind{Label: "Bullion", Nature: "asset", Class: "investment"}); err != nil {
		t.Fatal(err)
	}
	userLabels := func() []string {
		var out []string
		for _, k := range e.market.Pack().Kinds {
			if k.Source == "user" {
				out = append(out, k.Label)
			}
		}
		return out
	}
	if len(userLabels()) != 2 {
		t.Fatalf("setup: %v", userLabels())
	}

	e.clk.Advance(time.Minute)
	before := e.imp.calls
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	if got := userLabels(); len(got) != 1 || got[0] != "Crypto wallet" {
		t.Fatalf("user kinds right after restore = %v", got)
	}
	if e.imp.calls != before+1 {
		t.Fatalf("catalogue import calls = %d, want %d", e.imp.calls, before+1)
	}
}

// T-100.10: a backup from before step 100 has no kinds table; restore works and Load re-seeds the pack kinds.
func TestBackup_T100_10_RestoreWithoutKindsTable(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	path, _ := e.svc.BackupNow(ctx, e.owner.ID)
	// rebuild the zip around a database copy without the kinds table
	files := readZip(t, path)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "db.sqlite")
	os.WriteFile(dbPath, files["db.sqlite"], 0o600)
	old, err := sql.Open("sqlite", dbPath) // not Open: that would add the table back
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`DROP TABLE kinds`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	raw, _ := os.ReadFile(dbPath)
	sum := sha256.Sum256(raw)
	var m backup.Manifest
	json.Unmarshal(files["manifest.json"], &m)
	m.SHA256 = hex.EncodeToString(sum[:])
	files["db.sqlite"], files["manifest.json"] = raw, nil
	files["manifest.json"], _ = json.Marshal(m)
	zp := filepath.Join(dir, "old.zip")
	writeZip(t, zp, files)

	e.clk.Advance(time.Minute)
	if err := e.svc.Restore(ctx, e.owner.ID, zp); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if n := len(e.market.Pack().Kinds); n != 36 {
		t.Fatalf("kinds after restore = %d, want the 36 pack kinds", n)
	}
	if _, err := e.market.Kind("savings"); err != nil {
		t.Fatal(err)
	}
}

func TestBackup_T19_05_StartRemovesStaleParts(t *testing.T) {
	e := newBackupEnv(t)
	os.MkdirAll(e.backupDir(), 0o700)
	for _, n := range []string{"a.zip.part", "b.zip.part", "a.zip", "notes.txt"} {
		os.WriteFile(filepath.Join(e.backupDir(), n), nil, 0o600)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.svc.Start(ctx, nil)
	// Start also makes a first backup; once it exists the parts step has long finished.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !slices.Contains(e.listDir(t), "munshiji-20260101-000000.zip") {
		time.Sleep(20 * time.Millisecond)
	}
	got := e.listDir(t)
	if len(got) != 3 || got[0] != "a.zip" || got[1] != "munshiji-20260101-000000.zip" || got[2] != "notes.txt" {
		t.Fatalf("dir = %v", got)
	}
}

func TestBackup_T22_07_RestoreKeepsInvestedAndLimit(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	if err := e.led.EditAccount(ctx, e.acc["card"], ledger.EditAccountInput{Name: "card", CreditLimit: rupees(500000)}); err != nil {
		t.Fatal(err)
	}
	mar := e.mar(false)
	mar.Balances[4].Invested = p64(rupees(40000)) // ppfas
	e.create(t, mar)
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`UPDATE accounts SET credit_limit = NULL`, `UPDATE checkin_balances SET invested = NULL`} {
		if _, err := e.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	e.clk.Advance(time.Minute)
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	var limit, invested int64
	e.db.QueryRow(`SELECT credit_limit FROM accounts WHERE id = ?`, string(e.acc["card"])).Scan(&limit)
	e.db.QueryRow(`SELECT invested FROM checkin_balances WHERE invested IS NOT NULL`).Scan(&invested)
	if limit != rupees(500000) || invested != rupees(40000) {
		t.Errorf("after restore: limit %d, invested %d", limit, invested)
	}
}

// runBackups makes n automatic backups 25 h apart and returns how many backup files remain.
func runBackups(t *testing.T, e *backupEnv, n int) int {
	t.Helper()
	for i := 0; i < n; i++ {
		e.clk.Advance(25 * time.Hour)
		if made, err := e.svc.RunDue(context.Background()); err != nil || !made {
			t.Fatalf("backup %d: made=%v err=%v", i+1, made, err)
		}
	}
	var backups int
	for _, name := range e.listDir(t) {
		if strings.HasPrefix(name, "munshiji-2") {
			backups++
		}
	}
	return backups
}

// T-60.2: a new household keeps the newest 3.
func TestBackup_T60_02_DefaultKeepsThree(t *testing.T) {
	e := newBackupEnv(t)
	if got := runBackups(t, e, 5); got != 3 {
		t.Errorf("backups kept = %d, want 3", got)
	}
}

// T-60.3: a stored keep of 7 is not lowered to the new default.
func TestBackup_T60_03_StoredKeepStays(t *testing.T) {
	e := newBackupEnv(t)
	e.db.Exec(`UPDATE household SET backup_keep = 7`)
	if got := runBackups(t, e, 5); got != 5 {
		t.Errorf("backups kept = %d, want 5", got)
	}
}
