package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

type sankey struct {
	Nodes []struct {
		Name, Colour string
	}
	Links []struct {
		Source, Target string
		Value          int64
	}
}

func dash(t *testing.T, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	e := newEnv(t, true)
	return page(e, "/"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

func paise(t *testing.T, d *goquery.Document, id string) int64 {
	t.Helper()
	v, err := strconv.ParseInt(d.Find(`[data-testid="`+id+`"]`).AttrOr("data-paise", "x"), 10, 64)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return v
}

func chart(t *testing.T, d *goquery.Document, id string, v any) {
	t.Helper()
	s := d.Find("script#" + id)
	if s.Length() != 1 || s.AttrOr("type", "") != "application/json" {
		t.Fatalf("no JSON script #%s", id)
	}
	if err := json.Unmarshal([]byte(s.Text()), v); err != nil {
		t.Fatalf("#%s: %v\n%s", id, err, s.Text())
	}
}

func flows(s sankey) (in, out map[string]int64) {
	in, out = map[string]int64{}, map[string]int64{}
	for _, l := range s.Links {
		if l.Target == "Income" {
			in[l.Source] = l.Value
		} else {
			out[l.Target] = l.Value
		}
	}
	return
}

func TestDashHouseholdNumbers(t *testing.T) { // D-01, UT-3.1, UT-3.1b, UT-3.2
	d := dash(t, "")
	if got := strings.TrimSpace(d.Find(".monthnav b").Text()); got != "Nov 2026" {
		t.Errorf("month %q", got)
	}
	income, spent := paise(t, d, "kpi-income"), paise(t, d, "kpi-spent")
	if income != 33120000 || spent != 16715900 || d.Find(`[data-testid="kpi-invested"]`).Length() != 0 {
		t.Errorf("KPIs %d %d", income, spent)
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="kpi-income"]`).Text()); got != "₹3,31,200 ₹3.3 L" { // full amount, short form beside it (D-072)
		t.Errorf("income card %q", got)
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="kpi-income-short"]`).Text()); got != "₹3.3 L" {
		t.Errorf("income short %q", got)
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="kpi-rate"]`).Text()); got != "42%" { // (invested + added to cash) / income, D-131
		t.Errorf("savings rate %q", got)
	}
	for id, want := range map[string]string{"kpi-income": "▼ 2.3% vs Oct", "kpi-spent": "▼ 17.7% vs Oct"} {
		if got := strings.TrimSpace(d.Find(`[data-testid="` + id + `-delta"]`).Text()); got != want {
			t.Errorf("%s delta %q, want %q", id, got, want)
		}
	}
	if !d.Find(`[data-testid="kpi-spent-delta"]`).HasClass("good") {
		t.Error("falling spending should be marked good")
	}

	var s sankey
	chart(t, d, "sankey-data", &s)
	in, out := flows(s)
	want := map[string]int64{"Rent": 3500000, "Groceries": 1850000, "Utilities": 900000, "Other tracked": 2300000,
		"Untracked": 6390000, "Loan interest": 1775900, "Invested": 8750000, "Loan principal repaid": 2434100, "Added to cash": 5220000}
	var inSum, outSum int64
	for k, v := range want {
		if out[k] != v {
			t.Errorf("sink %s = %d, want %d", k, out[k], v)
		}
	}
	for _, v := range in {
		inSum += v
	}
	for _, v := range out {
		outSum += v
	}
	if len(in) != 3 || in["Salary"] != 30000000 || in["Side income"] != 2120000 || in["Interest & dividends"] != 1000000 {
		t.Errorf("sources %v", in)
	}
	if inSum != income || outSum != income {
		t.Errorf("in %d out %d income %d", inSum, outSum, income)
	}
	// D-057 identity: income = spent + invested + principal repaid + added to cash
	if income != spent+out["Invested"]+out["Loan principal repaid"]+out["Added to cash"] {
		t.Error("identity broken")
	}
	for _, n := range s.Nodes {
		if n.Name == "Loan principal repaid" && n.Colour != "#fbbf24" {
			t.Errorf("principal node colour %q", n.Colour)
		}
	}
}

func TestDashMonthPicker(t *testing.T) { // D-04, D-05
	d := dash(t, "")
	if d.Find(`[data-testid="month-next"]`).Is("a") {
		t.Error("› should be disabled on the latest month")
	}
	if got := d.Find(`a[data-testid="month-prev"]`).AttrOr("href", ""); got != "/?month=2026-10" {
		t.Errorf("prev %q", got)
	}
	chip := d.Find(`[data-testid="due-chip"]`)
	if chip.Length() != 1 || strings.TrimSpace(chip.Text()) != "Check-in due · Mom" || chip.AttrOr("href", "") != "/checkins/new?profile=mom" {
		t.Errorf("chips: %q", chip.Text())
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="funnel-note"]`).Text()); got != "Self 30 Nov · Spouse 28 Nov · Mom: no check-in yet" {
		t.Errorf("funnel note %q", got)
	}

	d = dash(t, "?month=2026-10")
	if got := strings.TrimSpace(d.Find(".monthnav b").Text()); got != "Oct 2026" {
		t.Errorf("month %q", got)
	}
	if got := d.Find(`a[data-testid="month-next"]`).AttrOr("href", ""); got != "/?month=2026-11" {
		t.Errorf("next %q", got)
	}
	if paise(t, d, "kpi-income") != 33900000 || paise(t, d, "kpi-spent") != 20313000 {
		t.Error("Oct KPIs wrong")
	}
	if d.Find(`[data-testid="due-chip"]`).Length() != 0 {
		t.Error("everyone checked in for Oct")
	}
	if got := txt(d.Find(`[data-testid="kpi-income-delta"]`)); got != "▲ 5.3% vs Sep" {
		t.Errorf("Oct income delta %q", got)
	}
	if strings.Contains(dash(t, "?month=2026-05").Find(`[data-testid="kpi-income-delta"]`).Text(), "vs") {
		t.Error("no earlier month, so no delta")
	}
}

func TestDashEmptyMonth(t *testing.T) { // D-06, UT-3.3
	d := dash(t, "?month=2026-03")
	e := d.Find(`[data-testid="dash-empty"]`)
	if e.Length() != 1 {
		t.Fatal("no empty state")
	}
	if a := e.Find("a"); a.AttrOr("href", "") != "/checkins/new" || !strings.Contains(a.Text(), "Start check-in") {
		t.Errorf("link %q %q", a.AttrOr("href", ""), a.Text())
	}
	if d.Find("#sankey, #sankey-data").Length() != 0 {
		t.Error("funnel drawn without a check-in")
	}
}

func TestDashNegativeSpending(t *testing.T) { // D-07, UT-3.4
	d := dash(t, "?month=2026-05", scopeCookie("self"))
	w := d.Find(`[data-testid="dash-warning"]`)
	if !strings.Contains(w.Text(), "unrecorded withdrawal or income?") || w.Find("a").AttrOr("href", "") != "/checkins/ci-self-may" {
		t.Errorf("warning %q", w.Text())
	}
	if d.Find("#sankey, #sankey-data").Length() != 0 {
		t.Error("Sankey drawn for a negative stream")
	}
	if got := paise(t, d, "kpi-spent"); got != -5000000 {
		t.Errorf("spent %d", got)
	}
	if got := strings.TrimSpace(d.Find(`[data-testid="kpi-spent"]`).Text()); got != "−₹50,000" { // the short form is the same, so it is not repeated
		t.Errorf("spent card %q", got)
	}
	if d.Find(`[data-testid="kpi-spent-short"]`).Length() != 0 {
		t.Error("short span shown although it equals the full amount")
	}
}

func TestDashSelfScope(t *testing.T) { // X-05 (as H)
	d := dash(t, "", scopeCookie("self"))
	if paise(t, d, "kpi-income") != 21320000 || paise(t, d, "kpi-spent") != 10505900 {
		t.Error("Self KPIs wrong")
	}
	var s sankey
	chart(t, d, "sankey-data", &s)
	_, out := flows(s)
	if out["Loan principal repaid"] != 2434100 || out["Added to cash"] != 3130000 {
		t.Errorf("sinks %v", out)
	}
	for _, n := range s.Nodes {
		if n.Name == "Side income" {
			t.Error("Spouse's income in Self scope")
		}
	}
	if d.Find(`[data-testid="due-chip"]`).Length() != 0 {
		t.Error("Self has checked in")
	}
}

func TestDashNetWorthAndGoals(t *testing.T) { // D-08, D-09
	d := dash(t, "")
	if got := strings.TrimSpace(d.Find(`[data-testid="nw-value"]`).Text()); got != "₹5,40,376 ₹5.4 L" {
		t.Errorf("net worth %q", got)
	}
	for id, want := range map[string]string{"nw-assets": "₹37,08,700 ₹37.1 L", "nw-liabilities": "₹31,68,324 ₹31.7 L", "nw-delta": "▼ ₹4.5 L this month",
		"kpi-assets-delta": "▼ ₹4.8 L this month", "kpi-liabilities-delta": "▼ ₹31,683 this month", "nw-note": "incl. new Car loan ₹6.4L"} { // T-37.2, T-37.4
		if got := strings.Join(strings.Fields(d.Find(`[data-testid="`+id+`"]`).Text()), " "); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	if !d.Find(`[data-testid="kpi-liabilities-delta"]`).HasClass("good") || !d.Find(`[data-testid="nw-delta"]`).HasClass("bad") { // T-37.3
		t.Error("falling liabilities should be good, falling net worth bad")
	}
	var nw struct {
		Labels      []string
		Values      []int64
		Assets      []int64
		Liabilities []int64
	}
	chart(t, d, "nw-data", &nw)
	if len(nw.Labels) != 12 || len(nw.Values) != 12 || nw.Values[11] != 54037600 || len(nw.Assets) != 12 || nw.Assets[11]-nw.Liabilities[11] != nw.Values[11] || nw.Labels[11] != "Nov 2026" {
		t.Errorf("series %v %v", nw.Labels, nw.Values)
	}

	var names []string
	d.Find(`[data-testid="goal"] .gname`).Each(func(_ int, s *goquery.Selection) { names = append(names, s.Text()) })
	if strings.Join(names, ",") != "Home down payment,Europe trip,Emergency fund" {
		t.Errorf("goals %v", names)
	}
	if got := d.Find(`[data-testid="goal"]`).First().Find(".bar i").AttrOr("style", ""); !strings.Contains(got, "width:32%") {
		t.Errorf("bar %q", got)
	}
	if d.Find(`a[href="/goals"]`).Length() < 2 { // sidebar + "All goals →"
		t.Error("missing All goals link")
	}
	d = dash(t, "", scopeCookie("spouse"))
	if d.Find(`[data-testid="goal"]`).Length() != 1 {
		t.Error("Spouse is a member of one goal")
	}
}

func TestDashWelcomeOnNewInstall(t *testing.T) { // D-10
	e := newEnv(t, true)
	if page(e, "/", signedIn(e, "shubham")).Find(`[data-testid="dash-welcome"]`).Length() != 0 {
		t.Error("the welcome card is only for an install with no check-ins")
	}
	e.app.empty = true
	d := page(e, "/", signedIn(e, "shubham"))
	w := d.Find(`[data-testid="dash-welcome"]`)
	if w.Length() != 1 {
		t.Fatal("no welcome card")
	}
	steps := w.Find("li")
	if steps.Length() != 3 {
		t.Fatalf("%d steps", steps.Length())
	}
	if steps.Eq(0).Find(`a[href="/accounts"]`).Length() != 1 || steps.Eq(1).Find(`a[href="/checkins/new"]`).Length() != 1 ||
		!strings.Contains(txt(steps.Eq(1)), "baseline") || !strings.Contains(txt(steps.Eq(2)), "next month") {
		t.Errorf("steps %q", txt(w))
	}
	if d.Find(`[data-testid="kpi-income"], #sankey, [data-testid="nw-value"]`).Length() != 0 {
		t.Error("no figures on an empty install")
	}
}

func TestDashSankeyCentreName(t *testing.T) { // Oct has a withdrawal, Nov has none
	label := func(query string) string {
		var s struct {
			Nodes []struct{ Name, Label string }
		}
		chart(t, dash(t, query), "sankey-data", &s)
		return s.Nodes[0].Label
	}
	if got := label("?month=2026-10"); got != "Income + withdrawals ₹4.9 L" {
		t.Errorf("Oct %q", got)
	}
	if got := label("?month=2026-11"); got != "Income ₹3.3 L" {
		t.Errorf("Nov %q", got)
	}
}
