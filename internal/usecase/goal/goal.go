// Package goal manages goals, their allocations and derived progress (D-034, D-047, D-051).
package goal

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/schadokar/munshiji/internal/models"
)

type Store interface {
	CreateGoal(ctx context.Context, g models.Goal, now time.Time) error  // goal, members, allocations in one transaction
	ReplaceGoal(ctx context.Context, g models.Goal, now time.Time) error // same, replacing the old ones
	GetGoal(ctx context.Context, id models.ID) (models.Goal, error)
	// ListGoals returns goals with any member in the Scope.
	ListGoals(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.Goal, error)
	SetArchived(ctx context.Context, id models.ID, archived bool, now time.Time) error
	// RemoveMember drops the member and their allocations in one transaction.
	RemoveMember(ctx context.Context, goalID, profileID models.ID) error
	// OtherShares is the account's share_bp summed over active goals other than excludeGoal.
	OtherShares(ctx context.Context, accountID, excludeGoal models.ID) (int64, error)
}

type AccountReader interface {
	GetAccount(ctx context.Context, id models.ID) (models.Account, error)
	ListAccounts(ctx context.Context, scope models.Scope, includeArchived bool) ([]models.AccountRow, error)
}

type ProfileReader interface {
	GetProfile(ctx context.Context, id models.ID) (models.Profile, error)
}

type Checkins interface {
	LatestCheckin(ctx context.Context, profile models.ID) (models.Checkin, error) // ErrNotFound if none
}

type Packs interface{ Pack() models.Pack }

type Service struct {
	store    Store
	accounts AccountReader
	profiles ProfileReader
	checkins Checkins
	packs    Packs
	clock    models.Clock
}

func New(s Store, a AccountReader, p ProfileReader, c Checkins, packs Packs, clk models.Clock) *Service {
	return &Service{s, a, p, c, packs, clk}
}

func invalid(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, models.ErrInvalid)...)
}

// Input is what the goal drawer saves.
type Input struct {
	Name         string
	TargetAmount int64
	TargetOn     string // optional
	Milestone    int64  // optional, 0 = none; above 0 and below the target
	Members      []models.ID
	Allocations  []models.Allocation
}

func percent(bp int64) string {
	if bp%100 == 0 {
		return fmt.Sprintf("%d%%", bp/100)
	}
	return fmt.Sprintf("%.2f%%", float64(bp)/100)
}

// eligible: an active asset account of cash or investment class (no loans, no receivables, D-047).
func eligible(a models.Account) bool {
	// brokerages hold the funds and stocks that fund goals; they are not funding accounts themselves (D-067)
	return !a.Archived && a.Nature == "asset" && (a.Class == "cash" || a.Class == "investment") && a.Kind != "brokerage"
}

// build validates the input into a Goal. checkCap is false for an archived goal, which holds no shares.
func (s *Service) build(ctx context.Context, id models.ID, in Input, checkCap bool) (models.Goal, error) {
	g := models.Goal{ID: id, Name: strings.TrimSpace(in.Name), TargetAmount: in.TargetAmount, TargetOn: in.TargetOn, Milestone: in.Milestone, Members: in.Members, Allocations: in.Allocations}
	if n := utf8.RuneCountInString(g.Name); n == 0 || n > 80 {
		return g, invalid("name must be 1-80 characters")
	}
	if g.TargetAmount <= 0 {
		return g, invalid("target must be positive")
	}
	if g.Milestone < 0 || g.Milestone != 0 && g.Milestone >= g.TargetAmount {
		return g, invalid("milestone must be above 0 and below the target")
	}
	if g.TargetOn != "" {
		if _, err := time.Parse("2006-01-02", g.TargetOn); err != nil {
			return g, invalid("target date must be YYYY-MM-DD")
		}
	}
	if len(g.Members) == 0 {
		return g, invalid("a goal needs at least one member")
	}
	member := map[models.ID]bool{}
	for _, m := range g.Members {
		p, err := s.profiles.GetProfile(ctx, m)
		if err != nil {
			return g, err
		}
		if p.Archived || member[m] {
			return g, invalid("members must be distinct, active profiles")
		}
		member[m] = true
	}
	seen := map[models.ID]bool{}
	for _, al := range g.Allocations {
		a, err := s.accounts.GetAccount(ctx, al.AccountID)
		if errors.Is(err, models.ErrNotFound) {
			return g, invalid("unknown account")
		} else if err != nil {
			return g, err
		}
		switch {
		case !member[a.ProfileID]:
			return g, invalid("account %q does not belong to a member", a.Name)
		case !eligible(a):
			return g, invalid("account %q cannot fund a goal (needs an active cash or investment asset)", a.Name)
		case al.ShareBP < 1 || al.ShareBP > 10000:
			return g, invalid("share of %q must be between 0.01%% and 100%%", a.Name)
		case seen[a.ID]:
			return g, invalid("account %q is allocated twice", a.Name)
		}
		seen[a.ID] = true
		if checkCap {
			if err := s.checkCap(ctx, a, al.ShareBP, id); err != nil {
				return g, err
			}
		}
	}
	return g, nil
}

// checkCap: the account's shares over active goals, this one included, may not pass 100%.
func (s *Service) checkCap(ctx context.Context, a models.Account, share int64, goalID models.ID) error {
	used, err := s.store.OtherShares(ctx, a.ID, goalID)
	if err != nil {
		return err
	}
	if used+share > 10000 {
		return fmt.Errorf("account %q: only %s is still free, other goals use %s: %w", a.Name, percent(10000-used), percent(used), models.ErrConflict)
	}
	return nil
}

func (s *Service) CreateGoal(ctx context.Context, in Input) (models.Goal, error) {
	g, err := s.build(ctx, models.NewID(), in, true)
	if err != nil {
		return g, err
	}
	return g, s.store.CreateGoal(ctx, g, s.clock.Now())
}

// EditGoal replaces name, target, date, members and allocations. Use RemoveMember to drop a member together with their allocations.
func (s *Service) EditGoal(ctx context.Context, id models.ID, in Input) (models.Goal, error) {
	old, err := s.store.GetGoal(ctx, id)
	if err != nil {
		return models.Goal{}, err
	}
	g, err := s.build(ctx, id, in, !old.Archived)
	if err != nil {
		return g, err
	}
	g.Archived = old.Archived
	return g, s.store.ReplaceGoal(ctx, g, s.clock.Now())
}

func (s *Service) GetGoal(ctx context.Context, id models.ID) (models.Goal, error) {
	return s.store.GetGoal(ctx, id)
}

func (s *Service) ArchiveGoal(ctx context.Context, id models.ID) error {
	return s.store.SetArchived(ctx, id, true, s.clock.Now())
}

// UnarchiveGoal re-checks the 100% cap, since its shares count again.
func (s *Service) UnarchiveGoal(ctx context.Context, id models.ID) error {
	g, err := s.store.GetGoal(ctx, id)
	if err != nil {
		return err
	}
	for _, al := range g.Allocations {
		a, err := s.accounts.GetAccount(ctx, al.AccountID)
		if err != nil {
			return err
		}
		if err := s.checkCap(ctx, a, al.ShareBP, id); err != nil {
			return err
		}
	}
	return s.store.SetArchived(ctx, id, false, s.clock.Now())
}

// RemoveMember removes a member and their allocations; the last member cannot be removed.
func (s *Service) RemoveMember(ctx context.Context, goalID, profileID models.ID) error {
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return err
	}
	if len(g.Members) == 1 && g.Members[0] == profileID {
		return invalid("a goal needs at least one member")
	}
	return s.store.RemoveMember(ctx, goalID, profileID)
}

// Option is an account a goal could use, with how much of it other active goals leave free.
type Option struct {
	Account models.Account
	UsedBP  int64 // by other active goals
	FreeBP  int64
}

// AllocationOptions lists the members' eligible accounts for the goal drawer. goalID may be ""
// for a new goal; an existing goal's own share does not count as used.
func (s *Service) AllocationOptions(ctx context.Context, goalID models.ID, members []models.ID) ([]Option, error) {
	scope, err := models.NewScope(members...)
	if err != nil {
		return nil, err
	}
	rows, err := s.accounts.ListAccounts(ctx, scope, false)
	if err != nil {
		return nil, err
	}
	var out []Option
	for _, r := range rows {
		if !eligible(r.Account) {
			continue
		}
		used, err := s.store.OtherShares(ctx, r.ID, goalID)
		if err != nil {
			return nil, err
		}
		out = append(out, Option{Account: r.Account, UsedBP: used, FreeBP: 10000 - used})
	}
	return out, nil
}

// ---- progress ----

type Funding struct {
	AccountID   models.ID
	AccountName string
	ProfileID   models.ID
	ShareBP     int64
	Value       int64 // the account's whole value in base, at its owner's latest check-in
	Contributed int64 // Value x share
	NoValue     bool  // no check-in value yet: contributes 0
}

type MemberShare struct {
	ProfileID models.ID
	Amount    int64
}

type Progress struct {
	Goal           models.Goal
	Funding        []Funding
	Members        []MemberShare // each member's contribution, in goal order
	Current        int64
	PercentBP      int64 // Current / target, uncapped (10000 = 100%)
	Achieved       bool  // derived, never stored
	MilestoneHit   bool  // has a milestone and Current reached it (D-069)
	Left           int64
	HasDate        bool
	Overdue        bool  // the target date has passed
	MonthsLeft     int   // whole months from today, rounded up; at least 1 until the date passes
	NeededPerMonth int64 // Left / MonthsLeft, rounded up to the rupee; 0 without a date
}

// mulDiv returns v*n/d rounded half away from zero.
func mulDiv(v, n, d int64) int64 {
	x := new(big.Int).Mul(big.NewInt(v), big.NewInt(n))
	neg := x.Sign() < 0
	x.Abs(x)
	q, r := new(big.Int).QuoRem(x, big.NewInt(d), new(big.Int))
	if r.Lsh(r, 1).Cmp(big.NewInt(d)) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

// valueOf is the account's balance at its owner's latest check-in, in base currency.
func (s *Service) valueOf(ctx context.Context, a models.Account, latest map[models.ID]*models.Checkin) (int64, bool, error) {
	ck, ok := latest[a.ProfileID]
	if !ok {
		c, err := s.checkins.LatestCheckin(ctx, a.ProfileID)
		if errors.Is(err, models.ErrNotFound) {
			latest[a.ProfileID] = nil
			return 0, false, nil
		} else if err != nil {
			return 0, false, err
		}
		ck = &c
		latest[a.ProfileID] = ck
	}
	if ck == nil {
		return 0, false, nil
	}
	for _, b := range ck.Balances {
		if b.AccountID != a.ID {
			continue
		}
		m := models.Money{Minor: b.Amount, Currency: a.Currency}
		if base := s.packs.Pack().BaseCurrency; a.Currency != base {
			var rate int64
			for _, r := range ck.FXRates {
				if r.Currency == a.Currency {
					rate = r.RateMicros
				}
			}
			var err error
			if m, err = m.Convert(base, rate); err != nil {
				return 0, false, fmt.Errorf("account %q: no usable %s rate on the %s check-in: %w", a.Name, a.Currency, ck.CheckedOn, err)
			}
		}
		return m.Minor, true, nil
	}
	return 0, false, nil
}

func (s *Service) progress(ctx context.Context, g models.Goal, latest map[models.ID]*models.Checkin) (Progress, error) {
	p := Progress{Goal: g}
	byMember := map[models.ID]int64{}
	for _, al := range g.Allocations {
		a, err := s.accounts.GetAccount(ctx, al.AccountID)
		if err != nil {
			return p, err
		}
		v, ok, err := s.valueOf(ctx, a, latest)
		if err != nil {
			return p, err
		}
		f := Funding{AccountID: a.ID, AccountName: a.Name, ProfileID: a.ProfileID, ShareBP: al.ShareBP, Value: v, NoValue: !ok}
		f.Contributed = mulDiv(v, al.ShareBP, 10000)
		p.Funding = append(p.Funding, f)
		p.Current += f.Contributed
		byMember[a.ProfileID] += f.Contributed
	}
	for _, m := range g.Members {
		p.Members = append(p.Members, MemberShare{ProfileID: m, Amount: byMember[m]})
	}
	p.PercentBP = mulDiv(p.Current, 10000, g.TargetAmount)
	p.Achieved = p.Current >= g.TargetAmount
	p.MilestoneHit = g.Milestone > 0 && p.Current >= g.Milestone
	if !p.Achieved {
		p.Left = g.TargetAmount - p.Current
	}
	p.HasDate = g.TargetOn != ""
	if p.HasDate && !p.Achieved {
		p.MonthsLeft, p.Overdue = monthsUntil(s.clock.Now(), g.TargetOn)
		if !p.Overdue {
			per := (p.Left + int64(p.MonthsLeft) - 1) / int64(p.MonthsLeft)
			p.NeededPerMonth = (per + 99) / 100 * 100 // up to the rupee
		}
	}
	return p, nil
}

// monthsUntil counts whole months from today to the date, rounded up, at least 1; overdue if the date is before today.
func monthsUntil(now time.Time, target string) (months int, overdue bool) {
	t, _ := time.Parse("2006-01-02", target) // validated on save
	y, m, d := now.UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Before(today) {
		return 0, true
	}
	months = (t.Year()-y)*12 + int(t.Month()-m)
	if t.Day() > d {
		months++
	}
	return max(months, 1), false
}

func (s *Service) Progress(ctx context.Context, id models.ID) (Progress, error) {
	g, err := s.store.GetGoal(ctx, id)
	if err != nil {
		return Progress{}, err
	}
	return s.progress(ctx, g, map[models.ID]*models.Checkin{})
}

// ListGoals returns the goals any of whose members is in the Scope, each with its progress.
func (s *Service) ListGoals(ctx context.Context, scope models.Scope, includeArchived bool) ([]Progress, error) {
	goals, err := s.store.ListGoals(ctx, scope, includeArchived)
	if err != nil {
		return nil, err
	}
	latest := map[models.ID]*models.Checkin{}
	out := make([]Progress, len(goals))
	for i, g := range goals {
		if out[i], err = s.progress(ctx, g, latest); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Summary totals the Scope's active goals (D-129).
type Summary struct {
	Funded, Target int64 // Funded caps each goal at its target
	Pct            int
	PerMonth       int64 // sum of the cards' NeededPerMonth
	NoDate, Past   int   // goals the PerMonth leaves out
	Goals, Shared  int
	Unallocated    int64 // value of the Scope's eligible accounts that no active goal uses
}

func (s *Service) Summary(ctx context.Context, scope models.Scope) (Summary, error) {
	list, err := s.ListGoals(ctx, scope, false)
	if err != nil {
		return Summary{}, err
	}
	var sum Summary
	for _, p := range list {
		sum.Funded += min(p.Current, p.Goal.TargetAmount)
		sum.Target += p.Goal.TargetAmount
		sum.PerMonth += p.NeededPerMonth
		sum.Goals++
		if p.Achieved {
			// nothing needed, so nothing left out of PerMonth
		} else if !p.HasDate {
			sum.NoDate++
		} else if p.Overdue {
			sum.Past++
		}
		if len(p.Goal.Members) > 1 {
			sum.Shared++
		}
	}
	if sum.Target > 0 {
		sum.Pct = int(sum.Funded * 100 / sum.Target) // floored like the cards, so 99.9% is not 100%
	}
	rows, err := s.accounts.ListAccounts(ctx, scope, false)
	if err != nil {
		return Summary{}, err
	}
	latest := map[models.ID]*models.Checkin{}
	for _, r := range rows {
		if !eligible(r.Account) {
			continue
		}
		used, err := s.store.OtherShares(ctx, r.ID, "")
		if err != nil {
			return Summary{}, err
		}
		v, _, err := s.valueOf(ctx, r.Account, latest)
		if err != nil {
			return Summary{}, err
		}
		sum.Unallocated += mulDiv(v, 10000-used, 10000)
	}
	return sum, nil
}
