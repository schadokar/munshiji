// Package commitment manages monthly commitments and says which of them a check-in month prefills (D-068).
package commitment

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/schadokar/munshiji/internal/models"
)

type Store interface {
	CreateCommitment(ctx context.Context, c models.Commitment, now time.Time) error
	ReplaceCommitment(ctx context.Context, c models.Commitment, now time.Time) error
	DeleteCommitment(ctx context.Context, id models.ID) error
	GetCommitment(ctx context.Context, id models.ID) (models.Commitment, error)
	ListCommitments(ctx context.Context, scope models.Scope) ([]models.Commitment, error)
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type Service struct {
	store    Store
	accounts AccountReader
	profiles ProfileReader
	clock    models.Clock
}

func New(s Store, a AccountReader, p ProfileReader, clk models.Clock) *Service {
	return &Service{s, a, p, clk}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Input is what the drawer saves. ProfileID is used on create only.
type Input struct {
	ProfileID models.ID
	Name      string
	Amount    int64
	AccountID models.ID
	DueDay    int
	Payment   string
	Frequency string
	DueMonth  int
	DueOn     string
	Autopay   bool
	Type      string
	Active    bool
}

func (s *Service) build(ctx context.Context, id models.ID, in Input) (models.Commitment, error) {
	c := models.Commitment{ID: id, ProfileID: in.ProfileID, Name: strings.TrimSpace(in.Name), Amount: in.Amount, AccountID: in.AccountID, DueDay: in.DueDay,
		Payment: in.Payment, Frequency: in.Frequency, DueMonth: in.DueMonth, DueOn: in.DueOn, Autopay: in.Autopay, Type: in.Type, Active: in.Active}
	if n := utf8.RuneCountInString(c.Name); n == 0 || n > 80 {
		return c, invalid("name must be 1-80 characters")
	}
	if c.Amount <= 0 {
		return c, invalid("amount must be positive")
	}
	if c.DueDay < 1 || c.DueDay > 31 {
		return c, invalid("due day must be 1-31")
	}
	if c.Frequency != "monthly" && c.Frequency != "yearly" {
		return c, invalid("frequency must be monthly or yearly")
	}
	switch c.Payment {
	case "fixed":
		c.DueOn = ""
		if c.Frequency == "yearly" && (c.DueMonth < 1 || c.DueMonth > 12) {
			return c, invalid("a yearly commitment needs a due month")
		}
		if c.Frequency == "monthly" {
			c.DueMonth = 0
		}
	case "one-time":
		if _, err := time.Parse("2006-01", c.DueOn); err != nil {
			return c, invalid("a one-time commitment needs a due month (YYYY-MM)")
		}
		c.DueMonth = 0
	default:
		return c, invalid("payment must be fixed or one-time")
	}
	p, err := s.profiles.GetProfile(ctx, c.ProfileID)
	if err != nil {
		return c, err
	}
	if p.Archived {
		return c, invalid("profile is archived")
	}
	var class string
	if c.AccountID != "" {
		a, err := s.accounts.GetAccount(ctx, c.AccountID)
		if err != nil {
			return c, invalid("unknown account")
		}
		if a.ProfileID != c.ProfileID || a.Archived {
			return c, invalid("the account must be an active account of the same profile")
		}
		class = a.Class
	}
	switch c.Type {
	case "sip":
		if class != "investment" {
			return c, invalid("a SIP needs an investment account")
		}
	case "debt":
		if class != "loan" {
			return c, invalid("a debt commitment needs a loan account")
		}
	case "subscription", "bills":
	default:
		return c, invalid("type must be debt, sip, subscription or bills")
	}
	return c, nil
}

func (s *Service) Create(ctx context.Context, in Input) (models.Commitment, error) {
	c, err := s.build(ctx, models.NewID(), in)
	if err != nil {
		return c, err
	}
	return c, s.store.CreateCommitment(ctx, c, s.clock.Now())
}

// Get returns ErrNotFound for a commitment outside the Scope.
func (s *Service) Get(ctx context.Context, scope models.Scope, id models.ID) (models.Commitment, error) {
	c, err := s.store.GetCommitment(ctx, id)
	if err != nil {
		return c, err
	}
	for _, p := range scope.IDs() {
		if p == c.ProfileID {
			return c, nil
		}
	}
	return models.Commitment{}, fmt.Errorf("commitment: %w", models.ErrNotFound)
}

func (s *Service) Update(ctx context.Context, scope models.Scope, id models.ID, in Input) error {
	old, err := s.Get(ctx, scope, id)
	if err != nil {
		return err
	}
	in.ProfileID = old.ProfileID // the owner never changes
	c, err := s.build(ctx, id, in)
	if err != nil {
		return err
	}
	return s.store.ReplaceCommitment(ctx, c, s.clock.Now())
}

func (s *Service) Delete(ctx context.Context, scope models.Scope, id models.ID) error {
	if _, err := s.Get(ctx, scope, id); err != nil {
		return err
	}
	return s.store.DeleteCommitment(ctx, id)
}

// List returns the Scope's commitments ordered by type, then name; typ "" = all types.
func (s *Service) List(ctx context.Context, scope models.Scope, typ string) ([]models.Commitment, error) {
	all, err := s.store.ListCommitments(ctx, scope)
	if err != nil || typ == "" {
		return all, err
	}
	var out []models.Commitment
	for _, c := range all {
		if c.Type == typ {
			out = append(out, c)
		}
	}
	return out, nil
}

// Due is the Contributions prefill for a profile's check-in in month (YYYY-MM): active sip and debt
// commitments due that month, summed per account.
func (s *Service) Due(ctx context.Context, profile models.ID, month string) ([]models.Contribution, error) {
	scope, err := models.NewScope(profile)
	if err != nil {
		return nil, err
	}
	all, err := s.store.ListCommitments(ctx, scope)
	if err != nil {
		return nil, err
	}
	var out []models.Contribution
	idx := map[models.ID]int{}
	for _, c := range all {
		if !c.Active || (c.Type != "sip" && c.Type != "debt") || !dueIn(c, month) {
			continue
		}
		if i, ok := idx[c.AccountID]; ok {
			out[i].Amount += c.Amount
			continue
		}
		idx[c.AccountID] = len(out)
		out = append(out, models.Contribution{AccountID: c.AccountID, Amount: c.Amount})
	}
	return out, nil
}

func dueIn(c models.Commitment, month string) bool {
	switch {
	case c.Payment == "one-time":
		return c.DueOn == month
	case c.Frequency == "yearly":
		return len(month) == 7 && month[5:] == fmt.Sprintf("%02d", c.DueMonth)
	}
	return true
}
