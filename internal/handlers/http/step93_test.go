package handlers

import (
	"net/url"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

func (e *env) setIn(id models.ID, in string) int {
	e.t.Helper()
	resp, _ := e.post("/settings/profiles/household", url.Values{"id": {string(id)}, "in": {in}})
	return resp.StatusCode
}

// T-93.4: Household figures drop the excluded profile; its own Scope and the switcher keep it.
func TestHouseholdExclude_T93_04_Figures(t *testing.T) {
	e, _ := summaryEnv(t) // Sir (A) and Priya (B, ₹6,00,000 mutual fund)
	e.get("/scope?to=household")
	d, _ := e.page("/accounts")
	both := text(d, `[data-testid=nw-value]`)
	if e.setIn(e.priya.ID, "0") != 303 {
		t.Fatal("exclude failed")
	}
	d, _ = e.page("/accounts")
	if got := text(d, `[data-testid=nw-value]`); got == both || !strings.Contains(got, "8,20,000") { // 4+2+1+0.5+0.7 lakh... checked below
		t.Errorf("household net worth = %q, was %q", got, both)
	}
	if !strings.Contains(text(d, `[data-testid=scope-menu]`), "Priya") {
		t.Error("excluded profile left the switcher")
	}
	e.get("/scope?to=" + string(e.priya.ID))
	if d, _ = e.page("/accounts"); !strings.Contains(text(d, `[data-testid=nw-value]`), "6,00,000") {
		t.Errorf("her own scope = %q", text(d, `[data-testid=nw-value]`))
	}
}

// T-93.5: export "All profiles" keeps the excluded profile; the welcome checks every active profile.
func TestHouseholdExclude_T93_05_ExportAndWelcome(t *testing.T) {
	e, _ := summaryEnv(t)
	e.setIn(e.priya.ID, "0")
	_, body := e.get("/settings/backup/export?from=2027-02&to=2027-02&profile=all")
	all := ""
	for _, f := range readZipBody(t, []byte(body)) {
		all += f
	}
	if !strings.Contains(all, "Mutual fund") {
		t.Error("export lost the excluded profile's rows")
	}

	e = newEnv(t) // only Priya has a check-in, and she is excluded: no welcome
	e.post("/setup", url.Values{"username": {"shubham"}, "password": {pw}, "confirm": {pw}})
	ps, _ := e.deps.Household.ListProfiles(t.Context(), false)
	e.sir = ps[0]
	e.priya, _ = e.deps.Household.CreateProfile(t.Context(), "Priya")
	acc := e.addAccount("Savings", "savings", e.priya.ID, "", "")
	if _, err := e.deps.Checkins.Create(t.Context(), models.Checkin{ProfileID: e.priya.ID, CheckedOn: "2027-02-28", Balances: []models.CheckinBalance{{AccountID: acc, Amount: rupees(30000)}}}); err != nil {
		t.Fatal(err)
	}
	e.setIn(e.priya.ID, "0")
	e.get("/scope?to=household")
	if d, _ := e.page("/"); d.Find(`[data-testid=dash-welcome]`).Length() != 0 {
		t.Error("welcome shown although a check-in exists")
	}
}

// T-93.6: goals count every member account, excluded or not.
func TestHouseholdExclude_T93_06_Goals(t *testing.T) {
	e, ids := summaryEnv(t)
	meera := e.addAccount("Priya savings", "savings", e.priya.ID, "", "")
	if _, err := e.deps.Checkins.Create(t.Context(), models.Checkin{ProfileID: e.priya.ID, CheckedOn: "2027-03-05", Balances: []models.CheckinBalance{{AccountID: meera, Amount: rupees(30000)}}}); err != nil {
		t.Fatal(err)
	}
	_, err := e.deps.Goals.CreateGoal(t.Context(), goalInput("Both", rupees(5000000), "", []models.ID{e.sir.ID, e.priya.ID},
		models.Allocation{AccountID: ids["Savings"], ShareBP: 5000}, models.Allocation{AccountID: meera, ShareBP: 10000}))
	if err != nil {
		t.Fatal(err)
	}
	e.setIn(e.priya.ID, "0")
	sc, _ := e.deps.Household.Household(t.Context())
	list, _ := e.deps.Goals.ListGoals(t.Context(), sc, false)
	for _, p := range list {
		if p.Goal.Name == "Both" {
			if p.Current != rupees(80000) { // half of Sir's ₹1,00,000 + all of Priya's ₹30,000
				t.Errorf("progress = %d", p.Current)
			}
			return
		}
	}
	t.Error("goal missing from the Household Scope")
}

// T-93.7
func TestHouseholdExclude_T93_07_Settings(t *testing.T) {
	e := newSeeded(t)
	if e.setIn(e.priya.ID, "0") != 303 {
		t.Fatal("exclude failed")
	}
	d, _ := e.page("/settings/profiles")
	priya, sir := d.Find(`[data-testid=set-row]:contains("Priya")`), d.Find(`[data-testid=set-row]:contains("Shubham")`)
	if priya.Find(`.pill.arch`).Text() != "excluded" || !strings.Contains(priya.Text(), "Include in Household") || strings.Contains(priya.Text(), "Exclude from") {
		t.Errorf("Priya row = %q", priya.Text())
	}
	if sir.Find(`.pill`).Length() != 0 || !strings.Contains(sir.Text(), "Exclude from Household") {
		t.Errorf("Shubham row = %q", sir.Text())
	}
	if e.setIn(e.priya.ID, "1") != 303 {
		t.Fatal("include failed")
	}
	if d, _ = e.page("/settings/profiles"); d.Find(`.pill`).Length() != 0 {
		t.Error("pill after include")
	}
	if e.setIn("nope", "0") != 404 {
		t.Error("unknown id")
	}
	// the last included profile stays, and the page says why
	e.setIn(e.priya.ID, "0")
	resp, body := e.post("/settings/profiles/household", url.Values{"id": {string(e.sir.ID)}, "in": {"0"}})
	if resp.StatusCode != 409 || doc(t, body).Find(`[data-testid=error]`).Length() != 1 {
		t.Errorf("last included = %d", resp.StatusCode)
	}
	if d, _ = e.page("/settings/profiles"); !strings.Contains(d.Find(`[data-testid=set-row]:contains("Shubham")`).Text(), "Exclude from Household") {
		t.Error("flag changed")
	}
	// an archived row has neither action
	e.setIn(e.priya.ID, "1")
	e.post("/settings/profiles/archive", url.Values{"id": {string(e.priya.ID)}, "archived": {"1"}})
	d, _ = e.page("/settings/profiles")
	if t2 := d.Find(`[data-testid=set-row]:contains("Priya")`).Text(); strings.Contains(t2, "Household") {
		t.Errorf("archived row = %q", t2)
	}
}

func TestHouseholdExclude_T93_03b_ArchiveLastIncluded(t *testing.T) {
	e := newSeeded(t)
	e.setIn(e.priya.ID, "0")
	resp, body := e.post("/settings/profiles/archive", url.Values{"id": {string(e.sir.ID)}, "archived": {"1"}})
	if resp.StatusCode != 409 || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "include another profile first") {
		t.Errorf("archive last included = %d", resp.StatusCode)
	}
}
