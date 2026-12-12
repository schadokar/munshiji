// Package catalogue imports the embedded market catalogue and searches it (D-055).
package catalogue

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// Source supplies the embedded snapshot.
type Source interface {
	Snapshot() (models.CatalogueSnapshot, error)
}

// Store persists the catalogue.
type Store interface {
	// Version returns household.catalogue_version ("" if never imported).
	Version(ctx context.Context) (string, error)
	// Apply upserts the snapshot, marks rows it did not write inactive and sets the
	// household version, all in one transaction.
	Apply(ctx context.Context, snap models.CatalogueSnapshot, now time.Time) error
	Search(ctx context.Context, market, typ string, words []string, limit int) ([]models.CatalogueItem, error)
}

type Service struct {
	src   Source
	store Store
	clock models.Clock
}

func New(src Source, store Store, clock models.Clock) *Service {
	return &Service{src, store, clock}
}

// Import applies the embedded snapshot when its version is newer than the stored one.
func (s *Service) Import(ctx context.Context) error {
	snap, err := s.src.Snapshot()
	if err != nil {
		return err
	}
	cur, err := s.store.Version(ctx)
	if err != nil {
		return err
	}
	if snap.Version <= cur { // versions are YYYY.MM.DD, so text order is date order
		return nil
	}
	return s.store.Apply(ctx, snap, s.clock.Now())
}

// Search returns active items of one type whose name contains every word of q, ordered by name.
func (s *Service) Search(ctx context.Context, market, typ, q string, limit int) ([]models.CatalogueItem, error) {
	if !slices.Contains([]string{"bank", "brokerage", "mf"}, typ) {
		return nil, fmt.Errorf("catalogue type %q: %w", typ, models.ErrInvalid)
	}
	if limit <= 0 {
		return nil, fmt.Errorf("limit must be positive: %w", models.ErrInvalid)
	}
	return s.store.Search(ctx, market, typ, wordsOf(q), limit)
}

func wordsOf(q string) []string { return strings.Fields(strings.ToLower(q)) }

// Version is the catalogue snapshot currently imported ("" before the first import).
func (s *Service) Version(ctx context.Context) (string, error) { return s.store.Version(ctx) }
