// Package market merges the shipped pack with the user overlay and serves kinds.
package market

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/schadokar/munshiji/internal/models"
)

// PackSource supplies the shipped pack and the user overlay (D-008, D-010).
type PackSource interface {
	Base() (models.Pack, error)
	Overlay() (models.Overlay, error)
}

// KindsInUse lists the kind ids that existing accounts use.
type KindsInUse interface {
	KindsInUse(ctx context.Context) ([]string, error)
}

type Service struct {
	src  PackSource
	used KindsInUse

	mu   sync.RWMutex // Load can run again after a restore while requests read the pack
	pack models.Pack
}

func New(src PackSource, used KindsInUse) *Service { return &Service{src: src, used: used} }

// Load builds the merged pack; it may be called again to pick up a changed overlay. The overlay wins per kind id. It fails if the overlay
// removes a kind that accounts use, or leaves a kind whose parent kind is gone.
func (s *Service) Load(ctx context.Context) error {
	p, err := s.src.Base()
	if err != nil {
		return err
	}
	o, err := s.src.Overlay()
	if err != nil {
		return err
	}
	inUse, err := s.used.KindsInUse(ctx)
	if err != nil {
		return err
	}
	for _, id := range o.RemoveKinds {
		if slices.Contains(inUse, id) {
			return fmt.Errorf("overlay removes kind %q, which accounts use: %w", id, models.ErrConflict)
		}
	}

	kinds := slices.Clone(p.Kinds)
	for _, k := range o.Kinds {
		if i := slices.IndexFunc(kinds, func(b models.Kind) bool { return b.ID == k.ID }); i >= 0 {
			kinds[i] = k
		} else {
			kinds = append(kinds, k)
		}
	}
	kinds = slices.DeleteFunc(kinds, func(k models.Kind) bool { return slices.Contains(o.RemoveKinds, k.ID) })

	for _, k := range kinds {
		if k.RequiresParent != "" && !slices.ContainsFunc(kinds, func(b models.Kind) bool { return b.ID == k.RequiresParent }) {
			return fmt.Errorf("kind %q needs parent kind %q, which does not exist: %w", k.ID, k.RequiresParent, models.ErrInvalid)
		}
	}
	p.Kinds = kinds
	s.mu.Lock()
	s.pack = p
	s.mu.Unlock()
	return nil
}

// Pack returns the merged pack (valid after Load).
func (s *Service) Pack() models.Pack {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pack
}

func (s *Service) Kind(id string) (models.Kind, error) {
	for _, k := range s.Pack().Kinds {
		if k.ID == id {
			return k, nil
		}
	}
	return models.Kind{}, fmt.Errorf("kind %q: %w", id, models.ErrNotFound)
}
