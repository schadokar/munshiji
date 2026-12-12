package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
