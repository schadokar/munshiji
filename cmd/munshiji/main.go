package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/schadokar/munshiji/internal/config"
	handlers "github.com/schadokar/munshiji/internal/handlers/http"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		slog.Error("munshiji", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: munshiji serve|version")
	}
	switch args[0] {
	case "version":
		_, err := fmt.Fprintln(out, version.Info())
		return err
	case "serve":
		return serve(ctx)
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func serve(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := sqlite.Open(filepath.Join(cfg.DataDir, "munshiji.db"))
	if err != nil {
		return err
	}
	defer db.Close()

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
