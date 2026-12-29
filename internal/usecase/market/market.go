// Package market serves the shipped pack and the account kinds table (D-147).
package market

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// PackSource supplies the shipped pack (D-008).
type PackSource interface {
	Base() (models.Pack, error)
}

// KindStore holds the account kinds (D-147).
type KindStore interface {
	SeedPackKinds(ctx context.Context, kinds []models.Kind, now time.Time) error
	ListKinds(ctx context.Context) ([]models.Kind, error) // active and archived
	KindsInUse(ctx context.Context) ([]string, error)
}

type Service struct {
	src   PackSource
	store KindStore
	clock models.Clock

	mu    sync.RWMutex  // Load can run again after a restore or a kind edit while requests read the pack
	pack  models.Pack   // Kinds = active kinds only
	kinds []models.Kind // active and archived
}

func New(src PackSource, store KindStore, clock models.Clock) *Service {
	return &Service{src: src, store: store, clock: clock}
}

// Load seeds the pack's kinds into the table, then reads every kind back. It fails if a pack kind needs a
// parent kind that is not in the pack, or if an account uses a kind id that is not in the table.
func (s *Service) Load(ctx context.Context) error {
	p, err := s.src.Base()
	if err != nil {
		return err
	}
	for _, k := range p.Kinds {
		if k.RequiresParent != "" && !slices.ContainsFunc(p.Kinds, func(b models.Kind) bool { return b.ID == k.RequiresParent }) {
			return fmt.Errorf("kind %q needs parent kind %q, which does not exist: %w", k.ID, k.RequiresParent, models.ErrInvalid)
		}
	}
	if err := s.store.SeedPackKinds(ctx, p.Kinds, s.clock.Now()); err != nil {
		return err
	}
	all, err := s.store.ListKinds(ctx)
	if err != nil {
		return err
	}
	inUse, err := s.store.KindsInUse(ctx)
	if err != nil {
		return err
	}
	var missing []string
	for _, id := range inUse {
		if !slices.ContainsFunc(all, func(k models.Kind) bool { return k.ID == id }) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("accounts use kinds that do not exist: %s: %w", strings.Join(missing, ", "), models.ErrConflict)
	}
	p.Kinds = slices.DeleteFunc(slices.Clone(all), func(k models.Kind) bool { return k.Archived })
	s.mu.Lock()
	s.pack, s.kinds = p, all
	s.mu.Unlock()
	return nil
}

// Pack returns the pack with its active kinds (valid after Load).
func (s *Service) Pack() models.Pack {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pack
}

// AllKinds returns active and archived kinds, for code that must resolve an existing account's kind.
func (s *Service) AllKinds() []models.Kind {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.kinds)
}

// Kind finds a kind by id, archived ones too, so existing accounts still resolve.
func (s *Service) Kind(id string) (models.Kind, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, k := range s.kinds {
		if k.ID == id {
			return k, nil
		}
	}
	return models.Kind{}, fmt.Errorf("kind %q: %w", id, models.ErrNotFound)
}
