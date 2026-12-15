package handlers

import (
	"os"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

// declaredVars lists the custom properties declared in app.css :root.
func declaredVars(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../../web/static/css/app.css")
	if err != nil {
		t.Fatal(err)
	}
	root := string(b)[strings.Index(string(b), ":root{"):]
	return root[:strings.Index(root, "}")]
}

// T-43.1 (amended by D-080): owner colours are shades of one blue; the band colours are declared.
func TestGoals_T43_01_Colours(t *testing.T) {
	for _, c := range []struct {
		i, n int
		want string
	}{{0, 3, "hsl(217 70% 30%)"}, {1, 3, "hsl(217 70% 50%)"}, {2, 3, "hsl(217 70% 70%)"}, {0, 1, "hsl(217 70% 45%)"}} {
		if got := string(view.OwnerColour(c.i, c.n)); got != c.want {
			t.Errorf("OwnerColour(%d, %d) = %q, want %q", c.i, c.n, got, c.want)
		}
	}
	root := declaredVars(t)
	for _, v := range []string{"--warn:", "--loans:", "--income:"} {
		if !strings.Contains(root, v) {
			t.Errorf("%s not declared in :root", v)
		}
	}
}

// T-43.2: one goal, no date, ₹50,000 of ₹10,00,000.
func TestGoals_T43_02_CardShell(t *testing.T) {
	e := newSeeded(t)
	g, err := e.deps.Goals.CreateGoal(e.t.Context(), goalInput("Car", rupees(1000000), "", []models.ID{e.sir.ID},
		models.Allocation{AccountID: e.acc["FD1"], ShareBP: 5000}))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/goals")
	if got := text(d, ".phead p"); got != "Progress from each owner's latest check-in" {
		t.Errorf("subtitle = %q", got)
	}
	card := d.Find(`[data-testid=goal-card]`)
	for _, a := range []string{"role", "tabindex", "hx-get"} {
		if _, ok := card.Attr(a); ok {
			t.Errorf("card has %s", a)
		}
	}
	if got := card.Find(`[data-testid=goal-edit]`).AttrOr("hx-get", ""); got != "/goals/drawer?id="+string(g.ID) {
		t.Errorf("edit hx-get = %q", got)
	}
	if !strings.Contains(card.Text(), "Target: No date set") {
		t.Errorf("footer: %q", card.Text())
	}
	if card.Find("svg.ic").Length() != 0 {
		t.Error("goal card has an icon")
	}
}

// sharedGoal is ₹1,00,000: Shubham's FD1 (₹1,00,000) at 20% and Priya's SBI Savings (₹30,000) at 100%.
func (e *env) sharedGoal(milestone int64, date string) models.Goal {
	e.t.Helper()
	if _, err := e.deps.Checkins.Create(e.t.Context(), models.Checkin{ProfileID: e.priya.ID, CheckedOn: "2027-02-28",
		Balances: []models.CheckinBalance{{AccountID: e.acc["SBI Savings"], Amount: rupees(30000)}}}); err != nil {
		e.t.Fatal(err)
	}
	in := goalInput("Trip", rupees(100000), date, []models.ID{e.sir.ID, e.priya.ID},
		models.Allocation{AccountID: e.acc["FD1"], ShareBP: 2000}, models.Allocation{AccountID: e.acc["SBI Savings"], ShareBP: 10000})
	in.Milestone = rupees(milestone)
	g, err := e.deps.Goals.CreateGoal(e.t.Context(), in)
	if err != nil {
		e.t.Fatal(err)
	}
	return g
}

// T-43.3, T-43.4
func TestGoals_T43_03_SharedBarChipsAccounts(t *testing.T) {
	e := newSeeded(t)
	e.sharedGoal(40000, "")
	d, _ := e.page("/goals")
	card := d.Find(`[data-testid=goal-card]`)
	if s := card.Find(".bar > i"); s.Length() != 1 || !strings.Contains(s.AttrOr("style", ""), "width:50.0%") || !strings.Contains(s.AttrOr("style", ""), "background:var(--warn)") {
		t.Errorf("bar = %d segments, style %q", s.Length(), s.AttrOr("style", ""))
	}
	txt := strings.Join(strings.Fields(card.Text()), " ")
	for _, want := range []string{"25% 50% 75% 100%", "₹50,000 left", "Shubham ₹20,000", "Priya ₹30,000"} {
		if !strings.Contains(txt, want) {
			t.Errorf("card lacks %q: %q", want, txt)
		}
	}
	if card.Find(".chip .dot").Length() != 2 {
		t.Error("each owner chip has a dot")
	}
	if !strings.Contains(card.Find(`[data-testid=milestone-mark]`).AttrOr("style", ""), "left:40.0%") {
		t.Error("milestone mark moved")
	}
	det := card.Find("details")
	sum := strings.Join(strings.Fields(det.Find("summary").Text()), " ")
	if _, open := det.Attr("open"); det.Length() != 1 || open || !strings.Contains(sum, "2 accounts") || !strings.Contains(sum, "₹50,000 total") {
		t.Errorf("details open=%v summary = %q", open, sum)
	}
	if det.Find(".alloc > div").Length() != 2 || det.Find(".pill").Length() != 0 || !strings.Contains(det.Find(".alloc").Text(), "20%") {
		t.Errorf("alloc rows = %q", det.Find(".alloc").Text())
	}

	e2 := newSeeded(t)
	if _, err := e2.deps.Goals.CreateGoal(e2.t.Context(), goalInput("Bare", rupees(100000), "", []models.ID{e2.sir.ID})); err != nil {
		t.Fatal(err)
	}
	d, _ = e2.page("/goals")
	if d.Find(`[data-testid=goal-card] details`).Length() != 0 || !strings.Contains(d.Find(`[data-testid=goal-card]`).Text(), "No linked accounts") {
		t.Error("a goal without accounts shows the muted row, no details")
	}
}

// T-43.5: the fake clock is 2027-03-10.
func TestGoals_T43_05_Pace(t *testing.T) {
	e := newSeeded(t)
	text1 := func() string {
		d, _ := e.page("/goals")
		return strings.Join(strings.Fields(d.Find(`[data-testid=goal-card]`).Text()), " ")
	}
	g, err := e.deps.Goals.CreateGoal(e.t.Context(), goalInput("Pace", rupees(120000), "2028-03-10", []models.ID{e.sir.ID}))
	if err != nil {
		t.Fatal(err)
	}
	if txt := text1(); !strings.Contains(txt, "₹10,000 / mo") || !strings.Contains(txt, "12 months") {
		t.Errorf("dated: %q", txt)
	}
	in := goalInput("Pace", rupees(120000), "2027-01-01", []models.ID{e.sir.ID})
	if _, err := e.deps.Goals.EditGoal(e.t.Context(), g.ID, in); err != nil {
		t.Fatal(err)
	}
	if txt := text1(); !strings.Contains(txt, "Target date passed") {
		t.Errorf("passed: %q", txt)
	}
	in.TargetOn = ""
	e.deps.Goals.EditGoal(e.t.Context(), g.ID, in)
	if d, _ := e.page("/goals"); d.Find(".pace").Length() != 0 {
		t.Error("no date, no pace block")
	}
	in.TargetAmount = rupees(1000) // FD1 at 100% is far over it
	in.Allocations = []models.Allocation{{AccountID: e.acc["FD1"], ShareBP: 10000}}
	e.deps.Goals.EditGoal(e.t.Context(), g.ID, in)
	d, _ := e.page("/goals")
	card := d.Find(`[data-testid=goal-card]`)
	if !strings.Contains(card.Text(), "achieved") || strings.Contains(card.Text(), "left") || card.Find(".pace").Length() != 0 {
		t.Errorf("achieved: %q", card.Text())
	}
}

// T-43.3 bands (D-080): 30% orange, 70% green, achieved green.
func TestGoals_T43_03_BarBands(t *testing.T) {
	e := newSeeded(t)
	g, err := e.deps.Goals.CreateGoal(e.t.Context(), goalInput("Band", rupees(1000000), "", []models.ID{e.sir.ID},
		models.Allocation{AccountID: e.acc["FD1"], ShareBP: 10000}, models.Allocation{AccountID: e.acc["HDFC Salary"], ShareBP: 10000}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		target int64
		want   string
	}{{1300000, "var(--loans)"}, {1000000, "var(--warn)"}, {550000, "var(--income)"}, {390000, "var(--income)"}} { // 3,90,000 funded: 30%, 39%, 70%, done
		in := goalInput("Band", rupees(c.target), "", []models.ID{e.sir.ID}, models.Allocation{AccountID: e.acc["FD1"], ShareBP: 10000}, models.Allocation{AccountID: e.acc["HDFC Salary"], ShareBP: 10000})
		if _, err := e.deps.Goals.EditGoal(e.t.Context(), g.ID, in); err != nil {
			t.Fatal(err)
		}
		d, _ := e.page("/goals")
		if got := d.Find(`[data-testid=goal-card] .bar > i`).AttrOr("style", ""); !strings.Contains(got, "background:"+c.want) {
			t.Errorf("target %d: bar style %q, want %s", c.target, got, c.want)
		}
	}
}
