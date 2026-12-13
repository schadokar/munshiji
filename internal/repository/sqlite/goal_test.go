package sqlite

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/goal"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// goalEnv adds the emergency-fund fixture: Sir's FD1 and a liquid fund, Maya's SBI savings.
type goalEnv struct {
	*ckEnv
	svc *goal.Service
}

func newGoalEnv(t *testing.T) *goalEnv {
	t.Helper()
	c := newCkEnv(t)
	c.acc["liquid"] = c.add(t, ledger.CreateAccountInput{ProfileID: c.sir.ID, Name: "liquid", Kind: "mutual_fund", ParentID: c.acc["zer"]}).ID
	g := &goalEnv{ckEnv: c}
	g.svc = goal.New(NewGoalStore(c.db), NewLedgerStore(c.db), NewProfileStore(c.db), c.svc, c.packs, c.clk)
	return g
}

// checkins gives Sir FD1 4,00,000 and liquid 3,00,000, and Maya SBI 2,00,000 (every account needs a balance).
func (g *goalEnv) checkins(t *testing.T) {
	t.Helper()
	g.create(t, models.Checkin{ProfileID: g.sir.ID, CheckedOn: "2027-01-31", Balances: g.bal(
		"hdfc", int64(100000), "card", int64(0), "fd1", int64(400000), "zer", int64(0), "ppfas", int64(0),
		"loan", int64(0), "lent", int64(0), "liquid", int64(300000))})
	g.create(t, models.Checkin{ProfileID: g.maya.ID, CheckedOn: "2027-01-31", Balances: g.bal("sbi", int64(200000))})
}

func (g *goalEnv) emergency(t *testing.T) models.Goal {
	t.Helper()
	got, err := g.svc.CreateGoal(context.Background(), goal.Input{
		Name: "Emergency fund", TargetAmount: rupees(1000000), Members: []models.ID{g.sir.ID, g.maya.ID},
		Allocations: []models.Allocation{{AccountID: g.acc["fd1"], ShareBP: 5000}, {AccountID: g.acc["liquid"], ShareBP: 10000}, {AccountID: g.acc["sbi"], ShareBP: 5000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (g *goalEnv) personal(t *testing.T, name string, share int64) (models.Goal, error) {
	t.Helper()
	return g.svc.CreateGoal(context.Background(), goal.Input{Name: name, TargetAmount: rupees(100000), Members: []models.ID{g.sir.ID},
		Allocations: []models.Allocation{{AccountID: g.acc["fd1"], ShareBP: share}}})
}

func TestGoal_T9_01_MembersAndTarget(t *testing.T) {
	g := newGoalEnv(t)
	ctx := context.Background()
	base := goal.Input{Name: "House", TargetAmount: rupees(500000), Members: []models.ID{g.sir.ID}}
	if _, err := g.svc.CreateGoal(ctx, base); err != nil {
		t.Fatalf("valid goal without allocations: %v", err)
	}
	bad := map[string]func(*goal.Input){
		"no members":       func(in *goal.Input) { in.Members = nil },
		"zero target":      func(in *goal.Input) { in.TargetAmount = 0 },
		"negative target":  func(in *goal.Input) { in.TargetAmount = -1 },
		"blank name":       func(in *goal.Input) { in.Name = "  " },
		"bad date":         func(in *goal.Input) { in.TargetOn = "next year" },
		"duplicate member": func(in *goal.Input) { in.Members = []models.ID{g.sir.ID, g.sir.ID} },
		"unknown member":   func(in *goal.Input) { in.Members = []models.ID{"nope"} },
	}
	for name, edit := range bad {
		in := base
		edit(&in)
		if _, err := g.svc.CreateGoal(ctx, in); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	g.hh.ArchiveProfile(ctx, g.maya.ID)
	in := base
	in.Members = []models.ID{g.maya.ID}
	if _, err := g.svc.CreateGoal(ctx, in); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("archived member: %v", err)
	}
}

func TestGoal_T9_02_EligibleAccounts(t *testing.T) {
	g := newGoalEnv(t)
	ctx := context.Background()
	try := func(account models.ID, members ...models.ID) error {
		_, err := g.svc.CreateGoal(ctx, goal.Input{Name: "G", TargetAmount: 100, Members: members,
			Allocations: []models.Allocation{{AccountID: account, ShareBP: 1000}}})
		return err
	}
	for _, ok := range []string{"hdfc", "fd1", "ppfas"} {
		if err := try(g.acc[ok], g.sir.ID); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for name, id := range map[string]models.ID{"loan": g.acc["loan"], "receivable": g.acc["lent"], "credit card": g.acc["card"], "brokerage": g.acc["zer"], "unknown": "nope"} {
		if err := try(id, g.sir.ID); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := try(g.acc["sbi"], g.sir.ID); !errors.Is(err, models.ErrInvalid) { // Maya's account, Sir's goal
		t.Errorf("non-member's account: %v", err)
	}
	if err := try(g.acc["sbi"], g.sir.ID, g.maya.ID); err != nil {
		t.Errorf("member's account on a shared goal: %v", err)
	}
	g.led.ArchiveAccount(ctx, g.acc["hdfc"])
	if err := try(g.acc["hdfc"], g.sir.ID); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("archived account: %v", err)
	}
	for _, share := range []int64{0, 10001, -5} {
		_, err := g.svc.CreateGoal(ctx, goal.Input{Name: "G", TargetAmount: 100, Members: []models.ID{g.sir.ID},
			Allocations: []models.Allocation{{AccountID: g.acc["fd1"], ShareBP: share}}})
		if !errors.Is(err, models.ErrInvalid) {
			t.Errorf("share %d: %v", share, err)
		}
	}
}

func TestGoal_T9_03_CapPerAccount(t *testing.T) {
	g := newGoalEnv(t)
	a, err := g.personal(t, "A", 6000)
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.personal(t, "B", 4100)
	if !errors.Is(err, models.ErrConflict) || !strings.Contains(err.Error(), "fd1") || !strings.Contains(err.Error(), "40%") {
		t.Fatalf("60%% + 41%%: %v", err)
	}
	if _, err := g.personal(t, "B", 4000); err != nil {
		t.Fatalf("60%% + 40%%: %v", err)
	}
	// editing A keeps its own share out of the sum, but not past the others'
	in := goal.Input{Name: "A", TargetAmount: rupees(100000), Members: []models.ID{g.sir.ID}, Allocations: []models.Allocation{{AccountID: g.acc["fd1"], ShareBP: 6000}}}
	if _, err := g.svc.EditGoal(context.Background(), a.ID, in); err != nil {
		t.Fatalf("edit A unchanged: %v", err)
	}
	in.Allocations[0].ShareBP = 6100
	if _, err := g.svc.EditGoal(context.Background(), a.ID, in); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("edit A to 61%%: %v", err)
	}
}

func TestGoal_T9_04_ArchivedGoalsDoNotCount(t *testing.T) {
	g := newGoalEnv(t)
	ctx := context.Background()
	a, _ := g.personal(t, "A", 6000)
	if err := g.svc.ArchiveGoal(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.personal(t, "B", 10000); err != nil {
		t.Fatalf("B at 100%% while A is archived: %v", err)
	}
	if err := g.svc.UnarchiveGoal(ctx, a.ID); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("unarchive over the cap: %v", err)
	}
	if err := g.svc.ArchiveGoal(ctx, "nope"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("unknown goal: %v", err)
	}
}

func TestGoal_T9_05_RemovingMemberRemovesTheirAllocations(t *testing.T) {
	g := newGoalEnv(t)
	ctx := context.Background()
	e := g.emergency(t)
	if err := g.svc.RemoveMember(ctx, e.ID, g.maya.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	g.db.QueryRow(`SELECT count(*) FROM goal_allocations WHERE goal_id = ? AND account_id = ?`, e.ID, g.acc["sbi"]).Scan(&n)
	if n != 0 {
		t.Fatal("Maya's allocation survived")
	}
	got, _ := g.svc.GetGoal(ctx, e.ID)
	if len(got.Members) != 1 || len(got.Allocations) != 2 {
		t.Fatalf("goal = %+v", got)
	}
	if err := g.svc.RemoveMember(ctx, e.ID, g.sir.ID); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("removing the last member: %v", err)
	}
	if err := g.svc.RemoveMember(ctx, e.ID, g.maya.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("removing a non-member: %v", err)
	}
}

func TestGoal_T9_06_Progress(t *testing.T) {
	g := newGoalEnv(t)
	g.checkins(t)
	e := g.emergency(t)
	p, err := g.svc.Progress(context.Background(), e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Current != rupees(600000) || p.PercentBP != 6000 || p.Achieved || p.Left != rupees(400000) {
		t.Fatalf("progress = %+v", p)
	}
	byMember := map[models.ID]int64{}
	for _, m := range p.Members {
		byMember[m.ProfileID] = m.Amount
	}
	if byMember[g.sir.ID] != rupees(500000) || byMember[g.maya.ID] != rupees(100000) {
		t.Fatalf("members = %+v", p.Members)
	}
	if len(p.Funding) != 3 {
		t.Fatalf("funding = %+v", p.Funding)
	}
}

func TestGoal_NoCheckinIsFlaggedAndZero(t *testing.T) {
	g := newGoalEnv(t)
	e := g.emergency(t) // nobody has checked in yet
	p, err := g.svc.Progress(context.Background(), e.ID)
	if err != nil || p.Current != 0 {
		t.Fatalf("progress = %+v, %v", p, err)
	}
	for _, f := range p.Funding {
		if !f.NoValue {
			t.Errorf("%s not flagged", f.AccountName)
		}
	}
}

func TestGoal_T9_07_NeededPerMonth(t *testing.T) {
	g := newGoalEnv(t)
	g.checkins(t) // the fake clock reads 2026-01-01
	ctx := context.Background()
	for _, tc := range []struct {
		on      string
		months  int
		needed  int64
		overdue bool
	}{
		{"2027-09-01", 20, rupees(20000), false},
		{"2027-09-15", 21, 1_904_800, false}, // 4,00,000 / 21 = 19,047.62, rounded up to the rupee (odd value on purpose)
		{"2026-01-01", 1, rupees(400000), false},
		{"2025-12-01", 0, 0, true},
	} {
		in := goal.Input{Name: "G", TargetAmount: rupees(1000000), TargetOn: tc.on, Members: []models.ID{g.sir.ID, g.maya.ID},
			Allocations: []models.Allocation{{AccountID: g.acc["fd1"], ShareBP: 5000}, {AccountID: g.acc["liquid"], ShareBP: 10000}, {AccountID: g.acc["sbi"], ShareBP: 5000}}}
		created, err := g.svc.CreateGoal(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := g.svc.Progress(ctx, created.ID)
		if p.MonthsLeft != tc.months || p.NeededPerMonth != tc.needed || p.Overdue != tc.overdue || !p.HasDate {
			t.Errorf("%s: %+v", tc.on, p)
		}
		g.svc.ArchiveGoal(ctx, created.ID) // free the shares for the next case
	}
	e := g.emergency(t) // no date: only the amount left
	p, _ := g.svc.Progress(ctx, e.ID)
	if p.HasDate || p.NeededPerMonth != 0 || p.Left != rupees(400000) {
		t.Fatalf("no date: %+v", p)
	}
}

func TestGoal_T9_08_Achieved(t *testing.T) {
	g := newGoalEnv(t)
	g.checkins(t)
	ctx := context.Background()
	e := g.emergency(t)
	in := goal.Input{Name: "Emergency fund", TargetAmount: rupees(600000), Members: e.Members, Allocations: e.Allocations}
	if _, err := g.svc.EditGoal(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	p, _ := g.svc.Progress(ctx, e.ID)
	if !p.Achieved || p.Left != 0 || p.NeededPerMonth != 0 || p.PercentBP != 10000 {
		t.Fatalf("at target: %+v", p)
	}
	in.TargetAmount = rupees(500000)
	g.svc.EditGoal(ctx, e.ID, in)
	if p, _ = g.svc.Progress(ctx, e.ID); !p.Achieved || p.PercentBP != 12000 {
		t.Fatalf("over target: %+v", p)
	}
}

func TestGoal_ListAndOptions(t *testing.T) {
	g := newGoalEnv(t)
	g.checkins(t)
	ctx := context.Background()
	mine, _ := g.personal(t, "Sir only", 3000)
	e := g.emergency(t)
	_ = mine

	sir, _ := g.hh.Profile(ctx, g.sir.ID)
	maya, _ := g.hh.Profile(ctx, g.maya.ID)
	if l, _ := g.svc.ListGoals(ctx, sir, false); len(l) != 2 {
		t.Fatalf("sir sees %d goals", len(l))
	}
	l, _ := g.svc.ListGoals(ctx, maya, false)
	if len(l) != 1 || l[0].Goal.ID != e.ID {
		t.Fatalf("maya sees %+v", l)
	}
	g.svc.ArchiveGoal(ctx, e.ID)
	if l, _ := g.svc.ListGoals(ctx, maya, false); len(l) != 0 {
		t.Fatal("archived goal listed")
	}
	if l, _ := g.svc.ListGoals(ctx, maya, true); len(l) != 1 {
		t.Fatal("archived goal hidden with includeArchived")
	}

	g.svc.UnarchiveGoal(ctx, e.ID)
	free := func(goalID models.ID, account string) int64 {
		opts, err := g.svc.AllocationOptions(ctx, goalID, []models.ID{g.sir.ID, g.maya.ID})
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range opts {
			if o.Account.ID == g.acc[account] {
				return o.FreeBP
			}
		}
		t.Fatalf("%s not offered", account)
		return 0
	}
	// fd1: Sir-only goal 30% + Emergency 50% = 80% used
	if got := free("", "fd1"); got != 2000 {
		t.Errorf("free for a new goal = %d", got)
	}
	if got := free(e.ID, "fd1"); got != 7000 { // the goal's own 50% is not "used by others"
		t.Errorf("free while editing Emergency = %d", got)
	}
	opts, _ := g.svc.AllocationOptions(ctx, "", []models.ID{g.sir.ID})
	for _, o := range opts {
		if o.Account.Class == "loan" || o.Account.Class == "receivable" || o.Account.Nature == "liability" || o.Account.ProfileID != g.sir.ID {
			t.Errorf("ineligible option %+v", o.Account)
		}
	}
}

// T-33.1, T-33.2, T-33.6: the milestone is stored, validated, and kept below the target.
func TestGoal_T33_MilestoneRules(t *testing.T) {
	g := newGoalEnv(t)
	ctx := context.Background()
	e := g.emergency(t)
	if e.Milestone != 0 {
		t.Fatalf("no milestone given, got %d", e.Milestone)
	}
	in := goal.Input{Name: e.Name, TargetAmount: e.TargetAmount, Milestone: rupees(300000), Members: e.Members, Allocations: e.Allocations}
	if _, err := g.svc.EditGoal(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.svc.GetGoal(ctx, e.ID); got.Milestone != rupees(300000) {
		t.Fatalf("stored milestone = %d", got.Milestone)
	}
	for _, bad := range []int64{-rupees(100), rupees(1000000), rupees(1200000)} { // negative, equal to the target, above it
		in.Milestone = bad
		if _, err := g.svc.EditGoal(ctx, e.ID, in); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("milestone %d: err = %v", bad, err)
		}
	}
	in.Milestone = rupees(300000)
	in.TargetAmount = rupees(300000) // lowering the target to the milestone
	if _, err := g.svc.EditGoal(ctx, e.ID, in); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("target = milestone: err = %v", err)
	}
	in.TargetAmount = rupees(1200000) // raising it, then clearing the milestone
	if _, err := g.svc.EditGoal(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	in.Milestone = 0
	if _, err := g.svc.EditGoal(ctx, e.ID, in); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.svc.GetGoal(ctx, e.ID); got.Milestone != 0 {
		t.Fatalf("cleared milestone = %d", got.Milestone)
	}
}

// T-33.4: reached at or above the milestone, independent of achieved.
func TestGoal_T33_MilestoneReached(t *testing.T) {
	g := newGoalEnv(t)
	g.checkins(t) // progress 6,00,000
	ctx := context.Background()
	e := g.emergency(t)
	in := goal.Input{Name: e.Name, TargetAmount: e.TargetAmount, Members: e.Members, Allocations: e.Allocations}
	for milestone, want := range map[int64]bool{0: false, rupees(800000): false, rupees(600000): true, rupees(300000): true} {
		in.Milestone = milestone
		if _, err := g.svc.EditGoal(ctx, e.ID, in); err != nil {
			t.Fatal(err)
		}
		p, _ := g.svc.Progress(ctx, e.ID)
		if p.MilestoneHit != want || p.Achieved {
			t.Errorf("milestone %d: hit=%v achieved=%v", milestone, p.MilestoneHit, p.Achieved)
		}
	}
}
