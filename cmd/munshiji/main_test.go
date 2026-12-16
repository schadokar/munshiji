package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/datalock"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
)

func init() { openBrowser = func(string) error { return nil } } // tests never open a real browser

func TestServe_T0_01_Healthz(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("MUNSHIJI_ADDR", addr)
	t.Setenv("MUNSHIJI_DATA_DIR", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, os.Stdin, os.Stdout) }()

	var resp *http.Response
	for i := 0; i < 50; i++ {
		if resp, err = http.Get("http://" + addr + "/healthz"); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestVersion_T0_05_Ldflags(t *testing.T) {
	dir := t.TempDir()
	build := func(name string, extra ...string) string {
		bin := filepath.Join(dir, name)
		args := append([]string{"build", "-o", bin}, extra...)
		args = append(args, ".")
		if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		out, err := exec.Command(bin, "version").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got := build("dev"); !strings.HasPrefix(got, "dev") {
		t.Fatalf("unset: %q", got)
	}
	got := build("tagged", "-ldflags", "-X github.com/schadokar/munshiji/internal/version.Version=v1.2.3")
	if !strings.HasPrefix(got, "v1.2.3") {
		t.Fatalf("tagged: %q", got)
	}
}

func TestServe_T19_03_LockHeld(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MUNSHIJI_DATA_DIR", dir)
	t.Setenv("MUNSHIJI_ADDR", "127.0.0.1:0")
	l, err := datalock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	err = run(context.Background(), []string{"serve"}, os.Stdin, os.Stdout)
	if err == nil || !strings.Contains(err.Error(), "another munshiji is already using "+dir) {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "munshiji.db")); statErr == nil {
		t.Fatal("opened the database despite the lock")
	}
}

func TestServe_T19_04_CorruptDBRefusesToStart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MUNSHIJI_DATA_DIR", dir)
	t.Setenv("MUNSHIJI_ADDR", "127.0.0.1:0")
	path := filepath.Join(dir, "munshiji.db")
	db, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE junk (id INTEGER PRIMARY KEY, v TEXT)`)
	for i := 0; i < 2000; i++ {
		db.Exec(`INSERT INTO junk (v) VALUES (?)`, strings.Repeat("x", 200))
	}
	db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	db.Close()
	f, _ := os.OpenFile(path, os.O_RDWR, 0)
	st, _ := f.Stat()
	f.WriteAt([]byte(strings.Repeat("\xff", 8192)), st.Size()/2)
	f.Close()
	os.MkdirAll(filepath.Join(dir, "backups"), 0o700)
	for _, n := range []string{"munshiji-20260101-090000.zip", "munshiji-20260102-090000.zip"} {
		os.WriteFile(filepath.Join(dir, "backups", n), nil, 0o600)
	}

	err = run(context.Background(), []string{"serve"}, os.Stdin, os.Stdout)
	if err == nil {
		t.Fatal("served a corrupt database")
	}
	for _, want := range []string{"munshiji-20260102-090000.zip", "munshiji.db", "db.sqlite"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message lacks %q: %v", want, err)
		}
	}
}

// T-48.1: no arguments serves; unknown commands still error with usage.
func TestRun_T48_1_NoArgsServes(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("MUNSHIJI_ADDR", addr)
	t.Setenv("MUNSHIJI_DATA_DIR", t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, nil, os.Stdin, os.Stdout) }()
	var resp *http.Response
	for i := 0; i < 50; i++ {
		if resp, err = http.Get("http://" + addr + "/healthz"); err == nil {
			resp.Body.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	err = run(context.Background(), []string{"foo"}, os.Stdin, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "usage: munshiji") {
		t.Fatalf("unknown command: %v", err)
	}
}
