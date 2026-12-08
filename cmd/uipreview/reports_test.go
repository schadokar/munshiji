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
	for _, h := range []string{"Month", "Income", "Spent", "Loan interest", "Invested", "Loan principal repaid", "Added to cash", "Spent % of income", "Invested % of income", "Principal % of income"} {
		if !strings.Contains(txt(d.Find(`[data-testid="sum-head"]`)), h) {
			t.Errorf("column %q missing", h)
		}
	}
	nov := sumRow(d, "Nov 2026")
	for col, want := range map[string]string{"income": "₹3,31,200", "spent": "₹1,67,159 ₹85,500 / ₹63,900", "interest": "₹17,759", "invested": "₹87,500", "principal": "₹24,341",
		"cash": "₹52,200", "spent-pct": "50%", "inv-pct": "26%", "prin-pct": "7%"} {
		if got := cell(nov, col); got != want {
			t.Errorf("Nov %s = %q, want %q", col, got, want)
		}
	}
	if got := cell(sumRow(d, "Jun 2026"), "interest"); got != "—" { // the loan's baseline month
		t.Errorf("Jun interest %q", got)
	}
	// D-057: the Aug prepayment is principal repaid, not invested; and cash went negative
	aug := sumRow(d, "Aug 2026")
	if cell(aug, "principal") != "₹2,22,424" || cell(aug, "invested") != "₹72,500" || cell(aug, "cash") != "−₹1,49,500" || !aug.Find(`[data-col="cash"]`).HasClass("down") {
		t.Errorf("Aug: principal %q invested %q cash %q", cell(aug, "principal"), cell(aug, "invested"), cell(aug, "cash"))
	}
	if aug.Find(`[data-col="spent-pct"] .pctbar i`).AttrOr("style", "") == "" {
		t.Error("percent mini bar missing")
	}
	tot := d.Find(`[data-testid="sum-total"]`)
	for col, want := range map[string]string{"income": "₹19,57,200", "spent": "₹10,82,598", "interest": "₹93,298", "invested": "₹4,50,000", "principal": "₹3,17,202", "cash": "₹2,57,400",
		"spent-pct": "55%", "inv-pct": "23%", "prin-pct": "16%"} {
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
	if !strings.Contains(txt(nov), "no check-in: Mom") || strings.Contains(txt(nov), "₹0") || cell(nov, "income") != "—" {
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
	if d.Find(`[data-testid="sum-row"]`).Length() != 3 || cell(d.Find(`[data-testid="sum-total"]`), "income") != "₹9,92,200" {
		t.Errorf("3-month range: %d rows, income %q", d.Find(`[data-testid="sum-row"]`).Length(), cell(d.Find(`[data-testid="sum-total"]`), "income"))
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
	if cell(nov, "income") != "₹2,13,200" || cell(nov, "invested") != "₹52,500" || nov.Find(".missing").Length() != 0 || cell(nov, "principal") != "₹24,341" {
		t.Errorf("Self Nov: income %q invested %q", cell(nov, "income"), cell(nov, "invested"))
	}
	d = reportsPage(t, e, "", scopeCookie("spouse"))
	if got := cell(sumRow(d, "Nov 2026"), "income"); got != "₹1,18,000" || cell(sumRow(d, "Nov 2026"), "principal") != "—" {
		t.Errorf("Spouse Nov income %q", got)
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
		Max, Interval int64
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
	if strings.Join(names, ",") != "Income,Spent,Invested,Loan principal repaid" || c.Series[0].Data[5] != 33120000 || c.Series[3].Data[2] != 22242400 {
		t.Errorf("series %v, Nov income %d, Aug principal %d", names, c.Series[0].Data[5], c.Series[3].Data[2])
	}
	if c.Max != 40000000 || c.Interval != 10000000 {
		t.Errorf("axis max %d interval %d (round lakh ticks)", c.Max, c.Interval)
	}
	if c.Series[3].Colour != "#e3ae3c" {
		t.Errorf("principal colour %q", c.Series[3].Colour)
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
	if strings.Join(groups, ",") != "Cash & bank,Brokerages,Investments,Money lent,Credit cards,Loans" {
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
