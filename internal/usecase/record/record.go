// Package record keeps the optional records on an account: buys, sells, down payment, fee, asset price (D-127).
package record

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

type Store interface {
	List(ctx context.Context, accountID models.ID) ([]models.Entry, error) // date order
	Add(ctx context.Context, e models.Entry, now time.Time) error
	Delete(ctx context.Context, accountID, id models.ID) error // ErrNotFound when missing
	// Replace drops the account's rows of one type and, when e is set, adds it, in one transaction.
	Replace(ctx context.Context, accountID models.ID, typ string, e *models.Entry, now time.Time) error
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
}

type Service struct {
	store    Store
	accounts AccountReader
	clock    models.Clock
}

func New(s Store, a AccountReader, clk models.Clock) *Service { return &Service{s, a, clk} }

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Types are the record types a kind may hold; none for the other kinds.
func Types(kind, class string) []string {
	switch {
	case class == "loan":
		return []string{"asset_price", "down_payment", "fee"}
	case kind == "gold" || kind == "digital_gold":
		return []string{"buy"}
	case slices.Contains([]string{"stock", "mutual_fund", "etf", "reit_invit", "sgb"}, kind):
		return []string{"buy", "sell"}
	}
	return nil
}

// account returns the account when it is in the Scope; anything else is not found.
func (s *Service) account(ctx context.Context, scope models.Scope, id models.ID) (models.Account, error) {
	a, err := s.accounts.GetAccount(ctx, id)
	if err != nil {
		return a, err
	}
	if !slices.Contains(scope.IDs(), a.ProfileID) {
		return a, fmt.Errorf("account: %w", models.ErrNotFound)
	}
	return a, nil
}

func (s *Service) List(ctx context.Context, scope models.Scope, accountID models.ID) ([]models.Entry, error) {
	if _, err := s.account(ctx, scope, accountID); err != nil {
		return nil, err
	}
	return s.store.List(ctx, accountID)
}

type Input struct {
	Type      string
	OnDate    string
	Amount    int64
	Quantity  int64
	UnitPrice int64
	Note      string
}

func (in Input) entry(accountID models.ID) models.Entry {
	return models.Entry{ID: models.NewID(), AccountID: accountID, OnDate: in.OnDate, Type: in.Type, Amount: in.Amount, Quantity: in.Quantity, UnitPrice: in.UnitPrice, Note: in.Note}
}

func (in Input) check(a models.Account) error {
	if !slices.Contains(Types(a.Kind, a.Class), in.Type) {
		return invalid("a %s record is not allowed on this account", in.Type)
	}
	if in.Amount <= 0 || in.Quantity < 0 || in.UnitPrice < 0 {
		return invalid("amount must be positive, quantity and price cannot be negative")
	}
	dated := in.Type != "asset_price" && in.Type != "fee"
	if _, err := time.Parse("2006-01-02", in.OnDate); dated && err != nil {
		return invalid("date must be YYYY-MM-DD")
	}
	return nil
}

// Add records a buy or sell on a holding.
func (s *Service) Add(ctx context.Context, scope models.Scope, accountID models.ID, in Input) error {
	a, err := s.account(ctx, scope, accountID)
	if err != nil {
		return err
	}
	if a.Class == "loan" {
		return invalid("a loan's records are saved with the account")
	}
	if err := in.check(a); err != nil {
		return err
	}
	return s.store.Add(ctx, in.entry(accountID), s.clock.Now())
}

func (s *Service) Delete(ctx context.Context, scope models.Scope, accountID, id models.ID) error {
	if _, err := s.account(ctx, scope, accountID); err != nil {
		return err
	}
	return s.store.Delete(ctx, accountID, id)
}

// LoanFields are the fixed records of a loan; an amount of 0 means no row.
type LoanFields struct {
	AssetPrice, DownPayment int64
	DownPaymentOn           string
	Fee                     int64
}

// SetLoanFields makes the loan's rows match the fields: one row per type, blank = deleted.
func (s *Service) SetLoanFields(ctx context.Context, scope models.Scope, accountID models.ID, f LoanFields) error {
	a, err := s.account(ctx, scope, accountID)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	for _, r := range []Input{{Type: "asset_price", Amount: f.AssetPrice}, {Type: "down_payment", Amount: f.DownPayment, OnDate: f.DownPaymentOn}, {Type: "fee", Amount: f.Fee}} {
		var e *models.Entry
		if r.Amount != 0 {
			if err := r.check(a); err != nil {
				return err
			}
			x := r.entry(accountID)
			e = &x
		}
		if err := s.store.Replace(ctx, accountID, r.Type, e, now); err != nil {
			return err
		}
	}
	return nil
}
