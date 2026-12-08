package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/schadokar/munshiji/catalogue"
	"github.com/schadokar/munshiji/internal/adapters/backupdir"
	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/adapters/packyaml"
	"github.com/schadokar/munshiji/internal/config"
	handlers "github.com/schadokar/munshiji/internal/handlers/http"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/usecase/auth"
	"github.com/schadokar/munshiji/internal/usecase/backup"
	cat "github.com/schadokar/munshiji/internal/usecase/catalogue"
	"github.com/schadokar/munshiji/internal/usecase/market"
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
	if len(args) == 0 {
		return errors.New("usage: munshiji serve|version|reset-password <login>")
	}
	switch args[0] {
	case "version":
		_, err := fmt.Fprintln(out, version.Info())
		return err
	case "serve":
		return serve(ctx)
	case "reset-password":
		if len(args) != 2 {
			return errors.New("usage: munshiji reset-password <login>")
		}
		return resetPassword(ctx, args[1], in, out)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// app is the wired-up core: DB, market pack, catalogue and auth.
type app struct {
	db     *sql.DB
	auth   *auth.Service
	cat    *cat.Service
	backup *backup.Service
}

func newApp(ctx context.Context) (*app, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	db, err := sqlite.Open(filepath.Join(cfg.DataDir, "munshiji.db"))
	if err != nil {
		return nil, err
	}
	packs := market.New(packyaml.Source{OverlayPath: filepath.Join(cfg.DataDir, "overlay.yaml")}, sqlite.NewKindsStore(db))
	if err := packs.Load(ctx); err != nil {
		db.Close()
		return nil, err
	}
	clk := clock.System{}
	c := cat.New(catalogue.Embedded{}, sqlite.NewCatalogueStore(db), clk)
	bk := backup.New(backup.Config{DataDir: cfg.DataDir, AppVersion: version.Version}, sqlite.NewBackupStore(db), sqlite.NewAuthStore(db), backupdir.FS{}, clk, packs, c)
	return &app{db: db, auth: auth.New(sqlite.NewAuthStore(db), clk, packs, c), cat: c, backup: bk}, nil
}

func resetPassword(ctx context.Context, login string, in io.Reader, out io.Writer) error {
	a, err := newApp(ctx)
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

func serve(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	a, err := newApp(ctx)
	if err != nil {
		return err
	}
	defer a.db.Close()
	// Before setup there is no household row; setup runs the import itself.
	if ok, err := a.auth.IsSetUp(ctx); err != nil {
		return err
	} else if ok {
		if err := a.cat.Import(ctx); err != nil {
			return err
		}
	}

	a.backup.Start(ctx, func(msg string, err error) { slog.Error(msg, "err", err) })

	srv := &http.Server{Addr: cfg.Addr, Handler: handlers.New(version.Version), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.Addr, "version", version.Version)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutCtx)
}
