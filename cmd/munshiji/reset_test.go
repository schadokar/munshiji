package main

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/adapters/datalock"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/repository/sqlite"
	"github.com/schadokar/munshiji/internal/usecase/auth"
)

type noPack struct{}

func (noPack) Pack() models.Pack { return models.Pack{Market: "in", BaseCurrency: "INR"} }

type noImport struct{}

func (noImport) Import(context.Context) error { return nil }

func TestResetPassword_T3_13_CLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MUNSHIJI_DATA_DIR", dir)
	ctx := context.Background()

	db, err := sqlite.Open(filepath.Join(dir, "munshiji.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := auth.New(sqlite.NewAuthStore(db), clock.System{}, noPack{}, noImport{})
	if _, err := svc.Setup(ctx, "sir", "correct-horse-1"); err != nil {
		t.Fatal(err)
	}
	tok, _, err := svc.Login(ctx, "sir", "correct-horse-1")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	l, err := datalock.Acquire(dir) // a running server holds this; reset-password must not need it
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()

	// stdin is not a terminal here: password and confirmation, one per line
	in := strings.NewReader("new-password-1\nnew-password-1\n")
	if err := run(ctx, []string{"reset-password", "sir"}, in, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"reset-password", "nobody"}, strings.NewReader("new-password-1\nnew-password-1\n"), io.Discard); err == nil {
		t.Fatal("unknown login accepted")
	}
	if err := run(ctx, []string{"reset-password", "sir"}, strings.NewReader("new-password-1\nother-password\n"), io.Discard); err == nil {
		t.Fatal("mismatched confirmation accepted")
	}

	db, err = sqlite.Open(filepath.Join(dir, "munshiji.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc = auth.New(sqlite.NewAuthStore(db), clock.System{}, noPack{}, noImport{})
	if _, err := svc.Validate(ctx, tok); err == nil {
		t.Fatal("old session survived")
	}
	if _, _, err := svc.Login(ctx, "sir", "new-password-1"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}
