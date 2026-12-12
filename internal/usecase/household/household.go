// Package household manages profiles, the Scope resolver and tags (D-007, D-023, D-029, D-042).
package household

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/schadokar/munshiji/internal/models"
)

const maxNameLen = 60

type ProfileStore interface {
	ListProfiles(ctx context.Context, includeArchived bool) ([]models.Profile, error)
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
	CreateProfile(ctx context.Context, p models.Profile, now time.Time) error // ErrConflict on a duplicate name
	RenameProfile(ctx context.Context, id models.ID, name string, now time.Time) error
	SetProfileArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error
}

type TagStore interface {
	ListTags(ctx context.Context, includeArchived bool) ([]models.Tag, error)
	CreateTag(ctx context.Context, t models.Tag, now time.Time) error // ErrConflict on a duplicate name
	RenameTag(ctx context.Context, id models.ID, name string, now time.Time) error
	SetTagArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error
}

type Service struct {
	profiles ProfileStore
	tags     TagStore
	clock    models.Clock
}

func New(p ProfileStore, t TagStore, c models.Clock) *Service { return &Service{p, t, c} }

// cleanName trims and validates a profile or tag name.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > maxNameLen {
		return "", fmt.Errorf("name must be 1-%d characters: %w", maxNameLen, models.ErrInvalid)
	}
	return name, nil
}

// taken reports whether name equals another entry's name, ignoring case. The DB's UNIQUE
// is case-sensitive, so this is the real rule; the lists are tiny, so comparing in Go is fine.
func taken(name string, self models.ID, existing map[models.ID]string) error {
	for id, n := range existing {
		if id != self && strings.EqualFold(n, name) {
			return fmt.Errorf("%q already exists: %w", n, models.ErrConflict)
		}
	}
	return nil
}

// ---- profiles ----

func (s *Service) ListProfiles(ctx context.Context, includeArchived bool) ([]models.Profile, error) {
	return s.profiles.ListProfiles(ctx, includeArchived)
}

func (s *Service) profileNames(ctx context.Context) (map[models.ID]string, error) {
	all, err := s.profiles.ListProfiles(ctx, true) // archived names stay reserved
	m := map[models.ID]string{}
	for _, p := range all {
		m[p.ID] = p.Name
	}
	return m, err
}

func (s *Service) CreateProfile(ctx context.Context, name string) (models.Profile, error) {
	name, err := cleanName(name)
	if err != nil {
		return models.Profile{}, err
	}
	names, err := s.profileNames(ctx)
	if err != nil {
		return models.Profile{}, err
	}
	if err := taken(name, "", names); err != nil {
		return models.Profile{}, err
	}
	p := models.Profile{ID: models.NewID(), Name: name}
	return p, s.profiles.CreateProfile(ctx, p, s.clock.Now())
}

func (s *Service) RenameProfile(ctx context.Context, id models.ID, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	names, err := s.profileNames(ctx)
	if err != nil {
		return err
	}
	if err := taken(name, id, names); err != nil {
		return err
	}
	return s.profiles.RenameProfile(ctx, id, name, s.clock.Now())
}

func (s *Service) ArchiveProfile(ctx context.Context, id models.ID) error {
	return s.profiles.SetProfileArchived(ctx, id, true, s.clock.Now())
}

func (s *Service) UnarchiveProfile(ctx context.Context, id models.ID) error {
	return s.profiles.SetProfileArchived(ctx, id, false, s.clock.Now())
}

// ---- Scope resolver (D-023, D-042) ----

// Household is the Scope of all active profiles.
func (s *Service) Household(ctx context.Context) (models.Scope, error) {
	active, err := s.profiles.ListProfiles(ctx, false)
	if err != nil {
		return models.Scope{}, err
	}
	ids := make([]models.ID, len(active))
	for i, p := range active {
		ids[i] = p.ID
	}
	if len(ids) == 0 {
		return models.Scope{}, fmt.Errorf("no active profiles: %w", models.ErrNotFound)
	}
	return models.NewScope(ids...)
}

// Profile is the Scope of one active profile; an archived or unknown one is ErrNotFound.
func (s *Service) Profile(ctx context.Context, id models.ID) (models.Scope, error) {
	p, err := s.profiles.GetProfile(ctx, id)
	if err != nil {
		return models.Scope{}, err
	}
	if p.Archived {
		return models.Scope{}, fmt.Errorf("profile %q is archived: %w", p.Name, models.ErrNotFound)
	}
	return models.NewScope(p.ID)
}

// ---- tags ----

func (s *Service) ListTags(ctx context.Context, includeArchived bool) ([]models.Tag, error) {
	return s.tags.ListTags(ctx, includeArchived)
}

func (s *Service) tagNames(ctx context.Context) (map[models.ID]string, error) {
	all, err := s.tags.ListTags(ctx, true)
	m := map[models.ID]string{}
	for _, t := range all {
		m[t.ID] = t.Name
	}
	return m, err
}

func (s *Service) CreateTag(ctx context.Context, name string) (models.Tag, error) {
	name, err := cleanName(name)
	if err != nil {
		return models.Tag{}, err
	}
	names, err := s.tagNames(ctx)
	if err != nil {
		return models.Tag{}, err
	}
	if err := taken(name, "", names); err != nil {
		return models.Tag{}, err
	}
	t := models.Tag{ID: models.NewID(), Name: name}
	return t, s.tags.CreateTag(ctx, t, s.clock.Now())
}

func (s *Service) RenameTag(ctx context.Context, id models.ID, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	names, err := s.tagNames(ctx)
	if err != nil {
		return err
	}
	if err := taken(name, id, names); err != nil {
		return err
	}
	return s.tags.RenameTag(ctx, id, name, s.clock.Now())
}

func (s *Service) ArchiveTag(ctx context.Context, id models.ID) error {
	return s.tags.SetTagArchived(ctx, id, true, s.clock.Now())
}

func (s *Service) UnarchiveTag(ctx context.Context, id models.ID) error {
	return s.tags.SetTagArchived(ctx, id, false, s.clock.Now())
}
