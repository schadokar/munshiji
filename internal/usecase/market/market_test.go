package market

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

type fakeSource struct {
	base    models.Pack
	overlay models.Overlay
}

func (f fakeSource) Base() (models.Pack, error)       { return f.base, nil }
func (f fakeSource) Overlay() (models.Overlay, error) { return f.overlay, nil }

type fakeUsed []string

func (f fakeUsed) KindsInUse(context.Context) ([]string, error) { return f, nil }

func basePack() models.Pack {
	return models.Pack{Market: "in", BaseCurrency: "INR", Kinds: []models.Kind{
		{ID: "savings", Label: "Savings", Nature: "asset", Class: "cash"},
		{ID: "gold", Label: "Gold", Nature: "asset", Class: "investment"},
	}}
}

func TestLoad_T2_06_OverlayWins(t *testing.T) {
	src := fakeSource{base: basePack(), overlay: models.Overlay{Kinds: []models.Kind{
		{ID: "savings", Label: "My savings", Nature: "asset", Class: "cash"},
		{ID: "crypto", Label: "Crypto", Nature: "asset", Class: "investment"},
	}}}
	s := New(src, fakeUsed{})
	if err := s.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	k, err := s.Kind("savings")
	if err != nil || k.Label != "My savings" {
		t.Fatalf("savings = %+v, %v", k, err)
	}
	if _, err := s.Kind("crypto"); err != nil {
		t.Fatalf("added kind: %v", err)
	}
	if _, err := s.Kind("nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown kind err = %v", err)
	}
}

func TestLoad_T2_07_RemovalOfKindInUse(t *testing.T) {
	src := fakeSource{base: basePack(), overlay: models.Overlay{RemoveKinds: []string{"gold"}}}

	err := New(src, fakeUsed{"gold"}).Load(context.Background())
	if !errors.Is(err, models.ErrConflict) {
		t.Fatalf("in use: err = %v", err)
	}

	s := New(src, fakeUsed{"savings"})
	if err := s.Load(context.Background()); err != nil {
		t.Fatalf("unused: %v", err)
	}
	if _, err := s.Kind("gold"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("removed kind still present: %v", err)
	}
}

func TestLoad_ParentMustExist(t *testing.T) {
	p := basePack()
	p.Kinds = append(p.Kinds, models.Kind{ID: "mf", Label: "MF", Nature: "asset", Class: "investment", RequiresParent: "brokerage"})
	if err := New(fakeSource{base: p}, fakeUsed{}).Load(context.Background()); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

// Load runs again after a restore while requests read the pack: run with -race.
func TestLoad_SafeToRepeatWhileReading(t *testing.T) {
	s := New(fakeSource{base: basePack()}, fakeUsed{})
	if err := s.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			s.Kind("savings")
			s.Pack()
		}
	}()
	for i := 0; i < 200; i++ {
		if err := s.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	<-done
}
