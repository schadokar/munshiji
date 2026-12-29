// Package folderpick opens the OS's own folder dialog on the machine running munshiji (D-138).
package folderpick

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// ErrBusy is returned while another dialog is open; it maps to 409.
var ErrBusy = fmt.Errorf("a folder dialog is already open: %w", models.ErrConflict)

// The prompt and start path are passed as argv, never spliced into the script.
const appleScript = `on run argv
	set p to item 1 of argv
	set d to item 2 of argv
	activate
	if d is "" then
		set f to choose folder with prompt p
	else
		set f to choose folder with prompt p default location (POSIX file d as alias)
	end if
	return POSIX path of f
end run`

// psQuote makes a single-quoted PowerShell string; PowerShell also treats the curly single quotes as quotes.
func psQuote(s string) string {
	for _, q := range []string{"'", "‘", "’", "‚", "‛"} {
		s = strings.ReplaceAll(s, q, q+q)
	}
	return "'" + s + "'"
}

// command builds the dialog command for an OS. start may be "". ok is false when no dialog tool exists.
func command(goos, prompt, start string, lookPath func(string) (string, error)) (name string, args []string, ok bool) {
	switch goos {
	case "darwin":
		if _, err := lookPath("osascript"); err != nil {
			return "", nil, false
		}
		return "osascript", []string{"-e", appleScript, prompt, start}, true
	case "windows":
		script := "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.FolderBrowserDialog; " +
			"$d.Description = " + psQuote(prompt) + "; $d.SelectedPath = " + psQuote(start) + "; " +
			"if ($d.ShowDialog() -eq 'OK') { $d.SelectedPath }"
		return "powershell", []string{"-NoProfile", "-STA", "-Command", script}, true
	case "linux":
		if _, err := lookPath("zenity"); err == nil {
			args = []string{"--file-selection", "--directory", "--title=" + prompt}
			if start != "" {
				args = append(args, "--filename="+strings.TrimSuffix(start, "/")+"/")
			}
			return "zenity", args, true
		}
		if _, err := lookPath("kdialog"); err == nil {
			if start == "" {
				start = "."
			}
			return "kdialog", []string{"--getexistingdirectory", start, "--title", prompt}, true
		}
	}
	return "", nil, false
}

// parse turns the tool's output into a path: trimmed, without a trailing slash (a root keeps its own).
func parse(out []byte) (string, bool) {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "", false
	}
	if t := strings.TrimRight(s, `/\`); t != "" && !strings.HasSuffix(t, ":") {
		s = t
	}
	return s, true
}

type runner func(ctx context.Context, name string, args ...string) ([]byte, error)

func execRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// Picker runs one dialog at a time.
type Picker struct {
	goos    string
	look    func(string) (string, error)
	run     runner
	timeout time.Duration
	busy    atomic.Bool
}

func New() *Picker {
	return &Picker{goos: runtime.GOOS, look: exec.LookPath, run: execRunner, timeout: 5 * time.Minute}
}

func (p *Picker) Available() bool {
	_, _, ok := command(p.goos, "", "", p.look)
	return ok
}

// Pick shows the dialog and returns the chosen folder. ok is false when the user cancelled or the dialog timed out.
func (p *Picker) Pick(ctx context.Context, prompt, start string) (path string, ok bool, err error) {
	if !p.busy.CompareAndSwap(false, true) {
		return "", false, ErrBusy
	}
	defer p.busy.Store(false)
	if fi, err := os.Stat(start); err != nil || !fi.IsDir() { // a missing default location makes osascript fail
		start = ""
	}
	name, args, ok := command(p.goos, prompt, start, p.look)
	if !ok {
		return "", false, errors.New("no folder dialog on this machine")
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	out, err := p.run(ctx, name, args...)
	if ctx.Err() != nil {
		return "", false, nil
	}
	if err != nil {
		var ee *exec.ExitError
		// zenity and kdialog exit 1 on cancel; osascript prints error -128. Any other osascript failure is real.
		if errors.As(err, &ee) && len(bytes.TrimSpace(out)) == 0 && (p.goos != "darwin" || bytes.Contains(ee.Stderr, []byte("-128"))) {
			return "", false, nil
		}
		return "", false, err
	}
	path, ok = parse(out)
	return path, ok, nil
}
