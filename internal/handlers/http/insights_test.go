package handlers

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/schadokar/munshiji/internal/models"
)

// insightsEnv is the seeded household plus one ₹20,000 commitment, so essentials are ₹20,000 a month.
func insightsEnv(t *testing.T) *env {
	t.Helper()
	e := newSeeded(t)
	if resp, body := e.post("/commitments", commitForm(e, "Rent", "bills", "20,000", "", nil)); resp.StatusCode != 303 {
		t.Fatalf("commitment: %d %s", resp.StatusCode, body)
	}
	return e
}

func (e *env) pickEmergency(names ...string) {
	e.t.Helper()
	f := url.Values{}
	for _, n := range names {
		f.Add("account", string(e.acc[n]))
	}
	if resp, body := e.post("/insights/emergency", f); resp.StatusCode != 303 {
		e.t.Fatalf("pick %v: %d %s", names, resp.StatusCode, body)
	}
}

// T-81.1
func TestInsights_T81_01_Page(t *testing.T) {
	e := insightsEnv(t)
	d, _ := e.page("/insights")
	var hrefs []string
	d.Find(`nav.nav a`).Each(func(_ int, a *goquery.Selection) { hrefs = append(hrefs, a.AttrOr("href", "")) })
	if got := strings.Join(hrefs, " "); !strings.Contains(got, "/reports /insights") {
		t.Errorf("nav = %s, want Insights right after Reports", got)
	}
	if d.Find(`nav.nav a[href="/insights"]`).AttrOr("aria-current", "") != "page" {
		t.Error("Insights not marked current")
	}
	if n := d.Find(`.tabbar .more .menu a[href="/insights"]`).Length(); n != 1 {
		t.Errorf("More sheet has %d Insights links", n)
	}
	if n := d.Find(`[data-testid=insight-ratio]`).Length(); n != 4 {
		t.Errorf("ratio cards = %d", n)
	}
	for _, id := range []string{"insight-networth", "insight-cagr", "insight-gain"} {
		if d.Find(`[data-testid=`+id+`]`).Length() != 1 {
			t.Errorf("missing %s", id)
		}
	}
	var chart struct {
		Markers []struct{ Label string }
	}
	if err := json.Unmarshal([]byte(d.Find(`#insight-projection`).Text()), &chart); err != nil || len(chart.Markers) != 4 {
		t.Errorf("chart markers = %+v, err %v", chart.Markers, err)
	}
	if n := d.Find(`[data-testid=insight-need]`).Length(); n != 4 {
		t.Errorf("future rows = %d", n)
	}
	today := d.Find(`[data-testid=insight-need]`).First()
	if got := strings.Join(today.Find(`td`).Map(func(_ int, c *goquery.Selection) string { return c.Text() }), " "); got != "Today ₹20,000 ₹1.2 L ₹2.4 L" {
		t.Errorf("today = %q", got)
	}
	if got := today.Find(`[title]`).First().AttrOr("title", ""); got != "₹20,000.00" && got != "₹20,000" {
		t.Errorf("essentials title = %q", got)
	}
	// every card carries an info tip with its target filled in
	for id, want := range map[string]string{"emergency": "at least 6 months, ideally 12", "emi": "Target: 30% or less", "savings": "Target: 20% or more", "debt": "Target: 40% or less"} {
		if got := d.Find(`[data-testid=insight-ratio][data-id=` + id + `] .tip`).Text(); !strings.Contains(got, want) {
			t.Errorf("%s tip = %q, want %q", id, got, want)
		}
	}
	for _, id := range []string{"ins-networth", "ins-cagr", "ins-gain", "ins-pace", "ins-future"} {
		if d.Find(`#tip-`+id).Length() != 1 {
			t.Errorf("missing tip %s", id)
		}
	}
	if got := text(d, `[data-testid=insight-ratio][data-id=emergency] .st`); got != "Pick emergency accounts" {
		t.Errorf("emergency = %q", got)
	}
}

// T-81.2
func TestInsights_T81_02_Assumptions(t *testing.T) {
	e := insightsEnv(t)
	form := func(set map[string]string) url.Values {
		f := url.Values{"min_months": {"6"}, "ideal_months": {"12"}, "emi_max": {"30"}, "savings_min": {"20"}, "debt_max": {"40"}, "inflation": {"7"}, "return": {"12"}}
		for k, v := range set {
			f.Set(k, v)
		}
		return f
	}
	if resp, body := e.post("/insights/assumptions", form(nil)); resp.StatusCode != 303 {
		t.Fatalf("save = %d %s", resp.StatusCode, body)
	}
	d, _ := e.page("/insights")
	if got := text(d, ".inssec:nth-of-type(4)"); !strings.HasPrefix(got, "Future needs at 7% inflation") {
		t.Errorf("heading = %q", got)
	}
	// 20,000 at 7% for 5 years is 28,051 (rounded to the rupee)
	if got := d.Find(`[data-testid=insight-need]`).Eq(1).Find(`[title]`).First().AttrOr("title", ""); !strings.Contains(got, "28,051") {
		t.Errorf("5 yrs essentials = %q", got)
	}
	for name, f := range map[string]url.Values{"letters": form(map[string]string{"inflation": "lots"}), "ideal below min": form(map[string]string{"ideal_months": "3"}), "out of range": form(map[string]string{"emi_max": "150"})} {
		resp, body := e.post("/insights/assumptions", f)
		if resp.StatusCode != 422 {
			t.Errorf("%s: status %d", name, resp.StatusCode)
		}
		if doc(t, body).Find(`[data-testid=insight-error]`).Length() != 1 {
			t.Errorf("%s: no error shown", name)
		}
	}
	d, _ = e.page("/insights")
	if got := d.Find(`input[name=inflation]`).AttrOr("value", ""); got != "7" || d.Find(`input[name=emi_max]`).AttrOr("value", "") != "30" {
		t.Errorf("a failed save changed the values: inflation %q", got)
	}
}

// T-81.3
func TestInsights_T81_03_Emergency(t *testing.T) {
	e := insightsEnv(t)
	d, _ := e.page("/insights")
	var names []string
	d.Find(`[data-testid=insight-account] b`).Each(func(_ int, b *goquery.Selection) { names = append(names, b.Text()) })
	if len(names) != 6 { // FD1, HDFC Salary, Lent to Ramesh, PPFAS Flexi Cap, SBI Savings, Zerodha Coin
		t.Errorf("picker = %v", names)
	}
	for _, n := range names {
		if n == "ICICI Card" || n == "Home loan" {
			t.Errorf("picker lists the liability %s", n)
		}
	}
	e.pickEmergency("HDFC Salary", "FD1")
	d, _ = e.page("/insights")
	if n := d.Find(`[data-testid=insight-account] input:checked`).Length(); n != 2 {
		t.Errorf("checked = %d", n)
	}
	// ₹2,90,000 + ₹1,00,000 over ₹20,000 a month
	card := `[data-testid=insight-ratio][data-id=emergency] `
	if got := text(d, card+`.big`); got != "19.5 months" {
		t.Errorf("cover = %q", got)
	}
	if got := text(d, card+`.st`); got != "✓ Ideal 12 months reached" {
		t.Errorf("status = %q", got)
	}
	note := func(id string) string {
		return strings.Join(strings.Fields(text(d, `[data-testid=insight-ratio][data-id=`+id+`] .muted`)), " ")
	}
	if got := note("emergency"); got != "" {
		t.Errorf("emergency note = %q", got)
	}
	targets := func() []string {
		return d.Find(card + `[data-testid=insight-target]`).Map(func(_ int, r *goquery.Selection) string {
			return strings.Join(r.Find(`td`).Map(func(_ int, c *goquery.Selection) string { return c.Text() }), " | ")
		})
	}
	if got := strings.Join(targets(), " / "); got != "6 mo | ₹1.2 L | ✓ covered / 12 mo | ₹2.4 L | ✓ covered" {
		t.Errorf("targets = %q", got)
	}
	if got := d.Find(card+`[data-testid=insight-target] [title]`).First().AttrOr("title", ""); !strings.Contains(got, "1,20,000") {
		t.Errorf("need title = %q", got)
	}
	if got := note("savings"); got != "last 3 months" {
		t.Errorf("savings note = %q", got)
	}
	if got := note("debt"); !strings.Contains(got, " ÷ ₹") {
		t.Errorf("debt note = %q", got)
	}
	// ₹1,00,000 alone is 5 months: short of both targets
	e.pickEmergency("FD1")
	d, _ = e.page("/insights")
	if got := text(d, card+`.st`); got != "! Short of the 6-month minimum" {
		t.Errorf("short status = %q", got)
	}
	if got := strings.Join(targets(), " / "); got != "6 mo | ₹1.2 L | ₹20,000 short / 12 mo | ₹2.4 L | ₹1.4 L short" {
		t.Errorf("short targets = %q", got)
	}
	// ₹2,90,000 is 14.5 months: between the minimum and an 18-month ideal
	e.pickEmergency("HDFC Salary")
	f := url.Values{"min_months": {"6"}, "ideal_months": {"18"}, "emi_max": {"30"}, "savings_min": {"20"}, "debt_max": {"40"}, "inflation": {"6"}, "return": {"12"}}
	if resp, body := e.post("/insights/assumptions", f); resp.StatusCode != 303 {
		t.Fatalf("save = %d %s", resp.StatusCode, body)
	}
	d, _ = e.page("/insights")
	if got := text(d, card+`.st`); got != "✓ Meets the 6-month minimum" {
		t.Errorf("min status = %q", got)
	}
	if got := strings.Join(targets(), " / "); got != "6 mo | ₹1.2 L | ✓ covered / 18 mo | ₹3.6 L | ₹70,000 short" {
		t.Errorf("min targets = %q", got)
	}
	e.pickEmergency("HDFC Salary", "FD1")
	// a liability cannot be picked; the picks stay
	resp, body := e.post("/insights/emergency", url.Values{"account": {string(e.acc["ICICI Card"])}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=insight-emergency-error]`).Length() != 1 {
		t.Errorf("liability pick = %d", resp.StatusCode)
	}
	if d, _ = e.page("/insights"); d.Find(`[data-testid=insight-account] input:checked`).Length() != 2 {
		t.Error("a failed pick changed the saved ones")
	}
	e.pickEmergency()
	d, _ = e.page("/insights")
	if got := text(d, `[data-testid=insight-ratio][data-id=emergency] .st`); got != "Pick emergency accounts" {
		t.Errorf("after unchecking all = %q", got)
	}
	if n := d.Find(card + `[data-testid=insight-target]`).Length(); n != 0 {
		t.Errorf("empty card shows %d targets", n)
	}
}

// T-81.4
func TestInsights_T81_04_Scope(t *testing.T) {
	e := insightsEnv(t)
	e.pickEmergency("HDFC Salary", "SBI Savings")
	household, _ := e.page("/insights")
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ := e.page("/insights")
	if n := d.Find(`[data-testid=insight-account]`).Length(); n != 1 {
		t.Errorf("Priya's picker has %d accounts", n)
	}
	if d.Find(`[data-testid=insight-account] input:checked`).Length() != 1 {
		t.Error("Priya's pick not shown")
	}
	if d.Find(`[data-testid=insight-nohistory]`).Length() != 1 {
		t.Error("Priya has no check-ins but the growth shows")
	}
	if text(d, `[data-testid=insight-ratio][data-id=emergency] .big`) == text(household, `[data-testid=insight-ratio][data-id=emergency] .big`) {
		t.Error("emergency cover did not follow the Scope")
	}
	// Priya has no commitments, so her future needs are zero while the household's are not
	if got := text(d, `[data-testid=insight-need]`); !strings.Contains(got, "₹0") {
		t.Errorf("Priya's today = %q", got)
	}
}

// T-91.1: the clock is in March but the last check-in is February, so MoM is Feb vs Jan, not a flat March.
// T-91.5: Priya checked in only in January; the household ends at February with her January balance carried.
func TestInsights_T91_01_EndMonth(t *testing.T) {
	e := insightsEnv(t)
	card := `[data-testid=insight-networth]`
	d, _ := e.page("/insights")
	if got := d.Find(card+` .muted [title]`).First().AttrOr("title", ""); !strings.Contains(got, "1,01,000") {
		t.Errorf("Sir MoM = %q, card %q", got, text(d, card+` .muted`))
	}
	if _, err := e.deps.Checkins.Create(t.Context(), models.Checkin{ProfileID: e.priya.ID, CheckedOn: "2027-01-31",
		Balances: []models.CheckinBalance{{AccountID: e.acc["SBI Savings"], Amount: rupees(300000)}}}); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/insights")
	if got := d.Find(card+` .muted [title]`).First().AttrOr("title", ""); !strings.Contains(got, "1,01,000") {
		t.Errorf("household MoM = %q", got)
	}
	if got := d.Find(card+` .big`).AttrOr("title", ""); !strings.Contains(got, "22,69,000") { // −25,69,000 + 3,00,000
		t.Errorf("household net worth = %q", got)
	}
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/insights")
	if got := d.Find(card+` .big`).AttrOr("title", ""); !strings.Contains(got, "3,00,000") || d.Find(card+` .muted [title]`).Length() != 0 {
		t.Errorf("Priya net worth = %q, card %q", got, text(d, card+` .muted`))
	}
}
