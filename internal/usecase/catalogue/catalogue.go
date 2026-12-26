// Package catalogue imports the embedded market catalogue and searches it (D-055).
package catalogue

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
	Item(ctx context.Context, id string) (models.CatalogueItem, error)
	// AddUser inserts a user row unless an active row of the same type has the same lowercased name (false = duplicate).
	AddUser(ctx context.Context, market, typ, name string, now time.Time) (models.CatalogueItem, bool, error)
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
	if !slices.Contains([]string{"bank", "brokerage", "mf", "stock"}, typ) {
		return nil, fmt.Errorf("catalogue type %q: %w", typ, models.ErrInvalid)
	}
	if limit <= 0 {
		return nil, fmt.Errorf("limit must be positive: %w", models.ErrInvalid)
	}
	return s.store.Search(ctx, market, typ, wordsOf(q), limit)
}

// Item returns one item, active or not.
func (s *Service) Item(ctx context.Context, id string) (models.CatalogueItem, error) {
	return s.store.Item(ctx, id)
}

func wordsOf(q string) []string { return strings.Fields(strings.ToLower(q)) }

// Version is the catalogue snapshot currently imported ("" before the first import).
func (s *Service) Version(ctx context.Context) (string, error) { return s.store.Version(ctx) }

// CreateUserItem adds a user-made item (D-136); the same name as an active item of the type is refused.
func (s *Service) CreateUserItem(ctx context.Context, market, typ, name string) (models.CatalogueItem, error) {
	if !slices.Contains([]string{"bank", "brokerage", "mf", "stock"}, typ) {
		return models.CatalogueItem{}, fmt.Errorf("catalogue type %q: %w", typ, models.ErrInvalid)
	}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		return models.CatalogueItem{}, fmt.Errorf("name must be 1-80 characters: %w", models.ErrInvalid)
	}
	it, ok, err := s.store.AddUser(ctx, market, typ, name, s.clock.Now())
	if err == nil && !ok {
		err = fmt.Errorf("%q is already in the list, pick it: %w", name, models.ErrInvalid)
	}
	return it, err
}
