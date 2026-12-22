package handlers

import (
	"github.com/PuerkitoBio/goquery"
	"net/url"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/goal"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// summaryEnv is the T-77 setup: profiles A (sir) and B (priya), clock 2027-03-10.
// A: FD 4,00,000, Liquid fund 2,00,000, Savings 1,00,000, Money lent 50,000, a brokerage 70,000. B: Mutual fund 6,00,000.
// Mutual funds sit under a brokerage parent.
func summaryEnv(t *testing.T) (e *env, ids map[string]models.ID) {
	t.Helper()
	e = newEnv(t)
	if resp, _ := e.post("/setup", url.Values{"username": {"shubham"}, "password": {pw}, "confirm": {pw}}); resp.StatusCode != 303 {
		t.Fatalf("setup: %d", resp.StatusCode)
	}
	ps, _ := e.deps.Household.ListProfiles(e.t.Context(), false)
	e.sir = ps[0]
	var err error
	if e.priya, err = e.deps.Household.CreateProfile(e.t.Context(), "Priya"); err != nil {
		t.Fatal(err)
	}
	owner := map[string]models.Profile{"A": e.sir, "B": e.priya}
	ids = map[string]models.ID{}
	var a, b []models.CheckinBalance
	for _, x := range []struct {
		name, kind, who, parent string
		rs                      int64
	}{{"Brokerage", "brokerage", "A", "", 70000}, {"Brokerage B", "brokerage", "B", "", 0}, {"FD", "fixed_deposit", "A", "", 400000},
		{"Liquid fund", "mutual_fund", "A", "Brokerage", 200000}, {"Savings", "savings", "A", "", 100000},
		{"Money lent", "money_lent", "A", "", 50000}, {"Mutual fund", "mutual_fund", "B", "Brokerage B", 600000}} {
		acc, err := e.deps.Ledger.CreateAccount(e.t.Context(), ledger.CreateAccountInput{ProfileID: owner[x.who].ID, Name: x.name, Kind: x.kind, ParentID: ids[x.parent]})
		if err != nil {
			t.Fatalf("account %s: %v", x.name, err)
		}
		ids[x.name] = acc.ID
		bal := models.CheckinBalance{AccountID: acc.ID, Amount: rupees(x.rs)}
		if x.who == "A" {
			a = append(a, bal)
		} else {
			b = append(b, bal)
		}
	}
	for p, bal := range map[models.ID][]models.CheckinBalance{e.sir.ID: a, e.priya.ID: b} {
		if _, err := e.deps.Checkins.Create(e.t.Context(), models.Checkin{ProfileID: p, CheckedOn: "2027-02-28", Balances: bal}); err != nil {
			t.Fatal(err)
		}
	}
	both, one := []models.ID{e.sir.ID, e.priya.ID}, func(p models.Profile) []models.ID { return []models.ID{p.ID} }
	for _, g := range []struct {
		name   string
		target int64
		date   string
		who    []models.ID
		acc    string
		bp     int64
	}{{"Emergency", 500000, "", one(e.sir), "FD", 10000}, {"Car", 1000000, "2028-12-31", one(e.sir), "Savings", 5000},
		{"House", 2000000, "2030-12-31", both, "Mutual fund", 5000}, {"Trip", 400000, "2026-06-30", one(e.priya), "Mutual fund", 5000}} {
		al := []models.Allocation{{AccountID: ids[g.acc], ShareBP: g.bp}}
		if g.name == "Emergency" {
			al = append(al, models.Allocation{AccountID: ids["Liquid fund"], ShareBP: 10000})
		}
		if _, err := e.deps.Goals.CreateGoal(e.t.Context(), goalInput(g.name, rupees(g.target), g.date, g.who, al...)); err != nil {
			t.Fatalf("goal %s: %v", g.name, err)
		}
	}
	return e, ids
}

func (e *env) summary(who ...models.ID) goal.Summary {
	e.t.Helper()
	scope, err := models.NewScope(who...)
	if err != nil {
		e.t.Fatal(err)
	}
	s, err := e.deps.Goals.Summary(e.t.Context(), scope)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// T-77.1
func TestGoalSummary_T77_01_Household(t *testing.T) {
	e, _ := summaryEnv(t)
	s := e.summary(e.sir.ID, e.priya.ID)
	scope, _ := models.NewScope(e.sir.ID, e.priya.ID)
	list, _ := e.deps.Goals.ListGoals(t.Context(), scope, false)
	var perMonth int64
	for _, p := range list {
		perMonth += p.NeededPerMonth
	}
	want := goal.Summary{Funded: rupees(1150000), Target: rupees(3900000), Pct: 29, PerMonth: perMonth, NoDate: 0, Past: 1, Goals: 4, Shared: 1, Unallocated: rupees(50000)}
	if s != want || perMonth == 0 {
		t.Errorf("summary = %+v, want %+v", s, want)
	}
}

// T-77.2
func TestGoalSummary_T77_02_PerScope(t *testing.T) {
	e, _ := summaryEnv(t)
	a := e.summary(e.sir.ID)
	if a.Funded != rupees(850000) || a.Target != rupees(3500000) || a.Pct != 24 || a.Goals != 3 || a.Shared != 1 || a.Past != 0 || a.Unallocated != rupees(50000) {
		t.Errorf("A = %+v", a)
	}
	b := e.summary(e.priya.ID)
	if b.Funded != rupees(600000) || b.Target != rupees(2400000) || b.Pct != 25 || b.Past != 1 || b.Goals != 2 || b.Unallocated != 0 {
		t.Errorf("B = %+v", b)
	}
}

// T-77.3
func TestGoalSummary_T77_03_ArchivedAndEmpty(t *testing.T) {
	e, _ := summaryEnv(t)
	scope, _ := models.NewScope(e.sir.ID)
	list, _ := e.deps.Goals.ListGoals(t.Context(), scope, false)
	for _, p := range list {
		if p.Goal.Name == "Car" {
			e.deps.Goals.ArchiveGoal(t.Context(), p.Goal.ID)
		}
	}
	a := e.summary(e.sir.ID)
	if a.Goals != 2 || a.Target != rupees(2500000) || a.Unallocated != rupees(100000) {
		t.Errorf("A without Car = %+v", a)
	}
	both, _ := models.NewScope(e.sir.ID, e.priya.ID)
	all, _ := e.deps.Goals.ListGoals(t.Context(), both, false)
	for _, p := range all {
		e.deps.Goals.ArchiveGoal(t.Context(), p.Goal.ID)
	}
	e.get("/scope?to=household")
	if d, _ := e.page("/goals"); d.Find(`[data-testid=goal-summary]`).Length() != 0 {
		t.Error("summary card shown without active goals")
	}
}

// Odd values on purpose: the percentage floors like the cards, so ₹99,900 of ₹1,00,000 is 99%, not 100%.
func TestGoalSummary_PctFloors(t *testing.T) {
	e, ids := summaryEnv(t)
	scope, _ := models.NewScope(e.sir.ID)
	list, _ := e.deps.Goals.ListGoals(t.Context(), scope, false)
	for _, p := range list {
		e.deps.Goals.ArchiveGoal(t.Context(), p.Goal.ID)
	}
	if _, err := e.deps.Goals.CreateGoal(t.Context(), goalInput("Odd", rupees(100000), "", []models.ID{e.sir.ID}, models.Allocation{AccountID: ids["Savings"], ShareBP: 9990})); err != nil {
		t.Fatal(err)
	}
	if s := e.summary(e.sir.ID); s.Funded != rupees(99900) || s.Pct != 99 {
		t.Errorf("summary = %+v, want funded 99,900 and 99%%", s)
	}
}

// T-77.4
func TestGoalSummary_T77_04_Card(t *testing.T) {
	e, _ := summaryEnv(t)
	e.get("/scope?to=household")
	d, _ := e.page("/goals")
	if d.Find(`[data-testid=goal-summary]`).Length() != 1 {
		t.Fatal("no summary card")
	}
	if d.Find(`[data-testid=goal-summary] + .ggrid`).Length() != 1 {
		t.Error("card is not directly above the goal cards")
	}
	for id, want := range map[string]string{"sum-funded": "Funded ₹11.5 L of ₹39.0 L · 29%", "sum-goals": "Goals 4 1 shared", "sum-unalloc": "Unallocated ₹50,000 free in goal-eligible assets"} {
		var parts []string
		d.Find(`[data-testid=` + id + `] > div`).Each(func(_ int, x *goquery.Selection) { parts = append(parts, strings.TrimSpace(x.Text())) })
		got := strings.Join(parts, " ")
		if !strings.Contains(got, want) {
			t.Errorf("%s = %q, want it to contain %q", id, got, want)
		}
	}
	if got := text(d, `[data-testid=sum-monthly] .muted`); got != "1 past date not included" {
		t.Errorf("sum-monthly = %q", got)
	}
	if got := d.Find(`[data-testid=sum-funded] [title]`).First().AttrOr("title", ""); !strings.Contains(got, "11,50,000") {
		t.Errorf("funded title = %q", got)
	}
}
