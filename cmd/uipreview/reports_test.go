package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func reportsPage(t *testing.T, e *env, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	return page(e, "/reports"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

func sumRow(d *goquery.Document, month string) *goquery.Selection {
	return d.Find(`[data-testid="sum-row"]:contains("` + month + `")`)
}

// cell reads one column of a summary row by its data-col.
func cell(r *goquery.Selection, col string) string { return txt(r.Find(`[data-col="` + col + `"]`)) }

func TestSummaryTable(t *testing.T) { // R-02, UT-9.1, R-04
	d := reportsPage(t, newEnv(t, true), "")
	rows := d.Find(`[data-testid="sum-row"]`)
	if rows.Length() != 6 || !strings.HasPrefix(txt(rows.First()), "Nov 2026") || !strings.HasPrefix(txt(rows.Last()), "Jun 2026") {
		t.Fatalf("%d rows, newest first expected", rows.Length())
	}
	for _, h := range []string{"Month", "Money in", "Money out", "Invested", "Cash left"} {
		if !strings.Contains(txt(d.Find(`[data-testid="sum-head"]`)), h) {
			t.Errorf("column %q missing", h)
		}
	}
	for _, h := range []string{"Expenses", "Bills", "% of income"} {
		if strings.Contains(txt(d.Find(`[data-testid="sum-head"]`)), h) {
			t.Errorf("old column %q still shown", h)
		}
	}
	nov := sumRow(d, "Nov 2026")
	for col, want := range map[string]string{"money-in": "₹3,31,200", "money-out": "₹1,91,500 · 58%EMI ₹42,100 / Other ₹1,49,400", "invested": "₹87,500 · 26%",
		"cash": "₹52,200 · 16%"} {
		if got := cell(nov, col); got != want {
			t.Errorf("Nov %s = %q, want %q", col, got, want)
		}
	}
	// D-139: the Aug prepayment is money out (EMI), not invested; and cash went negative
	aug := sumRow(d, "Aug 2026")
	if cell(aug, "money-out") != "₹4,03,000 · 124%EMI ₹2,42,100 / Other ₹1,60,900" || cell(aug, "invested") != "₹72,500 · 22%" || cell(aug, "cash") != "−₹1,49,500 · −46%" || !aug.Find(`[data-col="cash"]`).HasClass("down") {
		t.Errorf("Aug: money out %q invested %q cash %q", cell(aug, "money-out"), cell(aug, "invested"), cell(aug, "cash"))
	}
	tot := d.Find(`[data-testid="sum-total"]`)
	for col, want := range map[string]string{"money-in": "₹21,07,200+ ₹1,50,000 withdrawn", "invested": "₹4,50,000 · 21%", "cash": "₹2,57,400 · 12%"} {
		if got := cell(tot, col); got != want {
			t.Errorf("total %s = %q, want %q", col, got, want)
		}
	}
	if !strings.HasPrefix(txt(tot), "6 months") {
		t.Errorf("total label %q", txt(tot))
	}
}

func TestSummaryMissingMonth(t *testing.T) { // R-03, UT-9.2
	e := newEnv(t, true)
	d := reportsPage(t, e, "")
	nov := sumRow(d, "Nov 2026")
	if m := txt(nov.Find(".missing")); m != "no check-in: Mom" {
		t.Errorf("badge %q", m)
	}
	if sumRow(d, "Oct 2026").Find(".missing").Length() != 0 {
		t.Error("Oct has all check-ins")
	}
	// a scope whose only profile is missing: marked, dashes instead of zeros, left out of the totals
	d = reportsPage(t, e, "", scopeCookie("mom"))
	nov = sumRow(d, "Nov 2026")
	if !strings.Contains(txt(nov), "no check-in: Mom") || strings.Contains(txt(nov), "₹0") || cell(nov, "money-in") != "—" {
		t.Errorf("Mom Nov row %q", txt(nov))
	}
	if got := txt(d.Find(`[data-testid="sum-total"]`)); !strings.HasPrefix(got, "5 months") || !strings.Contains(got, "₹1,45,000") {
		t.Errorf("Mom totals %q", got)
	}
	// a month with nobody's check-in
	d = reportsPage(t, e, "?from=2026-11&to=2026-12")
	if m := txt(sumRow(d, "Dec 2026").Find(".missing")); m != "no check-in: Self, Spouse, Mom" {
		t.Errorf("Dec badge %q", m)
	}
}

func TestSummaryRangeAndScope(t *testing.T) { // R-05, R-06
	e := newEnv(t, true)
	d := reportsPage(t, e, "?from=2026-09&to=2026-11")
	if d.Find(`[data-testid="sum-row"]`).Length() != 3 || cell(d.Find(`[data-testid="sum-total"]`), "money-in") != "₹11,42,200+ ₹1,50,000 withdrawn" {
		t.Errorf("3-month range: %d rows, income %q", d.Find(`[data-testid="sum-row"]`).Length(), cell(d.Find(`[data-testid="sum-total"]`), "money-in"))
	}
	if d.Find(`input[name=from]`).AttrOr("value", "") != "2026-09" || d.Find(`input[name=to]`).AttrOr("value", "") != "2026-11" {
		t.Error("range inputs do not show the range")
	}
	d = reportsPage(t, e, "")
	if d.Find(`input[name=from]`).AttrOr("value", "") != "2026-06" {
		t.Errorf("default range starts %q", d.Find(`input[name=from]`).AttrOr("value", ""))
	}
	d = reportsPage(t, e, "", scopeCookie("self"))
	nov := sumRow(d, "Nov 2026")
	if cell(nov, "money-in") != "₹2,13,200" || cell(nov, "invested") != "₹52,500 · 25%" || nov.Find(".missing").Length() != 0 || !strings.Contains(cell(nov, "money-out"), "EMI ₹42,100 / Other ₹87,300") {
		t.Errorf("Self Nov: money in %q invested %q money out %q", cell(nov, "money-in"), cell(nov, "invested"), cell(nov, "money-out"))
	}
	d = reportsPage(t, e, "", scopeCookie("spouse"))
	if got := cell(sumRow(d, "Nov 2026"), "money-in"); got != "₹1,18,000" || !strings.Contains(cell(sumRow(d, "Nov 2026"), "money-out"), "EMI ₹0 / Other") {
		t.Errorf("Spouse Nov money in %q", got)
	}
}

func TestSummaryChartJSON(t *testing.T) {
	d := reportsPage(t, newEnv(t, true), "")
	var c struct {
		Labels []string
		Series []struct {
			Name, Colour string
			Data         []int64
		}
		Min, Max, Interval int64
	}
	if err := json.Unmarshal([]byte(d.Find("script#bars-data").Text()), &c); err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Labels, ",") != "Jun,Jul,Aug,Sep,Oct,Nov" || len(c.Series) != 4 {
		t.Fatalf("labels %v, %d series", c.Labels, len(c.Series))
	}
	var names []string
	for _, s := range c.Series {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "Money in,Money out,Invested,Cash left" || c.Series[0].Data[5] != 33120000 || c.Series[3].Data[2] != -14950000 {
		t.Errorf("series %v, Nov money in %d, Aug cash left %d", names, c.Series[0].Data[5], c.Series[3].Data[2])
	}
	if c.Max != 50000000 || c.Min != -20000000 || c.Interval != 10000000 { // Aug cash left is negative: the axis goes below zero
		t.Errorf("axis min %d max %d interval %d (round lakh ticks)", c.Min, c.Max, c.Interval)
	}
	if c.Series[3].Colour != "#2dd4bf" {
		t.Errorf("cash left colour %q", c.Series[3].Colour)
	}
}

func TestTabs(t *testing.T) {
	e := newEnv(t, true)
	d := reportsPage(t, e, "")
	if d.Find(`a.tab.on`).AttrOr("href", "") != "/reports?tab=summary" || d.Find(`a.tab[href="/reports?tab=timeline"]`).Length() != 1 {
		t.Error("tabs")
	}
	d = reportsPage(t, e, "?tab=timeline")
	if d.Find(`a.tab.on`).AttrOr("href", "") != "/reports?tab=timeline" || d.Find(`[data-testid="sum-row"]`).Length() != 0 {
		t.Error("timeline tab shows the summary")
	}
}

func tlRows(d *goquery.Document) *goquery.Selection { return d.Find(`[data-testid="tl-row"]`) }

func TestTimelineInvestment(t *testing.T) { // R-07, R-10 (H), UT-9.4
	e := newEnv(t, true)
	d := reportsPage(t, e, "?tab=timeline")
	var groups []string
	d.Find(`select[name=account] optgroup`).Each(func(_ int, g *goquery.Selection) { groups = append(groups, g.AttrOr("label", "")) })
	if strings.Join(groups, ",") != "Cash & bank,Investments,Money lent,Credit cards,Loans" {
		t.Errorf("picker groups %v", groups)
	}
	if d.Find(`select[name=account] option[selected]`).AttrOr("value", "") != "axis-bluechip" {
		t.Error("default account is the Axis fund")
	}
	rows := tlRows(d)
	if rows.Length() != 6 {
		t.Fatalf("%d rows", rows.Length())
	}
	if got := strings.Join(trCells(rows.First()), "|"); got != "30 Nov 2026|₹6,10,000|▲ ₹48,000|₹40,000|—|—|—" {
		t.Errorf("Nov row %q", got)
	}
	if c := trCells(rows.Last()); c[2] != "—" {
		t.Errorf("first check-in change %q", c[2])
	}
	if !strings.Contains(txt(d.Find(`[data-testid="tl-info"]`)), "Mutual fund · 6 check-ins") {
		t.Error("info line")
	}
	var line struct {
		Labels []string
		Values []int64
	}
	if err := json.Unmarshal([]byte(d.Find("script#line-data").Text()), &line); err != nil || len(line.Values) != 6 || line.Values[5] != 61000000 || line.Labels[0] != "30 Jun" {
		t.Errorf("line data %+v %v", line, err)
	}
	// UT-9.4: ?account preselects, even without ?tab (the Accounts drawer's link has both)
	d = reportsPage(t, e, "?tab=timeline&account=hdfc-savings")
	if d.Find(`select[name=account] option[selected]`).AttrOr("value", "") != "hdfc-savings" || !strings.Contains(txt(d.Find("h2, .tl-title").First()), "HDFC Savings") && !strings.Contains(txt(d.Find(`[data-testid="tl-info"]`)), "Savings account") {
		t.Error("account not preselected")
	}
	d = reportsPage(t, e, "?account=hdfc-savings")
	if d.Find(`a.tab.on`).AttrOr("href", "") != "/reports?tab=timeline" {
		t.Error("?account alone should open the timeline")
	}
	if got := strings.Join(trCells(tlRows(d).Eq(1)), "|"); !strings.Contains(got, "₹1,50,000") { // Oct: a withdrawal came in
		t.Errorf("HDFC Oct row %q", got)
	}
}

func trCells(tr *goquery.Selection) []string {
	var c []string
	tr.Find("td").Each(func(_ int, td *goquery.Selection) { c = append(c, txt(td)) })
	return c
}

func TestTimelineCardAndLoan(t *testing.T) { // R-08, R-09, R-11
	e := newEnv(t, true)
	d := reportsPage(t, e, "?tab=timeline&account=icici-amazon")
	if !strings.Contains(txt(d.Find(`[data-testid="tl-head"]`)), "Outstanding") || !strings.Contains(txt(d.Find(`[data-testid="tl-head"]`)), "Expenses charged to it") {
		t.Errorf("card headers %q", txt(d.Find(`[data-testid="tl-head"]`)))
	}
	aug := tlRows(d).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.HasPrefix(txt(s), "31 Aug") })
	if c := trCells(aug); c[2] != "▼ ₹5,400" || !aug.Find(".chg span").HasClass("good") {
		t.Errorf("falling card balance: %v", c)
	}
	jul := tlRows(d).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.HasPrefix(txt(s), "31 Jul") })
	if !jul.Find(".chg span").HasClass("bad") {
		t.Error("a rising card balance is bad")
	}

	d = reportsPage(t, e, "?tab=timeline&account=home-loan")
	if !strings.Contains(txt(d.Find(`[data-testid="tl-head"]`)), "EMI paid") || !strings.Contains(txt(d.Find(`[data-testid="tl-head"]`)), "Rate") {
		t.Error("loan headers")
	}
	rows := tlRows(d)
	if got := strings.Join(trCells(rows.First()), "|"); got != "30 Nov 2026|₹24,82,798|▼ ₹24,341|₹42,100|₹17,759|₹24,341|8.50%" {
		t.Errorf("Nov loan row %q", got)
	}
	if got := strings.Join(trCells(rows.Eq(3)), "|"); !strings.Contains(got, "₹2,42,100") || !strings.Contains(got, "₹19,676") || !strings.Contains(got, "₹2,22,424") {
		t.Errorf("Aug loan row %q", got)
	}
	base := rows.Last()
	if c := trCells(base); !strings.Contains(c[0], "baseline") || c[2] != "—" || c[4] != "—" || c[5] != "—" || c[1] != "₹28,00,000" {
		t.Errorf("baseline row %v", c)
	}
	// the same figures as the Loans page
	lp := loansPage(t, e, "")
	if li := txt(lp.Find(`[data-testid="emi-row"]`).First().Find("td").Eq(2)); li != "₹17,759" {
		t.Errorf("Loans page interest %q", li)
	}

	// one check-in: a single point and "—" for change
	d = reportsPage(t, e, "?tab=timeline&account=car-loan")
	if tlRows(d).Length() != 1 || !strings.Contains(txt(tlRows(d)), "baseline") {
		t.Errorf("car loan rows %d", tlRows(d).Length())
	}
	var line struct{ Values []int64 }
	json.Unmarshal([]byte(d.Find("script#line-data").Text()), &line)
	if len(line.Values) != 1 {
		t.Error("one point expected")
	}
}

func TestTimelineScopeAndUnknown(t *testing.T) {
	e := newEnv(t, true)
	d := reportsPage(t, e, "?tab=timeline", scopeCookie("self"))
	if d.Find(`select[name=account] option[value="kotak-savings"]`).Length() != 0 || d.Find(`select[name=account] option[value="hdfc-savings"]`).Length() != 1 {
		t.Error("picker lists only the Scope's accounts")
	}
	d = reportsPage(t, e, "?tab=timeline&account=kotak-savings", scopeCookie("self"))
	if m := txt(d.Find(`[data-testid="account-missing"]`)); !strings.Contains(m, "isn't in this Scope") || tlRows(d).Length() != 0 {
		t.Errorf("out-of-scope message %q", m)
	}
	d = reportsPage(t, e, "?tab=timeline&account=nope")
	if m := txt(d.Find(`[data-testid="account-missing"]`)); !strings.Contains(m, "Unknown account") {
		t.Errorf("unknown message %q", m)
	}
	// an account with no check-in yet
	c := signedIn(e, "shubham")
	e.do("POST", "/accounts", url.Values{"name": {"Fresh"}, "kind": {"savings"}, "owner": {"self"}}, c)
	d = page(e, "/reports?tab=timeline&account=fresh", c)
	if !strings.Contains(txt(d.Find(`[data-testid="no-checkins"]`)), "No check-ins yet") {
		t.Error("new account should say it has no check-ins")
	}
}

func TestAccountDrawerGoalsFollowGoals(t *testing.T) { // the warning reads the goals the Goals page edits
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	w := func() string {
		return txt(page(e, "/accounts/axis-bluechip/edit", c).Find(`[data-testid="goal-warning"]`))
	}
	if got := w(); !strings.Contains(got, "Home down payment") || !strings.Contains(got, "Europe trip") {
		t.Fatalf("before: %q", got)
	}
	e.do("POST", "/goals/europe/archive", url.Values{}, c)
	if got := w(); !strings.Contains(got, "Home down payment") || strings.Contains(got, "Europe trip") {
		t.Errorf("after archiving Europe: %q", got)
	}
	e.do("POST", "/goals/home-dp/archive", url.Values{}, c)
	if got := w(); got != "" {
		t.Errorf("no active goal uses it now, got %q", got)
	}
}

func TestSummaryNegativeMoneyOutMarker(t *testing.T) { // May: an FD matured with no withdrawal recorded
	d := reportsPage(t, newEnv(t, true), "?from=2026-05&to=2026-06", scopeCookie("self"))
	if sumRow(d, "May 2026").Find(`[data-testid="sum-warn"]`).Length() != 1 || sumRow(d, "Jun 2026").Find(`[data-testid="sum-warn"]`).Length() != 0 {
		t.Error("only the May row should carry the warning marker")
	}
}
