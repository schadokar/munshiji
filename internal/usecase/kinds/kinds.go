// Package kinds adds, edits, archives and deletes the user's account kinds (D-147). Pack kinds are read-only.
package kinds

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/schadokar/munshiji/internal/models"
)

const maxLabelLen = 60

type Store interface {
	ListKinds(ctx context.Context) ([]models.Kind, error) // active and archived
	CreateKind(ctx context.Context, k models.Kind, now time.Time) error
	UpdateKind(ctx context.Context, k models.Kind, now time.Time) error
	SetKindArchived(ctx context.Context, id string, archived bool, now time.Time) error
	DeleteKind(ctx context.Context, id string) error
	AccountsOfKind(ctx context.Context, id string) (int, error) // archived accounts count
}

type Logins interface {
	LoginByID(ctx context.Context, id models.ID) (models.Login, error)
}

// Reloader makes the market service pick up a change (market.Service).
type Reloader interface {
	Load(ctx context.Context) error
}

type Service struct {
	store  Store
	logins Logins
	reload Reloader
	clock  models.Clock
}

func New(store Store, logins Logins, reload Reloader, clock models.Clock) *Service {
	return &Service{store, logins, reload, clock}
}

// requireOwner: only the owner changes kinds (D-147).
func (s *Service) requireOwner(ctx context.Context, actor models.ID) error {
	l, err := s.logins.LoginByID(ctx, actor)
	if err != nil {
		return err
	}
	if !l.IsOwner {
		return fmt.Errorf("only the owner can change account kinds: %w", models.ErrForbidden)
	}
	return nil
}

var assetClasses = []string{"equity", "intl_equity", "debt", "gold", "cash"}

var errBuiltIn = fmt.Errorf("built-in kinds cannot be changed: %w", models.ErrInvalid)

// List returns every kind, archived ones too; pack kinds first.
func (s *Service) List(ctx context.Context) ([]models.Kind, error) { return s.store.ListKinds(ctx) }

// Used reports whether any account, archived too, has the kind; its nature, class and asset class are then locked.
func (s *Service) Used(ctx context.Context, id string) (bool, error) {
	n, err := s.store.AccountsOfKind(ctx, id)
	return n > 0, err
}

// clean trims and checks the fields a user can set, with the pack loader's rules.
func clean(k models.Kind) (models.Kind, error) {
	k.Label = strings.TrimSpace(k.Label)
	switch {
	case k.Label == "" || utf8.RuneCountInString(k.Label) > maxLabelLen:
		return k, fmt.Errorf("label must be 1-%d characters: %w", maxLabelLen, models.ErrInvalid)
	case !slices.Contains([]string{"asset", "liability"}, k.Nature):
		return k, fmt.Errorf("nature must be asset or liability: %w", models.ErrInvalid)
	case !slices.Contains([]string{"cash", "investment", "loan", "receivable"}, k.Class):
		return k, fmt.Errorf("class must be cash, investment, loan or receivable: %w", models.ErrInvalid)
	case k.Nature == "liability" && k.Class != "cash" && k.Class != "loan":
		return k, fmt.Errorf("a liability must be cash or loan: %w", models.ErrInvalid)
	case k.Class == "receivable" && k.Nature != "asset":
		return k, fmt.Errorf("receivable must be an asset: %w", models.ErrInvalid)
	case k.AssetClass != "" && !slices.Contains(assetClasses, k.AssetClass):
		return k, fmt.Errorf("unknown asset class %q: %w", k.AssetClass, models.ErrInvalid)
	}
	return k, nil
}

// labelTaken refuses a label that an active kind, other than self, already has (case-insensitive).
func labelTaken(all []models.Kind, label, self string) error {
	for _, o := range all {
		if o.ID != self && !o.Archived && strings.EqualFold(o.Label, label) {
			return fmt.Errorf("%q already exists: %w", o.Label, models.ErrConflict)
		}
	}
	return nil
}

func find(all []models.Kind, id string) (models.Kind, error) {
	if i := slices.IndexFunc(all, func(k models.Kind) bool { return k.ID == id }); i >= 0 {
		return all[i], nil
	}
	return models.Kind{}, fmt.Errorf("kind: %w", models.ErrNotFound)
}

// userKind checks the actor, loads a kind and refuses a built-in one.
func (s *Service) userKind(ctx context.Context, actor models.ID, id string) (models.Kind, []models.Kind, error) {
	if err := s.requireOwner(ctx, actor); err != nil {
		return models.Kind{}, nil, err
	}
	all, err := s.store.ListKinds(ctx)
	if err != nil {
		return models.Kind{}, nil, err
	}
	k, err := find(all, id)
	if err == nil && k.Source == "pack" {
		err = errBuiltIn
	}
	return k, all, err
}

func (s *Service) Add(ctx context.Context, actor models.ID, k models.Kind) (models.Kind, error) {
	if err := s.requireOwner(ctx, actor); err != nil {
		return k, err
	}
	k, err := clean(k)
	if err != nil {
		return k, err
	}
	all, err := s.store.ListKinds(ctx)
	if err != nil {
		return k, err
	}
	if err := labelTaken(all, k.Label, ""); err != nil {
		return k, err
	}
	k.ID, k.Source = string(models.NewID()), "user"
	if err := s.store.CreateKind(ctx, k, s.clock.Now()); err != nil {
		return k, err
	}
	return k, s.reload.Load(ctx)
}

// Edit changes the label always; nature, class and asset class only while no account uses the kind.
func (s *Service) Edit(ctx context.Context, actor models.ID, k models.Kind) error {
	old, all, err := s.userKind(ctx, actor, k.ID)
	if err != nil {
		return err
	}
	if k, err = clean(k); err != nil {
		return err
	}
	if err := labelTaken(all, k.Label, k.ID); err != nil && !old.Archived {
		return err
	}
	if k.Nature != old.Nature || k.Class != old.Class || k.AssetClass != old.AssetClass {
		if used, err := s.Used(ctx, k.ID); err != nil {
			return err
		} else if used {
			return fmt.Errorf("accounts use this kind, so its nature, class and asset class are locked: %w", models.ErrConflict)
		}
	}
	if err := s.store.UpdateKind(ctx, k, s.clock.Now()); err != nil {
		return err
	}
	return s.reload.Load(ctx)
}

func (s *Service) Archive(ctx context.Context, actor models.ID, id string) error {
	if _, _, err := s.userKind(ctx, actor, id); err != nil {
		return err
	}
	if err := s.store.SetKindArchived(ctx, id, true, s.clock.Now()); err != nil {
		return err
	}
	return s.reload.Load(ctx)
}

// Unarchive refuses when an active kind has taken the label meanwhile.
func (s *Service) Unarchive(ctx context.Context, actor models.ID, id string) error {
	k, all, err := s.userKind(ctx, actor, id)
	if err != nil {
		return err
	}
	if err := labelTaken(all, k.Label, id); err != nil {
		return err
	}
	if err := s.store.SetKindArchived(ctx, id, false, s.clock.Now()); err != nil {
		return err
	}
	return s.reload.Load(ctx)
}

// Delete removes a kind no account uses.
func (s *Service) Delete(ctx context.Context, actor models.ID, id string) error {
	if _, _, err := s.userKind(ctx, actor, id); err != nil {
		return err
	}
	if used, err := s.Used(ctx, id); err != nil {
		return err
	} else if used {
		return fmt.Errorf("accounts use this kind; archive it instead: %w", models.ErrConflict)
	}
	if err := s.store.DeleteKind(ctx, id); err != nil {
		return err
	}
	return s.reload.Load(ctx)
}
