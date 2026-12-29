// Package ledger manages accounts and categories (D-029..D-032, D-046, D-047, D-055).
package ledger

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/schadokar/munshiji/internal/models"
)

type AccountStore interface {
	// CreateAccount writes the account and, for loans, loan_details and the first loan_rates row, in one transaction.
	CreateAccount(ctx context.Context, a models.Account, loan *models.LoanTerms, now time.Time) error
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
	// ListAccounts fills Account and TagName; the service adds the rest.
	ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error)
	UpdateAccount(ctx context.Context, id models.ID, name string, tagID models.ID, creditLimit int64, catalogueItemID string, now time.Time) error
	SetAccountArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error
	ActiveChildCount(ctx context.Context, id models.ID) (int, error)
}

type CategoryStore interface {
	ListCategories(ctx context.Context, typ string, includeArchived bool) ([]models.Category, error) // typ "" = both
	CreateCategory(ctx context.Context, c models.Category, now time.Time) error
	RenameCategory(ctx context.Context, id models.ID, name string, now time.Time) error
	SetCategoryArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type TagReader interface {
	GetTag(ctx context.Context, id models.ID) (models.Tag, error)
}

type CatalogueReader interface {
	Item(ctx context.Context, id string) (models.CatalogueItem, error)
}

// Packs is the merged market pack (market.Service).
type Packs interface {
	Kind(id string) (models.Kind, error)
	Pack() models.Pack
}

type Service struct {
	accounts   AccountStore
	categories CategoryStore
	profiles   ProfileReader
	tags       TagReader
	catalogue  CatalogueReader
	packs      Packs
	clock      models.Clock
}

// New takes one store implementing both AccountStore and CategoryStore.
func New(store interface {
	AccountStore
	CategoryStore
}, p ProfileReader, t TagReader, c CatalogueReader, packs Packs, clk models.Clock) *Service {
	return &Service{store, store, p, t, c, packs, clk}
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 {
		return "", invalid("name must be 1-80 characters")
	}
	return name, nil
}

// accountName: a catalogue kind may leave the name blank when an item is picked (then the item's name is used);
// a name without a pick stays an unlinked account (D-136).
func (s *Service) accountName(ctx context.Context, kind models.Kind, name, itemID string) (string, error) {
	if kind.Catalogue != "" && strings.TrimSpace(name) == "" {
		if itemID == "" {
			return "", invalid("pick from the list")
		}
		it, err := s.catalogue.Item(ctx, itemID)
		if errors.Is(err, models.ErrNotFound) {
			return "", invalid("unknown catalogue item")
		} else if err != nil {
			return "", err
		}
		name = it.Name
	}
	return cleanName(name)
}

type CreateAccountInput struct {
	ProfileID       models.ID
	Name            string
	Kind            string
	Currency        string // "" = household base
	TagID           models.ID
	CreditLimit     int64 // credit cards only; 0 = none
	ParentID        models.ID
	CatalogueItemID string
	Loan            *models.LoanTerms // required for class loan, refused otherwise
}

func (s *Service) CreateAccount(ctx context.Context, in CreateAccountInput) (models.Account, error) {
	kind, err := s.packs.Kind(in.Kind)
	if err != nil || kind.Archived {
		return models.Account{}, invalid("unknown account kind %q", in.Kind)
	}
	name, err := s.accountName(ctx, kind, in.Name, in.CatalogueItemID)
	if err != nil {
		return models.Account{}, err
	}
	p, err := s.profiles.GetProfile(ctx, in.ProfileID)
	if err != nil {
		return models.Account{}, err
	}
	if p.Archived {
		return models.Account{}, invalid("profile %q is archived", p.Name)
	}
	cur := models.Currency(strings.ToUpper(strings.TrimSpace(in.Currency)))
	if cur == "" {
		cur = s.packs.Pack().BaseCurrency
	}
	if !currencyRe.MatchString(string(cur)) {
		return models.Account{}, invalid("currency must be a 3-letter code, got %q", in.Currency)
	}
	if err := s.checkTag(ctx, in.TagID); err != nil {
		return models.Account{}, err
	}
	if err := s.checkParent(ctx, kind, in.ParentID, in.ProfileID); err != nil {
		return models.Account{}, err
	}
	if err := s.checkLink(ctx, kind, in.CatalogueItemID); err != nil {
		return models.Account{}, err
	}
	if err := checkLoan(kind, in.Loan); err != nil {
		return models.Account{}, err
	}
	if err := checkLimit(kind, in.CreditLimit); err != nil {
		return models.Account{}, err
	}
	a := models.Account{
		ID: models.NewID(), ProfileID: in.ProfileID, Name: name, Kind: kind.ID, Nature: kind.Nature, Class: kind.Class,
		Currency: cur, TagID: in.TagID, CreditLimit: in.CreditLimit, ParentID: in.ParentID, CatalogueItemID: in.CatalogueItemID,
	}
	return a, s.accounts.CreateAccount(ctx, a, in.Loan, s.clock.Now())
}

func (s *Service) checkTag(ctx context.Context, id models.ID) error {
	if id == "" {
		return nil
	}
	t, err := s.tags.GetTag(ctx, id)
	if errors.Is(err, models.ErrNotFound) {
		return invalid("unknown tag")
	} else if err != nil {
		return err
	}
	if t.Archived {
		return invalid("tag %q is archived", t.Name)
	}
	return nil
}

// checkParent enforces D-055: holdings sit under a brokerage of the same profile, one level only.
func (s *Service) checkParent(ctx context.Context, kind models.Kind, parentID, profile models.ID) error {
	if kind.RequiresParent == "" {
		if parentID != "" {
			return invalid("a %s account cannot have a parent", kind.Label)
		}
		return nil
	}
	if parentID == "" {
		return invalid("a %s needs a %s account as its parent", kind.Label, kind.RequiresParent)
	}
	par, err := s.accounts.GetAccount(ctx, parentID)
	if errors.Is(err, models.ErrNotFound) {
		return invalid("unknown parent account")
	} else if err != nil {
		return err
	}
	switch {
	case par.Kind != kind.RequiresParent:
		return invalid("parent must be a %s account", kind.RequiresParent)
	case par.ProfileID != profile:
		return invalid("parent belongs to another profile")
	case par.Archived:
		return invalid("parent %q is archived", par.Name)
	case par.ParentID != "":
		return invalid("parent cannot itself have a parent")
	}
	return nil
}

// checkLink: the item must match the kind's catalogue type and be active when linked.
func (s *Service) checkLink(ctx context.Context, kind models.Kind, itemID string) error {
	if itemID == "" {
		return nil
	}
	if kind.Catalogue == "" {
		return invalid("a %s account cannot link to the catalogue", kind.Label)
	}
	it, err := s.catalogue.Item(ctx, itemID)
	if errors.Is(err, models.ErrNotFound) {
		return invalid("unknown catalogue item")
	} else if err != nil {
		return err
	}
	if it.Type != kind.Catalogue {
		return invalid("catalogue item is a %s, a %s needs a %s", it.Type, kind.Label, kind.Catalogue)
	}
	if !it.Active {
		return invalid("catalogue item %q is no longer listed", it.Name)
	}
	return nil
}

func checkLoan(kind models.Kind, l *models.LoanTerms) error {
	if kind.Class != "loan" {
		if l != nil {
			return invalid("only loan kinds take loan terms")
		}
		return nil
	}
	if l == nil {
		return invalid("a %s needs loan terms", kind.Label)
	}
	if _, err := time.Parse("2006-01-02", l.StartOn); err != nil {
		return invalid("loan start date must be YYYY-MM-DD")
	}
	if l.Principal <= 0 || l.EMI <= 0 || l.TenureMonths <= 0 || l.AnnualRatePPM < 0 {
		return invalid("loan principal, EMI and tenure must be positive and the rate not negative")
	}
	return nil
}

// checkLimit: only credit cards carry a limit (D-064).
func checkLimit(kind models.Kind, limit int64) error {
	switch {
	case limit < 0:
		return invalid("credit limit cannot be negative")
	case limit > 0 && kind.ID != "credit_card":
		return invalid("only a credit card has a limit")
	}
	return nil
}

type EditAccountInput struct {
	Name            string
	Kind            string // optional; must equal the current kind (D-046: kind is read-only)
	TagID           models.ID
	CreditLimit     int64 // credit cards only; 0 = none
	CatalogueItemID string
}

// EditAccount changes name, tag and catalogue link. Owner, currency, parent and kind are fixed.
func (s *Service) EditAccount(ctx context.Context, id models.ID, in EditAccountInput) error {
	cur, err := s.accounts.GetAccount(ctx, id)
	if err != nil {
		return err
	}
	if in.Kind != "" && in.Kind != cur.Kind {
		return invalid("kind cannot be changed after creation")
	}
	kind, err := s.packs.Kind(cur.Kind)
	if err != nil {
		return err
	}
	name, err := s.accountName(ctx, kind, in.Name, in.CatalogueItemID)
	if err != nil {
		return err
	}
	if err := checkLimit(kind, in.CreditLimit); err != nil {
		return err
	}
	// Only validate what changed, so an old link to a since-delisted item or archived tag can stay.
	if in.TagID != cur.TagID {
		if err := s.checkTag(ctx, in.TagID); err != nil {
			return err
		}
	}
	if in.CatalogueItemID != cur.CatalogueItemID {
		if err := s.checkLink(ctx, kind, in.CatalogueItemID); err != nil {
			return err
		}
	}
	return s.accounts.UpdateAccount(ctx, id, name, in.TagID, in.CreditLimit, in.CatalogueItemID, s.clock.Now())
}

// ArchiveAccount refuses while the account has active children (a brokerage with holdings).
func (s *Service) ArchiveAccount(ctx context.Context, id models.ID) error {
	n, err := s.accounts.ActiveChildCount(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("archive its %d active holding(s) first: %w", n, models.ErrConflict)
	}
	return s.accounts.SetAccountArchived(ctx, id, true, s.clock.Now())
}

// UnarchiveAccount refuses for a holding whose parent is still archived.
func (s *Service) UnarchiveAccount(ctx context.Context, id models.ID) error {
	a, err := s.accounts.GetAccount(ctx, id)
	if err != nil {
		return err
	}
	if a.ParentID != "" {
		if par, err := s.accounts.GetAccount(ctx, a.ParentID); err != nil {
			return err
		} else if par.Archived {
			return fmt.Errorf("unarchive %q first: %w", par.Name, models.ErrConflict)
		}
	}
	return s.accounts.SetAccountArchived(ctx, id, false, s.clock.Now())
}

// ListAccounts returns the Scope's accounts with kind label, tag name, unlinked flag and child IDs.
func (s *Service) ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error) {
	rows, err := s.accounts.ListAccounts(ctx, scope, includeArchived)
	if err != nil {
		return nil, err
	}
	index := map[models.ID]int{}
	for i, r := range rows {
		index[r.ID] = i
	}
	for i := range rows {
		r := &rows[i]
		r.KindLabel = r.Kind
		if k, err := s.packs.Kind(r.Kind); err == nil {
			r.KindLabel = k.Label
			r.Unlinked = k.Catalogue != "" && r.CatalogueItemID == ""
		}
		if j, ok := index[r.ParentID]; ok && r.ParentID != "" {
			rows[j].ChildIDs = append(rows[j].ChildIDs, r.ID)
		}
	}
	return rows, nil
}

// ---- categories ----

func (s *Service) ListCategories(ctx context.Context, typ string, includeArchived bool) ([]models.Category, error) {
	return s.categories.ListCategories(ctx, typ, includeArchived)
}

func (s *Service) CreateCategory(ctx context.Context, name, typ string) (models.Category, error) {
	name, err := cleanName(name)
	if err != nil {
		return models.Category{}, err
	}
	if typ != "income" && typ != "expense" {
		return models.Category{}, invalid("category type must be income or expense")
	}
	if err := s.categoryFree(ctx, name, typ, ""); err != nil {
		return models.Category{}, err
	}
	c := models.Category{ID: models.NewID(), Name: name, Type: typ}
	return c, s.categories.CreateCategory(ctx, c, s.clock.Now())
}

// categoryFree: names are unique per type, ignoring case; archived ones still count.
func (s *Service) categoryFree(ctx context.Context, name, typ string, self models.ID) error {
	all, err := s.categories.ListCategories(ctx, typ, true)
	if err != nil {
		return err
	}
	for _, c := range all {
		if c.ID != self && strings.EqualFold(c.Name, name) {
			return fmt.Errorf("%s category %q already exists: %w", typ, c.Name, models.ErrConflict)
		}
	}
	return nil
}

func (s *Service) RenameCategory(ctx context.Context, id models.ID, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	all, err := s.categories.ListCategories(ctx, "", true)
	if err != nil {
		return err
	}
	for _, c := range all {
		if c.ID == id {
			if err := s.categoryFree(ctx, name, c.Type, id); err != nil {
				return err
			}
			return s.categories.RenameCategory(ctx, id, name, s.clock.Now())
		}
	}
	return fmt.Errorf("category: %w", models.ErrNotFound)
}

func (s *Service) ArchiveCategory(ctx context.Context, id models.ID) error {
	return s.categories.SetCategoryArchived(ctx, id, true, s.clock.Now())
}

func (s *Service) UnarchiveCategory(ctx context.Context, id models.ID) error {
	return s.categories.SetCategoryArchived(ctx, id, false, s.clock.Now())
}

// GetAccount returns one account, or ErrNotFound.
func (s *Service) GetAccount(ctx context.Context, id models.ID) (models.Account, error) {
	return s.accounts.GetAccount(ctx, id)
}
