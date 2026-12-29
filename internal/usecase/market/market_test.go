package market

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

type fakeSource struct{ base models.Pack }

func (f fakeSource) Base() (models.Pack, error) { return f.base, nil }

// fakeStore keeps kinds in memory: seeding upserts pack rows and archives the ones that left.
type fakeStore struct {
	rows []models.Kind
	used []string
}

func (f *fakeStore) SeedPackKinds(_ context.Context, pack []models.Kind, _ time.Time) error {
	for i := range f.rows {
		if f.rows[i].Source == "pack" {
			f.rows[i].Archived = true // un-archived again below if still in the pack
		}
	}
	for _, k := range pack {
		k.Source = "pack"
		replaced := false
		for i := range f.rows {
			if f.rows[i].ID == k.ID {
				f.rows[i], replaced = k, true
			}
		}
		if !replaced {
			f.rows = append(f.rows, k)
		}
	}
	return nil
}
func (f *fakeStore) ListKinds(context.Context) ([]models.Kind, error) { return f.rows, nil }
func (f *fakeStore) KindsInUse(context.Context) ([]string, error)     { return f.used, nil }

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) }

func basePack() models.Pack {
	return models.Pack{Market: "in", BaseCurrency: "INR", Kinds: []models.Kind{
		{ID: "savings", Label: "Savings", Nature: "asset", Class: "cash"},
		{ID: "gold", Label: "Gold", Nature: "asset", Class: "investment"},
	}}
}

func TestLoad_ActiveKindsInPackArchivedStillResolve(t *testing.T) {
	st := &fakeStore{rows: []models.Kind{{ID: "crypto", Label: "Crypto", Source: "user", Archived: true}}}
	s := New(fakeSource{base: basePack()}, st, fixedClock{})
	if err := s.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Pack().Kinds); n != 2 {
		t.Fatalf("active kinds = %d, want the 2 pack kinds", n)
	}
	if k, err := s.Kind("crypto"); err != nil || k.Label != "Crypto" {
		t.Fatalf("archived kind = %+v, %v", k, err)
	}
	if _, err := s.Kind("nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown kind err = %v", err)
	}
}

// T-100.3
func TestLoad_T100_03_InUseKindMissingFromTable(t *testing.T) {
	s := New(fakeSource{base: basePack()}, &fakeStore{used: []string{"savings", "ghost"}}, fixedClock{})
	err := s.Load(context.Background())
	if !errors.Is(err, models.ErrConflict) || !strings.Contains(err.Error(), "ghost") || strings.Contains(err.Error(), "savings") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoad_ParentMustExist(t *testing.T) {
	p := basePack()
	p.Kinds = append(p.Kinds, models.Kind{ID: "mf", Label: "MF", Nature: "asset", Class: "investment", RequiresParent: "brokerage"})
	if err := New(fakeSource{base: p}, &fakeStore{}, fixedClock{}).Load(context.Background()); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

// Load runs again after a restore while requests read the pack: run with -race.
func TestLoad_SafeToRepeatWhileReading(t *testing.T) {
	s := New(fakeSource{base: basePack()}, &fakeStore{}, fixedClock{})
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
