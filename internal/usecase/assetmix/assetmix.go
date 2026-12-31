// Package assetmix splits the Scope's money across asset classes (D-143): equity, international equity, debt, gold, cash
// and a derived Unclassified bucket. Classes come from the account's override, else the catalogue and the pack.
package assetmix

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

// Classes in display order. Unclassified is derived, never stored.
const (
	Equity       = "equity"
	IntlEquity   = "intl_equity"
	Debt         = "debt"
	Gold         = "gold"
	Cash         = "cash"
	Unclassified = "unclassified"
)

var (
	stored  = []string{Equity, IntlEquity, Debt, Gold, Cash}
	overrid = []string{"mutual_fund", "stock", "nps", "etf", "reit_invit", "sif", "pms", "aif"} // kinds that may carry an override
)

type Store interface {
	ListAssetMix(ctx context.Context, scope models.Scope) (map[models.ID][]models.AssetShare, error)
	// SetAssetMix replaces the account's rows; no shares clears them.
	SetAssetMix(ctx context.Context, accountID models.ID, shares []models.AssetShare) error
}

type Accounts interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
	ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error)
}

type Catalogue interface {
	Item(ctx context.Context, id string) (models.CatalogueItem, error)
}

// Checkins gives each check-in with its balances and rates (checkin.Service).
type Checkins interface {
	List(ctx context.Context, scope models.Scope, from, to string) ([]checkin.View, error)
}

type Packs interface {
	Pack() models.Pack
	Kind(id string) (models.Kind, error) // archived kinds too
}

type Service struct {
	store    Store
	accounts Accounts
	cat      Catalogue
	checkins Checkins
	packs    Packs
}

func New(s Store, a Accounts, c Catalogue, ck Checkins, p Packs) *Service {
	return &Service{s, a, c, ck, p}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Default is the class an account resolves to without an override: the fund's category, then its scheme type,
// then the pack kind's class (D-143). Unclassified when none applies.
func (s *Service) Default(ctx context.Context, a models.Account) (string, error) {
	pack := s.packs.Pack()
	if a.Kind == "mutual_fund" {
		if a.CatalogueItemID == "" {
			return Unclassified, nil
		}
		it, err := s.cat.Item(ctx, a.CatalogueItemID)
		if err != nil {
			return "", err
		}
		if c, ok := pack.MFCategories[it.Category]; ok && it.Category != "" {
			return c, nil
		}
		switch it.SchemeType {
		case "equity":
			return Equity, nil
		case "debt":
			return Debt, nil
		}
		return Unclassified, nil
	}
	if k, err := s.packs.Kind(a.Kind); err == nil && k.AssetClass != "" {
		return k.AssetClass, nil
	}
	return Unclassified, nil
}

// Class is the account's override ("" when none) and the class it resolves to without one, for the drawer.
func (s *Service) Class(ctx context.Context, a models.Account) (override, def string, err error) {
	scope, err := models.NewScope(a.ProfileID)
	if err != nil {
		return "", "", err
	}
	mix, err := s.store.ListAssetMix(ctx, scope)
	if err != nil {
		return "", "", err
	}
	if rows := mix[a.ID]; len(rows) > 0 {
		override = rows[0].AssetClass
	}
	def, err = s.Default(ctx, a)
	return override, def, err
}

// CanSet tells whether a kind may carry a class override.
func CanSet(kind string) bool { return slices.Contains(overrid, kind) }

// SetClass makes the account 100% one class. Only the kinds in overrid may be set; it replaces any earlier rows.
func (s *Service) SetClass(ctx context.Context, accountID models.ID, class string) error {
	return s.replace(ctx, accountID, []models.AssetShare{{AssetClass: class, ShareBP: 10000}})
}

// ClearClass goes back to the default class.
func (s *Service) ClearClass(ctx context.Context, accountID models.ID) error {
	return s.replace(ctx, accountID, nil)
}

func (s *Service) replace(ctx context.Context, accountID models.ID, shares []models.AssetShare) error {
	a, err := s.accounts.GetAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if !slices.Contains(overrid, a.Kind) {
		return invalid("a %s account has no class to set", a.Kind)
	}
	var sum int64
	for _, sh := range shares {
		if !slices.Contains(stored, sh.AssetClass) || sh.ShareBP <= 0 {
			return invalid("class %q with share %d", sh.AssetClass, sh.ShareBP)
		}
		sum += sh.ShareBP
	}
	if len(shares) > 0 && sum != 10000 {
		return invalid("class shares add up to %d, not 10000", sum)
	}
	return s.store.SetAssetMix(ctx, accountID, shares)
}

// Holding is part of an account's value that sits in one class.
type Holding struct {
	AccountID models.ID
	Name      string
	Kind      string
	Value     int64 // base currency, minor units
}

type Slice struct {
	Class    string
	Total    int64
	BP       int64 // of the counted total, rounded half up
	Accounts []Holding
}

// Distribution is the counted money by class: one slice per class in display order, Unclassified last.
type Distribution struct {
	Month   string // set by History
	Slices  []Slice
	Total   int64
	LeftOut int // foreign-currency accounts with no rate on their check-in
}

// Distribution reads each in-scope profile's latest check-in.
func (s *Service) Distribution(ctx context.Context, scope models.Scope) (Distribution, error) {
	views, err := s.checkins.List(ctx, scope, "", "")
	if err != nil {
		return Distribution{}, err
	}
	accts, err := s.load(ctx, scope, false)
	if err != nil {
		return Distribution{}, err
	}
	return s.build(accts, views, ""), nil
}

// History returns `months` distributions ending at endMonth (YYYY-MM), oldest first. Like report.NetWorthSeries, each
// profile counts at its latest check-in up to the month; today's classes apply to every month.
func (s *Service) History(ctx context.Context, scope models.Scope, endMonth string, months int) ([]Distribution, error) {
	end, err := time.Parse("2006-01", endMonth)
	if err != nil {
		return nil, invalid("month must be YYYY-MM")
	}
	if months < 1 || months > 240 {
		return nil, invalid("months must be 1-240")
	}
	views, err := s.checkins.List(ctx, scope, "", endMonth+"-31")
	if err != nil {
		return nil, err
	}
	accts, err := s.load(ctx, scope, true) // archived accounts still count in the months they had a balance
	if err != nil {
		return nil, err
	}
	out := make([]Distribution, months)
	for i := range out {
		m := end.AddDate(0, i-(months-1), 0).Format("2006-01")
		out[i] = s.build(accts, views, m)
		out[i].Month = m
	}
	return out, nil
}

// counted is an asset account that counts, with the class shares it resolved to.
type counted struct {
	models.Account
	shares []models.AssetShare
}

// load resolves every counted account's classes once.
func (s *Service) load(ctx context.Context, scope models.Scope, includeArchived bool) ([]counted, error) {
	rows, err := s.accounts.ListAccounts(ctx, scope, includeArchived)
	if err != nil {
		return nil, err
	}
	mix, err := s.store.ListAssetMix(ctx, scope)
	if err != nil {
		return nil, err
	}
	var out []counted
	for _, a := range rows {
		if a.Nature != "asset" || a.Class == "receivable" {
			continue
		}
		shares := mix[a.ID]
		if len(shares) == 0 {
			c, err := s.Default(ctx, a.Account)
			if err != nil {
				return nil, err
			}
			shares = []models.AssetShare{{AssetClass: c, ShareBP: 10000}}
		}
		out = append(out, counted{a.Account, shares})
	}
	return out, nil
}

// build sums each account at its profile's latest view (dated up to month, when given; views are in date order).
func (s *Service) build(accts []counted, views []checkin.View, month string) Distribution {
	latest := map[models.ID]checkin.View{}
	for _, v := range views {
		if month == "" || v.CheckedOn[:7] <= month {
			latest[v.ProfileID] = v
		}
	}
	base := s.packs.Pack().BaseCurrency
	d := Distribution{}
	for _, c := range append(slices.Clone(stored), Unclassified) {
		d.Slices = append(d.Slices, Slice{Class: c})
	}
	for _, a := range accts {
		v, ok := latest[a.ProfileID]
		if !ok {
			continue
		}
		i := slices.IndexFunc(v.Balances, func(b models.CheckinBalance) bool { return b.AccountID == a.ID })
		if i < 0 {
			continue
		}
		m := models.Money{Minor: v.Balances[i].Amount, Currency: a.Currency}
		if a.Currency != base {
			var rate int64
			for _, r := range v.FXRates {
				if r.Currency == a.Currency {
					rate = r.RateMicros
				}
			}
			var err error
			if m, err = m.Convert(base, rate); err != nil { // no rate yet
				d.LeftOut++
				continue
			}
		}
		if m.Minor == 0 {
			continue
		}
		left := m.Minor
		for j, sh := range a.shares {
			part := m.Minor * sh.ShareBP / 10000
			if j == len(a.shares)-1 {
				part = left // the rounding remainder goes to the last row
			}
			left -= part
			sl := &d.Slices[slices.IndexFunc(d.Slices, func(x Slice) bool { return x.Class == sh.AssetClass })]
			sl.Total += part
			sl.Accounts = append(sl.Accounts, Holding{AccountID: a.ID, Name: a.Name, Kind: a.Kind, Value: part})
			d.Total += part
		}
	}
	for i := range d.Slices {
		if d.Total != 0 {
			d.Slices[i].BP = (d.Slices[i].Total*10000*2 + d.Total) / (d.Total * 2)
		}
	}
	return d
}
