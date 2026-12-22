package handlers

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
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
	if got := strings.Join(strings.Fields(today.Text()), " "); !strings.HasPrefix(got, "Today ₹20,000 · ₹1.2 L · ₹2.4 L") {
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
	if got := text(d, `[data-testid=insight-ratio][data-id=emergency] .big`); got != "19.5 mo" {
		t.Errorf("cover = %q", got)
	}
	note := func(id string) string {
		return strings.Join(strings.Fields(text(d, `[data-testid=insight-ratio][data-id=`+id+`] .muted`)), " ")
	}
	if got := note("emergency"); got != "₹3.9 L in 2 picked accounts ÷ ₹20,000 essentials" {
		t.Errorf("emergency note = %q", got)
	}
	if got := d.Find(`[data-testid=insight-ratio][data-id=emergency] .muted [title]`).First().AttrOr("title", ""); !strings.Contains(got, "3,90,000") {
		t.Errorf("cash title = %q", got)
	}
	if got := note("savings"); got != "last 3 months" {
		t.Errorf("savings note = %q", got)
	}
	if got := note("debt"); !strings.Contains(got, " ÷ ₹") {
		t.Errorf("debt note = %q", got)
	}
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
