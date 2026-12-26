// Package checkin saves monthly check-ins and works out their figures (D-025, D-035, D-040, D-043, D-057).
package checkin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

type Store interface {
	// CreateCheckin writes the check-in and all its lines in one transaction; ErrConflict if the
	// profile already has one in that month. c.Transactions are written (insert or update by ID)
	// and the drop IDs deleted in the same transaction (D-083).
	CreateCheckin(ctx context.Context, c models.Checkin, drop []models.ID, now time.Time) error
	// ReplaceCheckin swaps a check-in's content in one transaction, keeping its created_at;
	// transactions are saved and dropped as in CreateCheckin.
	ReplaceCheckin(ctx context.Context, c models.Checkin, drop []models.ID, now time.Time) error
	// DeleteCheckin leaves the profile's transactions alone (D-083).
	DeleteCheckin(ctx context.Context, id models.ID) error
	GetTransaction(ctx context.Context, id models.ID) (models.Transaction, error)
	SaveTransaction(ctx context.Context, t models.Transaction, now time.Time) error
	DeleteTransaction(ctx context.Context, id models.ID) error
	ListTransactions(ctx context.Context, scope models.Scope) ([]models.Transaction, error)
	GetCheckin(ctx context.Context, id models.ID) (models.Checkin, error)
	// ListCheckins returns full check-ins ordered by date; from/to are inclusive, "" = open.
	ListCheckins(ctx context.Context, scope models.Scope, from, to string) ([]models.Checkin, error)
	// PreviousCheckin is the profile's latest check-in dated before `before`, other than excludeID.
	PreviousCheckin(ctx context.Context, profile models.ID, before string, excludeID models.ID) (models.Checkin, error)
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
	ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error)
}

type CategoryReader interface {
	ListCategories(ctx context.Context, typ string, includeArchived bool) ([]models.Category, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type Packs interface{ Pack() models.Pack }

type Service struct {
	store      Store
	accounts   AccountReader
	categories CategoryReader
	profiles   ProfileReader
	packs      Packs
	clock      models.Clock
}

func New(s Store, a AccountReader, c CategoryReader, p ProfileReader, packs Packs, clk models.Clock) *Service {
	return &Service{s, a, c, p, packs, clk}
}

// View is a stored check-in with its figures against the previous one.
type View struct {
	models.Checkin
	Figures Figures
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// archivedBefore reports whether a was archived before the date (YYYY-MM-DD); archiving on the
// day itself still counts as active that day.
func archivedBefore(a models.Account, date string) bool {
	return a.Archived && a.ArchivedAt.UTC().Format("2006-01-02") < date
}

// validate checks a check-in's input and fills transaction IDs. Accounts must belong to the
// profile and not have been archived before the check-in date. Every account that was active
// on that date needs a balance.
func (s *Service) validate(ctx context.Context, in *models.Checkin) error {
	if _, err := time.Parse("2006-01-02", in.CheckedOn); err != nil {
		return invalid("date must be YYYY-MM-DD")
	}
	in.Note = strings.TrimSpace(in.Note)
	p, err := s.profiles.GetProfile(ctx, in.ProfileID)
	if err != nil {
		return err
	}
	if p.Archived {
		return invalid("profile %q is archived", p.Name)
	}

	if err := s.carryArchived(ctx, in); err != nil {
		return err
	}
	own := func(id models.ID) (models.Account, error) { return s.ownAccount(ctx, in.ProfileID, in.CheckedOn, id) }
	seen := map[models.ID]bool{}
	for _, b := range in.Balances {
		a, err := own(b.AccountID)
		if err != nil {
			return err
		}
		if b.Invested != nil && (*b.Invested < 0 || a.Class != "investment") {
			return invalid("invested must be zero or more, and only for an investment (%q)", a.Name)
		}
		if seen[b.AccountID] {
			return invalid("two balances for one account")
		}
		seen[b.AccountID] = true
	}

	if err := s.requireBalances(ctx, *in); err != nil {
		return err
	}

	catType, err := s.categoryTypes(ctx)
	if err != nil {
		return err
	}
	seen = map[models.ID]bool{}
	for _, l := range in.Income {
		if catType[l.CategoryID] != "income" || seen[l.CategoryID] {
			return invalid("income lines need a distinct, active income category")
		}
		if l.Amount < 0 {
			return invalid("income cannot be negative")
		}
		seen[l.CategoryID] = true
	}

	var kept []models.Contribution
	for _, c := range in.Contributions {
		if c.Amount == 0 { // an empty entry is not saved
			continue
		}
		a, err := own(c.AccountID)
		if err != nil {
			return err
		}
		if a.Class != "investment" && a.Class != "loan" {
			return invalid("%q is a %s account; contributions go to investments or loans", a.Name, a.Class)
		}
		if c.Amount < 0 {
			return invalid("contribution to %q cannot be negative", a.Name)
		}
		if _, err := time.Parse("2006-01-02", c.PaidOn); err != nil || c.PaidOn > in.CheckedOn {
			return invalid("contribution to %q must be dated on or before the check-in (%s)", a.Name, in.CheckedOn)
		}
		c.ID = models.NewID()
		kept = append(kept, c)
	}
	in.Contributions = kept

	base := s.packs.Pack().BaseCurrency
	cur := map[models.Currency]bool{}
	for _, r := range in.FXRates {
		if r.RateMicros <= 0 || r.Currency == base || r.Currency == "" || cur[r.Currency] {
			return invalid("one positive rate per foreign currency")
		}
		cur[r.Currency] = true
	}

	for i := range in.Transactions {
		t := &in.Transactions[i]
		t.ProfileID = in.ProfileID
		if t.OccurredOn == "" { // a row typed in the form is dated the check-in date
			t.OccurredOn = in.CheckedOn
		}
		if err := s.checkTransaction(ctx, t, catType); err != nil {
			return err
		}
	}
	return nil
}

// ownAccount loads an account of the profile that was not archived before the date.
func (s *Service) ownAccount(ctx context.Context, profile models.ID, date string, id models.ID) (models.Account, error) {
	a, err := s.accounts.GetAccount(ctx, id)
	switch {
	case errors.Is(err, models.ErrNotFound):
		return a, invalid("unknown account")
	case err != nil:
		return a, err
	case a.ProfileID != profile:
		return a, invalid("account %q belongs to another profile", a.Name)
	case archivedBefore(a, date):
		return a, invalid("account %q is archived", a.Name)
	}
	return a, nil
}

// checkTransaction applies the D-040 kind and category rules to a transaction with its profile
// and date set, and gives it an ID: a posted ID of the same profile is kept (an update), anything
// else gets a new one.
func (s *Service) checkTransaction(ctx context.Context, t *models.Transaction, catType map[models.ID]string) error {
	if _, err := time.Parse("2006-01-02", t.OccurredOn); err != nil {
		return invalid("a transaction date must be YYYY-MM-DD")
	}
	own := func(id models.ID) (models.Account, error) { return s.ownAccount(ctx, t.ProfileID, t.OccurredOn, id) }
	switch {
	case t.FromAccountID != "" && t.ToAccountID == "": // expense
		from, err := own(t.FromAccountID)
		if err != nil {
			return err
		}
		if from.Class != "cash" {
			return invalid("an expense must be paid from a cash account, not %q (%s)", from.Name, from.Class)
		}
		if t.FromAmount <= 0 || t.ToAmount != 0 || catType[t.CategoryID] != "expense" {
			return invalid("an expense needs a positive amount and an expense category")
		}
	case t.FromAccountID != "" && t.ToAccountID != "": // withdrawal
		from, err := own(t.FromAccountID)
		if err != nil {
			return err
		}
		to, err := own(t.ToAccountID)
		if err != nil {
			return err
		}
		if (from.Class != "investment" && from.Class != "loan") || to.Class != "cash" || to.Nature != "asset" {
			return invalid("a withdrawal moves money from an investment or loan into a cash account")
		}
		if t.FromAmount <= 0 || t.ToAmount <= 0 || t.CategoryID != "" {
			return invalid("a withdrawal needs both amounts and no category")
		}
	default:
		return invalid("a transaction must be an expense or a withdrawal")
	}
	if t.ID != "" {
		old, err := s.store.GetTransaction(ctx, t.ID)
		switch {
		case err == nil && old.ProfileID != t.ProfileID:
			return invalid("unknown transaction")
		case err != nil && !errors.Is(err, models.ErrNotFound):
			return err
		case err != nil:
			t.ID = ""
		}
	}
	if t.ID == "" {
		t.ID = models.NewID()
	}
	return nil
}

// carryArchived adds a line for each account that is archived but still required on the date
// (archived on that very day), with its value from the profile's latest check-in, or 0. Active
// accounts without a line stay missing, so requireBalances still rejects them (D-134).
func (s *Service) carryArchived(ctx context.Context, in *models.Checkin) error {
	scope, err := models.NewScope(in.ProfileID)
	if err != nil {
		return err
	}
	rows, err := s.accounts.ListAccounts(ctx, scope, true)
	if err != nil {
		return err
	}
	given := map[models.ID]bool{}
	for _, b := range in.Balances {
		given[b.AccountID] = true
	}
	latest, err := s.LatestCheckin(ctx, in.ProfileID)
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		return err
	}
	for _, r := range rows {
		if !r.Archived || given[r.ID] || r.CreatedAt.UTC().Format("2006-01-02") > in.CheckedOn || r.ArchivedAt.UTC().Format("2006-01-02") != in.CheckedOn {
			continue
		}
		line := models.CheckinBalance{AccountID: r.ID}
		for _, b := range latest.Balances {
			if b.AccountID == r.ID {
				line = b
			}
		}
		in.Balances = append(in.Balances, models.CheckinBalance{AccountID: r.ID, Amount: line.Amount, Invested: line.Invested})
	}
	return nil
}

// requireBalances rejects a check-in that leaves out an account the profile had on that date
// (created by then and not archived before it); a missing balance would read as zero.
func (s *Service) requireBalances(ctx context.Context, in models.Checkin) error {
	scope, err := models.NewScope(in.ProfileID)
	if err != nil {
		return err
	}
	rows, err := s.accounts.ListAccounts(ctx, scope, true)
	if err != nil {
		return err
	}
	given := map[models.ID]bool{}
	for _, b := range in.Balances {
		given[b.AccountID] = true
	}
	var missing []string
	for _, r := range rows {
		if r.CreatedAt.UTC().Format("2006-01-02") <= in.CheckedOn && !archivedBefore(r.Account, in.CheckedOn) && !given[r.ID] {
			missing = append(missing, r.Name)
		}
	}
	if len(missing) > 0 {
		return invalid("missing balance for %s", strings.Join(missing, ", "))
	}
	return nil
}

// accountsOf loads every account the given check-ins mention, archived or not.
func (s *Service) accountsOf(ctx context.Context, cks ...*models.Checkin) (map[models.ID]models.Account, error) {
	out := map[models.ID]models.Account{}
	get := func(id models.ID) error {
		if _, ok := out[id]; id == "" || ok {
			return nil
		}
		a, err := s.accounts.GetAccount(ctx, id)
		out[id] = a
		return err
	}
	for _, c := range cks {
		if c == nil {
			continue
		}
		for _, b := range c.Balances {
			if err := get(b.AccountID); err != nil {
				return nil, err
			}
		}
		for _, x := range c.Contributions {
			if err := get(x.AccountID); err != nil {
				return nil, err
			}
		}
		for _, t := range c.Transactions {
			if err := get(t.FromAccountID); err != nil {
				return nil, err
			}
			if err := get(t.ToAccountID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// figuresOf compares c with the profile's previous check-in (never c itself).
func (s *Service) figuresOf(ctx context.Context, c models.Checkin) (Figures, error) {
	var prev *models.Checkin
	p, err := s.store.PreviousCheckin(ctx, c.ProfileID, c.CheckedOn, c.ID)
	if err == nil {
		prev = &p
	} else if !errors.Is(err, models.ErrNotFound) {
		return Figures{}, err
	}
	// Only the period counts (D-083), so a posted form previews what the saved check-in will show.
	var inPeriod []models.Transaction
	if prev != nil {
		for _, t := range c.Transactions {
			if t.OccurredOn == "" {
				t.OccurredOn = c.CheckedOn
			}
			if t.OccurredOn > prev.CheckedOn && t.OccurredOn <= c.CheckedOn {
				inPeriod = append(inPeriod, t)
			}
		}
	}
	c.Transactions = inPeriod
	accts, err := s.accountsOf(ctx, prev, &c)
	if err != nil {
		return Figures{}, err
	}
	return Compute(s.packs.Pack().BaseCurrency, accts, prev, c)
}

// Create saves a new check-in. One per profile per calendar month (ErrConflict).
func (s *Service) Create(ctx context.Context, in models.Checkin) (models.Checkin, error) {
	if err := s.validate(ctx, &in); err != nil {
		return models.Checkin{}, err
	}
	in.ID = models.NewID()
	drop, err := s.removed(ctx, in)
	if err != nil {
		return models.Checkin{}, err
	}
	return in, s.store.CreateCheckin(ctx, in, drop, s.clock.Now())
}

// removed checks the transactions the form says it dropped: they must be the profile's own.
// One that is already gone is skipped.
func (s *Service) removed(ctx context.Context, in models.Checkin) ([]models.ID, error) {
	var out []models.ID
	for _, id := range in.RemovedTransactions {
		t, err := s.store.GetTransaction(ctx, id)
		switch {
		case errors.Is(err, models.ErrNotFound):
		case err != nil:
			return nil, err
		case t.ProfileID != in.ProfileID:
			return nil, invalid("unknown transaction")
		default:
			out = append(out, id)
		}
	}
	return out, nil
}

// Edit replaces a check-in's content. Its profile cannot change.
func (s *Service) Edit(ctx context.Context, id models.ID, in models.Checkin) (models.Checkin, error) {
	old, err := s.store.GetCheckin(ctx, id)
	if err != nil {
		return models.Checkin{}, err
	}
	if in.ProfileID != "" && in.ProfileID != old.ProfileID {
		return models.Checkin{}, invalid("a check-in cannot move to another profile")
	}
	in.ID, in.ProfileID = id, old.ProfileID
	if err := s.validate(ctx, &in); err != nil {
		return models.Checkin{}, err
	}
	drop, err := s.removed(ctx, in)
	if err != nil {
		return models.Checkin{}, err
	}
	return in, s.store.ReplaceCheckin(ctx, in, drop, s.clock.Now())
}

func (s *Service) Delete(ctx context.Context, id models.ID) error {
	return s.store.DeleteCheckin(ctx, id)
}

func (s *Service) viewOf(ctx context.Context, c models.Checkin) (View, error) {
	f, err := s.figuresOf(ctx, c)
	return View{c, f}, err
}

func (s *Service) Get(ctx context.Context, id models.ID) (View, error) {
	c, err := s.store.GetCheckin(ctx, id)
	if err != nil {
		return View{}, err
	}
	return s.viewOf(ctx, c)
}

// List returns the Scope's check-ins in date order with their figures.
func (s *Service) List(ctx context.Context, scope models.Scope, from, to string) ([]View, error) {
	cks, err := s.store.ListCheckins(ctx, scope, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(cks))
	for i, c := range cks {
		if out[i], err = s.viewOf(ctx, c); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Preview validates the input and computes its figures without saving (the live panel).
// Set in.ID when editing so the check-in is not compared with itself.
func (s *Service) Preview(ctx context.Context, in models.Checkin) (Figures, error) {
	if err := s.validate(ctx, &in); err != nil {
		return Figures{}, err
	}
	return s.figuresOf(ctx, in)
}

// LatestCheckin returns the profile's most recent check-in, or ErrNotFound.
func (s *Service) LatestCheckin(ctx context.Context, profile models.ID) (models.Checkin, error) {
	return s.store.PreviousCheckin(ctx, profile, "9999-12-31", "")
}

// PrefillLine is one account row of a new check-in form.
type PrefillLine struct {
	AccountID models.ID
	Amount    int64
	Invested  *int64 // last check-in's cost basis (D-064)
	New       bool   // added since the last check-in: opening value is 0 (D-043)
}

type Prefill struct {
	Balances          []PrefillLine
	Income            []models.IncomeLine
	LastContributions []models.Contribution // the last check-in's, for the "last" column only; amounts come from commitments (D-068)
}

// Prefill starts a new check-in from the profile's last one.
func (s *Service) Prefill(ctx context.Context, profile models.ID) (Prefill, error) {
	scope, err := models.NewScope(profile)
	if err != nil {
		return Prefill{}, err
	}
	rows, err := s.accounts.ListAccounts(ctx, scope, false)
	if err != nil {
		return Prefill{}, err
	}
	prev, err := s.store.PreviousCheckin(ctx, profile, "9999-12-31", "")
	hasPrev := err == nil
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		return Prefill{}, err
	}
	last := map[models.ID]models.CheckinBalance{}
	for _, b := range prev.Balances {
		last[b.AccountID] = b
	}
	p := Prefill{Income: prev.Income, LastContributions: prev.Contributions}
	for _, r := range rows {
		b, had := last[r.ID]
		p.Balances = append(p.Balances, PrefillLine{AccountID: r.ID, Amount: b.Amount, Invested: b.Invested, New: hasPrev && !had})
	}
	return p, nil
}

// Pending is the profile's transactions dated after its latest check-in (all of them if it has none).
func (s *Service) Pending(ctx context.Context, profile models.ID) ([]models.Transaction, error) {
	scope, err := models.NewScope(profile)
	if err != nil {
		return nil, err
	}
	all, err := s.store.ListTransactions(ctx, scope)
	if err != nil {
		return nil, err
	}
	last := ""
	if c, err := s.LatestCheckin(ctx, profile); err == nil {
		last = c.CheckedOn
	} else if !errors.Is(err, models.ErrNotFound) {
		return nil, err
	}
	var out []models.Transaction
	for _, t := range all {
		if t.OccurredOn > last {
			out = append(out, t)
		}
	}
	return out, nil
}

// SetBalance writes one account's value into its owner's check-in for the clock's month (D-134).
// With none this month, one is created dated today from the Prefill balances and the latest FX
// rates; otherwise only this account's line changes and the date moves to today. Accounts the
// check-in lacks open at their prefill value. Validation is Create's and Edit's.
func (s *Service) SetBalance(ctx context.Context, accountID models.ID, amount int64, invested *int64) error {
	a, err := s.accounts.GetAccount(ctx, accountID)
	if err != nil {
		return err
	}
	today := s.clock.Now().Format("2006-01-02")
	c := models.Checkin{ProfileID: a.ProfileID, CheckedOn: today}
	latest, err := s.LatestCheckin(ctx, a.ProfileID)
	found := err == nil
	if err != nil && !errors.Is(err, models.ErrNotFound) {
		return err
	}
	thisMonth := found && latest.CheckedOn[:7] == today[:7]
	if thisMonth {
		c = latest
		c.CheckedOn = today
	} else {
		c.FXRates = latest.FXRates
	}
	has := map[models.ID]bool{}
	for i, b := range c.Balances {
		if b.AccountID == accountID {
			c.Balances[i].Amount, c.Balances[i].Invested = amount, invested
		}
		has[b.AccountID] = true
	}
	p, err := s.Prefill(ctx, a.ProfileID)
	if err != nil {
		return err
	}
	for _, l := range p.Balances {
		switch {
		case l.AccountID == accountID && !has[accountID]:
			c.Balances = append(c.Balances, models.CheckinBalance{AccountID: accountID, Amount: amount, Invested: invested})
		case !has[l.AccountID] && l.AccountID != accountID:
			c.Balances = append(c.Balances, models.CheckinBalance{AccountID: l.AccountID, Amount: l.Amount, Invested: l.Invested})
		}
	}
	if thisMonth {
		_, err = s.Edit(ctx, latest.ID, c)
	} else {
		_, err = s.Create(ctx, c)
	}
	return err
}
