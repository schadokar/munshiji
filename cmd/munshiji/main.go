package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/backupdir"
	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/adapters/csvexport"
	"github.com/schadokar/munshiji/internal/adapters/datalock"
	"github.com/schadokar/munshiji/internal/adapters/folderpick"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/config"
	handlers "github.com/schadokar/munshiji/internal/handlers/http"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
	"github.com/schadokar/munshiji/internal/usecase/auth"
	"github.com/schadokar/munshiji/internal/usecase/backup"
	cat "github.com/schadokar/munshiji/internal/usecase/catalogue"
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
	"github.com/schadokar/munshiji/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		slog.Error("munshiji", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 { // double-click or plain "munshiji"
		return serve(ctx, false)
	}
	switch args[0] {
	case "version":
		_, err := fmt.Fprintln(out, version.Info())
		return err
	case "serve":
		return serve(ctx, false)
	case "demo":
		return serve(ctx, true)
	case "reset-password":
		if len(args) != 2 {
			return errors.New("usage: munshiji reset-password <login>")
		}
		return resetPassword(ctx, args[1], in, out)
	}
	return fmt.Errorf("unknown command %q\nusage: munshiji [serve] | demo | version | reset-password <login>", args[0])
}

// app is the wired-up core: DB, market pack, catalogue and auth.
type app struct {
	db     *sql.DB
	auth   *auth.Service
	cat    *cat.Service
	backup *backup.Service
	web    handlers.Deps
}

func newApp(ctx context.Context, cfg config.Config) (*app, error) {
	db, err := sqlite.Open(filepath.Join(cfg.DataDir, "munshiji.db"))
	if err != nil {
		return nil, err
	}
	clk := clock.System{}
	kindStore := sqlite.NewKindsStore(db)
	packs := market.New(packyaml.Source{}, kindStore, clk)
	if err := packs.Load(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := sqlite.NewTagStore(db).EnsureTags(ctx, packs.Pack().Tags, clk.Now()); err != nil { // D-071 backfill
		db.Close()
		return nil, err
	}
	c := cat.New(catalogue.Embedded{}, sqlite.NewCatalogueStore(db), clk)
	bk := backup.New(backup.Config{DataDir: cfg.DataDir, AppVersion: version.Version}, sqlite.NewBackupStore(db), sqlite.NewAuthStore(db), backupdir.FS{}, clk, packs, c)
	authSvc := auth.New(sqlite.NewAuthStore(db), clk, packs, c)

	profiles, tags, ledgerStore := sqlite.NewProfileStore(db), sqlite.NewTagStore(db), sqlite.NewLedgerStore(db)
	hh := household.New(profiles, tags, clk)
	ck := checkin.New(sqlite.NewCheckinStore(db), ledgerStore, ledgerStore, profiles, packs, clk)
	loans := loan.New(sqlite.NewLoanStore(db), ck, profiles, clk)
	led := ledger.New(ledgerStore, profiles, tags, sqlite.NewCatalogueStore(db), packs, clk)
	cm := commitment.New(sqlite.NewCommitmentStore(db), ledgerStore, profiles, clk)
	rep := report.New(ck, ledgerStore, profiles, loans, packs)
	web := handlers.Deps{
		Backup: bk, FolderPicker: folderpick.New(), Export: export.New(ck, ledgerStore, ledgerStore, profiles, packs, csvexport.Encoder{}),
		Auth: authSvc, Household: hh, Checkins: ck, Loans: loans, Records: record.New(sqlite.NewRecordStore(db), ledgerStore, clk), Catalogue: c, Market: packs, Clock: clk, Version: version.Version,
		Ledger:      led,
		Commitments: cm,
		Kinds:       kinds.New(kindStore, sqlite.NewAuthStore(db), packs, clk),
		Goals:       goal.New(sqlite.NewGoalStore(db), ledgerStore, profiles, ck, packs, clk),
		Report:      rep,
		Insights:    insight.New(sqlite.NewInsightStore(db), cm, led, loans, rep, packs, clk),
		AssetMix:    assetmix.New(sqlite.NewAssetMixStore(db), ledgerStore, sqlite.NewCatalogueStore(db), ck, packs),
	}
	return &app{db: db, auth: authSvc, cat: c, backup: bk, web: web}, nil
}

func resetPassword(ctx context.Context, login string, in io.Reader, out io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	a, err := newApp(ctx, cfg)
	if err != nil {
		return err
	}
	defer a.db.Close()
	pw, err := readNewPassword(in, out)
	if err != nil {
		return err
	}
	if err := a.auth.ResetPasswordByUsername(ctx, login, pw); err != nil {
		return err
	}
	fmt.Fprintf(out, "Password reset for %s; all their sessions were signed out.\n", strings.ToLower(strings.TrimSpace(login)))
	return nil
}

// readNewPassword prompts twice without echo on a terminal; otherwise it reads two lines from in.
func readNewPassword(in io.Reader, out io.Writer) (string, error) {
	var read func(prompt string) (string, error)
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		read = func(prompt string) (string, error) {
			fmt.Fprint(out, prompt)
			b, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(out)
			return string(b), err
		}
	} else {
		sc := bufio.NewScanner(in)
		read = func(string) (string, error) {
			if !sc.Scan() {
				return "", errors.New("expected the password on two lines (password, confirmation)")
			}
			return sc.Text(), nil
		}
	}
	p1, err := read("New password: ")
	if err != nil {
		return "", err
	}
	p2, err := read("Repeat password: ")
	if err != nil {
		return "", err
	}
	if p1 != p2 {
		return "", errors.New("passwords do not match")
	}
	return p1, nil
}

// openBrowser starts the default browser on a URL. Tests replace it.
var openBrowser = systemOpen

func systemOpen(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap it
	return nil
}

// browserURL is the address a browser can use: a wildcard listen address means this machine.
func browserURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// openInBrowser opens the app in the default browser (R-17), unless MUNSHIJI_NO_BROWSER=1 (the
// Docker image sets it). A failure is only logged: the URL is in the log line above anyway.
func openInBrowser(addr string, getenv func(string) string, open func(string) error) {
	if getenv("MUNSHIJI_NO_BROWSER") == "1" {
		return
	}
	if err := open(browserURL(addr)); err != nil {
		slog.Warn("could not open the browser; open "+browserURL(addr)+" yourself", "err", err)
	}
}

// recovery tells Sir how to restore by hand: a damaged database can't safely take a restore through the UI.
func recovery(ctx context.Context, bk *backup.Service, dataDir string) string {
	newest := "no backup found"
	if items, err := bk.Recent(ctx); err == nil {
		for _, it := range items { // newest first
			if !it.Snapshot {
				newest = "the newest backup is " + it.Name
				break
			}
		}
	}
	return fmt.Sprintf("munshiji will not start on a damaged database; %s. Stop munshiji, unzip it, replace munshiji.db in %s with the zip's db.sqlite, then start again.", newest, dataDir)
}

// prepare checks a freshly opened database and imports the catalogue, as at every start.
func prepare(ctx context.Context, a *app, dataDir string) error {
	if err := sqlite.QuickCheck(ctx, a.db); err != nil {
		return fmt.Errorf("%w\n%s", err, recovery(ctx, a.backup, dataDir))
	}
	// Before setup there is no household row; setup runs the import itself.
	if ok, err := a.auth.IsSetUp(ctx); err != nil {
		return err
	} else if ok {
		return a.cat.Import(ctx)
	}
	return nil
}

// serve runs the app. demo = `munshiji demo`: a throwaway database in <data dir>/demo, filled from
// demo.sql, on port 7071 unless MUNSHIJI_ADDR is set.
func serve(ctx context.Context, demo bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if demo {
		if cfg, err = demoConfig(cfg); err != nil {
			return err
		}
	}
	lock, err := datalock.Acquire(cfg.DataDir)
	if err != nil {
		return err
	}
	if demo {
		if err := wipeDemo(cfg.DataDir); err != nil {
			lock.Release()
			return err
		}
	}
	a, err := newApp(ctx, cfg)
	if err != nil {
		lock.Release()
		return err
	}
	if demo {
		err = seedDemo(ctx, a.db, "")
	}
	if err == nil {
		err = prepare(ctx, a, cfg.DataDir)
	}
	if err != nil {
		a.db.Close()
		lock.Release()
		return err
	}
	h := &host{ctx: ctx, locked: config.Locked(), demo: demo}
	h.install(a, cfg.DataDir, lock)
	defer func() { h.app.db.Close(); h.lock.Release() }() // the app at shutdown: not the first one after a move
	srv := &http.Server{Addr: cfg.Addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	ln, err := net.Listen("tcp", cfg.Addr) // listen first, so the browser never finds a closed port
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	slog.Info("listening", "addr", cfg.Addr, "version", version.Version)
	if demo {
		fmt.Printf("Demo at %s: sign in as \nusername: demo \npassword: demo1234\ndata resets on next start\n", browserURL(cfg.Addr))
	}
	openInBrowser(cfg.Addr, os.Getenv, openBrowser)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutCtx)
}
