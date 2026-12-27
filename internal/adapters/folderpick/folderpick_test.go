package folderpick

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func has(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, h := range names {
			if h == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

// T-89.1
func TestCommand(t *testing.T) {
	name, args, ok := command("darwin", "Pick", "/Users/x/data", has("osascript"))
	if !ok || name != "osascript" || !strings.Contains(args[1], "choose folder") || !strings.Contains(args[1], "default location") || !strings.Contains(args[1], "activate") || strings.Contains(args[1], "frontmost") || strings.Contains(args[1], "tell application") || args[2] != "Pick" || args[3] != "/Users/x/data" {
		t.Errorf("darwin: %s %q", name, args)
	}
	if _, _, ok = command("darwin", "Pick", "/Users/x/data", has()); ok {
		t.Error("darwin without osascript should be unavailable")
	}
	name, args, ok = command("windows", "Pick", `C:\data`, has())
	if !ok || name != "powershell" || args[0] != "-NoProfile" || args[1] != "-STA" || !strings.Contains(args[3], "FolderBrowserDialog") || !strings.Contains(args[3], `'C:\data'`) {
		t.Errorf("windows: %s %q", name, args)
	}
	if name, _, ok = command("linux", "Pick", "/home/x", has("zenity", "kdialog")); !ok || name != "zenity" {
		t.Errorf("linux both: %s", name)
	}
	if name, _, ok = command("linux", "Pick", "/home/x", has("kdialog")); !ok || name != "kdialog" {
		t.Errorf("linux kdialog: %s", name)
	}
	if _, _, ok = command("linux", "Pick", "/home/x", has()); ok {
		t.Error("linux with no tool should be unavailable")
	}
}

func TestPowerShellQuoting(t *testing.T) {
	_, args, _ := command("windows", "x", `C:\it's ‘a’ $(calc)`, has())
	if !strings.Contains(args[3], `'C:\it''s ‘‘a’’ $(calc)'`) {
		t.Errorf("not quoted: %s", args[3])
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"/Users/x/data/\n": "/Users/x/data", "/\n": "/", `C:\`: `C:\`, `C:\d\`: `C:\d`} {
		if got, ok := parse([]byte(in)); !ok || got != want {
			t.Errorf("parse(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := parse([]byte("\n")); ok {
		t.Error("empty output is a cancel")
	}
}

func picker(run runner) *Picker {
	return &Picker{goos: "darwin", look: has("osascript"), run: run, timeout: time.Second}
}

func TestPick(t *testing.T) {
	ctx := context.Background()
	p := picker(func(context.Context, string, ...string) ([]byte, error) { return []byte("/Users/x/data/\n"), nil })
	if got, ok, err := p.Pick(ctx, "Pick", ""); err != nil || !ok || got != "/Users/x/data" {
		t.Errorf("pick: %q %v %v", got, ok, err)
	}
	cancel := picker(func(context.Context, string, ...string) ([]byte, error) {
		return nil, &exec.ExitError{Stderr: []byte("execution error: User canceled. (-128)")}
	})
	if _, ok, err := cancel.Pick(ctx, "Pick", ""); ok || err != nil {
		t.Errorf("-128 should be a plain cancel: %v %v", ok, err)
	}
	broken := picker(func(context.Context, string, ...string) ([]byte, error) {
		return nil, &exec.ExitError{Stderr: []byte("no window server")}
	})
	if _, _, err := broken.Pick(ctx, "Pick", ""); err == nil {
		t.Error("other osascript failures are errors")
	}
}

// T-89.2
func TestBusyAndTimeout(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{})
	p := picker(func(context.Context, string, ...string) ([]byte, error) {
		close(started)
		<-release
		return []byte("/a"), nil
	})
	done := make(chan struct{})
	go func() { p.Pick(context.Background(), "x", ""); close(done) }()
	<-started
	if _, _, err := p.Pick(context.Background(), "x", ""); !errors.Is(err, ErrBusy) {
		t.Errorf("second pick: %v", err)
	}
	close(release)
	<-done

	slow := picker(func(ctx context.Context, _ string, _ ...string) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() })
	slow.timeout = 20 * time.Millisecond
	if _, ok, err := slow.Pick(context.Background(), "x", ""); ok || err != nil {
		t.Errorf("timeout should be a cancel: %v %v", ok, err)
	}
}
