package handlers

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// Step 92 (D-140): small UI items. Each test names its T-92.x case.

// ckin saves a check-in; names are fixture accounts, amounts whole rupees. An account not named keeps its
// latest balance (0 before the first), because a check-in needs one for every active account.
func (e *env) ckin(p models.ID, date string, income int64, contribs map[string]int64, bals map[string]int64) {
	e.t.Helper()
	ctx := e.t.Context()
	c := models.Checkin{ProfileID: p, CheckedOn: date}
	if income > 0 {
		cats, _ := e.deps.Ledger.ListCategories(ctx, "", false)
		for _, k := range cats {
			if k.Type == "income" && k.Name == "Salary" {
				c.Income = []models.IncomeLine{{CategoryID: k.ID, Amount: rupees(income)}}
			}
		}
	}
	for n, v := range contribs {
		c.Contributions = append(c.Contributions, models.Contribution{AccountID: e.acc[n], Amount: rupees(v), PaidOn: date})
	}
	amount := map[models.ID]int64{}
	if last, err := e.deps.Checkins.LatestCheckin(ctx, p); err == nil {
		for _, b := range last.Balances {
			amount[b.AccountID] = b.Amount
		}
	}
	for n, v := range bals {
		amount[e.acc[n]] = rupees(v)
	}
	sc, _ := models.NewScope(p)
	own, _ := e.deps.Ledger.ListAccounts(ctx, sc, false)
	for _, a := range own {
		c.Balances = append(c.Balances, models.CheckinBalance{AccountID: a.ID, Amount: amount[a.ID]})
	}
	if _, err := e.deps.Checkins.Create(ctx, c); err != nil {
		e.t.Fatalf("check-in %s: %v", date, err)
	}
}

func (e *env) archive(name string) {
	e.t.Helper()
	if err := e.deps.Ledger.ArchiveAccount(e.t.Context(), e.acc[name]); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) scopeTo(p models.ID) { e.get("/scope?to=" + string(p)) }

// ---- Snapshot ----

// T-92.1
func TestStep92_T01_AddAccountSecondary(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts")
	if !d.Find("#add").HasClass("secondary") {
		t.Error("+ Add account is not secondary")
	}
	snap := d.Find(`[data-testid=snapshot-btn]`)
	if snap.HasClass("secondary") || snap.Next().Length() == 0 || snap.Next().AttrOr("id", "") != "add" {
		t.Error("Take snapshot must stay primary and sit left of + Add account")
	}
}

// T-92.2: the Change header names the month every shown change compares with.
func TestStep92_T02_ChangeHeader(t *testing.T) {
	head := func(e *env) string {
		d, _ := e.page("/accounts")
		return strings.TrimSpace(d.Find(".arow.h").First().Find("span").Last().Text())
	}
	e := newSeeded(t) // Sir: Jan and Feb; Priya has no check-in
	if got := head(e); got != "Change vs Jan" {
		t.Errorf("Sir's two check-ins: %q", got)
	}
	// Priya's latest two are Dec and Feb: the months differ
	e.ckin(e.priya.ID, "2026-12-31", 0, nil, map[string]int64{"SBI Savings": 10000})
	e.ckin(e.priya.ID, "2027-02-28", 0, nil, map[string]int64{"SBI Savings": 20000})
	if got := head(e); got != "Change vs last check-in" {
		t.Errorf("staggered: %q", got)
	}

	// one check-in: every row is "new"
	e = newSeeded(t)
	e.ckin(e.priya.ID, "2027-02-28", 0, nil, map[string]int64{"SBI Savings": 20000})
	e.scopeTo(e.priya.ID)
	if got := head(e); got != "Change" {
		t.Errorf("one check-in: %q", got)
	}

	// an archived account does not decide the header: Old Savings was last checked in Dec, its change is vs Nov
	e = newSeeded(t)
	e.addAccount("Old Savings", "savings", e.priya.ID, "", "")
	e.ckin(e.priya.ID, "2026-11-30", 0, nil, map[string]int64{"SBI Savings": 10000, "Old Savings": 5000})
	e.ckin(e.priya.ID, "2026-12-31", 0, nil, map[string]int64{"SBI Savings": 10000, "Old Savings": 5000})
	e.archive("Old Savings")
	e.ckin(e.priya.ID, "2027-02-28", 0, nil, map[string]int64{"SBI Savings": 20000})
	e.scopeTo(e.priya.ID)
	if got := head(e); got != "Change vs Dec" {
		t.Errorf("archived account counted: %q", got)
	}
}

// T-92.3: the brokerage row counts its active holdings.
func TestStep92_T03_HoldingCount(t *testing.T) {
	kind := func(e *env) string {
		d, _ := e.page("/accounts")
		return strings.TrimSpace(d.Find(`[data-testid=brk-sum] .kind small`).Text())
	}
	e := newSeeded(t)
	if got := kind(e); got != "1 holding" {
		t.Errorf("one holding: %q", got)
	}
	e.addAccount("Axis Bluechip", "mutual_fund", e.sir.ID, "Zerodha Coin", "")
	e.ckin(e.sir.ID, "2027-03-31", 0, nil, map[string]int64{"Zerodha Coin": 20000, "PPFAS Flexi Cap": 50000, "Axis Bluechip": 30000})
	if got := kind(e); got != "2 holdings" {
		t.Errorf("two holdings: %q", got)
	}
	d, _ := e.page("/accounts")
	if got := strings.TrimSpace(d.Find(`[data-testid=brk-sum] .val`).Text()); got != "₹1,00,000" { // unused funds are in the value, not in the count
		t.Errorf("value = %q", got)
	}
	e.archive("Axis Bluechip")
	if got := kind(e); got != "1 holding" {
		t.Errorf("archived holding counted: %q", got)
	}
	// a brokerage without holdings is a plain row with no count
	e.addAccount("Groww", "brokerage", e.sir.ID, "", "")
	d, _ = e.page("/accounts")
	if row := d.Find(`[data-testid=acct-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), "Groww") }); row.Length() != 1 || strings.Contains(row.Find(".kind").Text(), "holding") {
		t.Errorf("Groww row = %q", row.Text())
	}
}

// ---- Commitments ----

func TestStep92_T05_ordinal(t *testing.T) {
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 31: "31st"} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
}

// T-92.5: due text reads as a sentence.
func TestStep92_T05_DueText(t *testing.T) {
	e := newSeeded(t)
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "8,000", string(e.acc["PPFAS Flexi Cap"]), url.Values{"autopay": {"1"}}))
	e.post("/commitments", commitForm(e, "Insurance", "bills", "12,000", "", url.Values{"frequency": {"yearly"}, "due_month": {"6"}}))
	e.post("/commitments", commitForm(e, "Laptop", "bills", "50,000", "", url.Values{"payment": {"one-time"}, "due_on": {"2027-12"}, "due_day": {"1"}}))
	d, _ := e.page("/commitments")
	row := func(name string) string {
		return strings.Join(strings.Fields(d.Find(`[data-testid=commitment-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), name) }).Text()), " ")
	}
	for name, want := range map[string]string{"PPFAS SIP": "Monthly on the 5th · autopay", "Insurance": "Yearly on 5 Jun", "Laptop": "Once on 1 Dec 2027"} {
		if got := row(name); !strings.Contains(got, want) {
			t.Errorf("%s row = %q, want %q", name, got, want)
		}
	}
	if strings.Contains(d.Text(), "monthly") && strings.Contains(d.Find(`[data-testid=commitment-row]`).Text(), "day ") {
		t.Error("old wording still shown")
	}
}

// T-92.6 (odd value on purpose: rounding): ₹1,000 a year is ₹83.33 a month.
func TestStep92_T06_WholeRupees(t *testing.T) {
	e := newSeeded(t)
	e.post("/commitments", commitForm(e, "Domain", "bills", "1,000", "", url.Values{"frequency": {"yearly"}, "due_month": {"6"}}))
	d, _ := e.page("/commitments")
	for _, id := range []string{"kpi-commit-bills", "kpi-commit-monthly"} {
		v := d.Find(`[data-testid=` + id + `]`)
		if v.AttrOr("data-paise", "") != "8300" || v.AttrOr("title", "") != "₹83" || strings.Contains(v.Text(), ".") {
			t.Errorf("%s = paise %q title %q text %q", id, v.AttrOr("data-paise", ""), v.AttrOr("title", ""), v.Text())
		}
	}
	if got := text(d, `[data-testid=kpi-commit-yearly]`); got != "₹1,000 a year" {
		t.Errorf("yearly = %q", got)
	}
}

// T-92.7: each row has one dot in its type tile's colour.
func TestStep92_T07_RowDots(t *testing.T) {
	e := newSeeded(t)
	e.post("/commitments", commitForm(e, "Home EMI", "debt", "30,000", string(e.acc["Home loan"]), nil))
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "8,000", string(e.acc["PPFAS Flexi Cap"]), nil))
	e.post("/commitments", commitForm(e, "Netflix", "subscription", "800", "", nil))
	e.post("/commitments", commitForm(e, "Electricity", "bills", "1,200", "", nil))
	d, _ := e.page("/commitments")
	for name, want := range map[string]string{"Home EMI": "loans", "PPFAS SIP": "invested", "Netflix": "spending", "Electricity": "cash"} {
		row := d.Find(`[data-testid=commitment-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), name) })
		dot := row.Find(".sq")
		if dot.Length() != 1 || !strings.Contains(dot.AttrOr("style", ""), "var(--"+want+")") {
			t.Errorf("%s dots = %d, style %q, want %s", name, dot.Length(), dot.AttrOr("style", ""), want)
		}
	}
}

// ---- Loans ----

// loansEnv: Sir has a home loan (₹20,00,000 left, EMI ₹30,000) and a car loan with no statement figure
// (principal ₹5,00,000, EMI ₹10,000); Priya has a paid-off loan (EMI ₹5,000).
func loansEnv(t *testing.T) *env {
	t.Helper()
	e := newSeeded(t)
	ctx := t.Context()
	mk := func(name string, owner models.ID, principal, emi int64, cur string) {
		a, err := e.deps.Ledger.CreateAccount(ctx, ledgerLoan(name, owner, principal, emi, cur))
		if err != nil {
			t.Fatal(err)
		}
		e.acc[name] = a.ID
	}
	mk("Priya loan", e.priya.ID, rupees(100000), rupees(5000), "")
	e.ckin(e.sir.ID, "2027-03-31", 0, nil, map[string]int64{"Home loan": 2000000})
	e.ckin(e.priya.ID, "2027-03-31", 0, nil, map[string]int64{"SBI Savings": 100000, "Priya loan": 0})
	mk("Car loan", e.sir.ID, rupees(500000), rupees(10000), "") // added after the check-in: no statement figure yet
	return e
}

// T-92.9
func TestStep92_T09_ScheduleVariance(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/loans")
	g := d.Find(`[data-testid=stat-gap]`)
	if got := text(d, `[data-testid=stat-gap] .k`); got != "Schedule variance" || strings.Contains(g.Text(), "Gap") {
		t.Errorf("label = %q", got)
	}
}

// T-92.10
func TestStep92_T10_LoansTotal(t *testing.T) {
	e := loansEnv(t)
	total := func() string {
		d, _ := e.page("/loans")
		return strings.TrimSpace(d.Find(`[data-testid=loans-total]`).Text())
	}
	e.scopeTo(e.sir.ID)
	if got := total(); !strings.Contains(got, "₹25,00,000 outstanding") || !strings.Contains(got, "₹40,000 EMI a month") {
		t.Errorf("Sir = %q", got)
	}
	e.scopeTo(e.priya.ID) // paid off: no EMI
	if got := total(); !strings.Contains(got, "₹0 outstanding") || !strings.Contains(got, "₹0 EMI a month") {
		t.Errorf("Priya = %q", got)
	}
	e.get("/scope?to=household")
	if got := total(); !strings.Contains(got, "₹25,00,000 outstanding") || !strings.Contains(got, "₹40,000 EMI a month") {
		t.Errorf("household = %q", got)
	}
	// no loans, no line
	e = newSeeded(t)
	e.scopeTo(e.priya.ID)
	if d, _ := e.page("/loans"); d.Find(`[data-testid=loans-total]`).Length() != 0 {
		t.Error("line shown without loans")
	}
}

// T-92.11: a USD loan at the check-in's rate; a EUR loan with no rate is left out.
func TestStep92_T11_LoansTotalCurrency(t *testing.T) {
	e := newSeeded(t)
	us, err := e.deps.Ledger.CreateAccount(t.Context(), ledgerLoan("US loan", e.priya.ID, 200000, 10000, "USD")) // $2,000, EMI $100
	if err != nil {
		t.Fatal(err)
	}
	f := url.Values{"profile": {string(e.priya.ID)}, "date": {"2027-03-31"}, "acc." + string(e.acc["SBI Savings"]): {"1,00,000"}, "acc." + string(us.ID): {"1,000"}, "fx.USD": {"84"}}
	if resp, body := e.post("/checkins", f); resp.StatusCode != 303 {
		t.Fatalf("check-in = %d %s", resp.StatusCode, body)
	}
	e.scopeTo(e.priya.ID)
	d, _ := e.page("/loans")
	if got := text(d, `[data-testid=loans-total]`); !strings.Contains(got, "₹84,000 outstanding") || !strings.Contains(got, "₹8,400 EMI a month") || strings.Contains(got, "left out") {
		t.Errorf("USD = %q", got)
	}
	if _, err := e.deps.Ledger.CreateAccount(t.Context(), ledgerLoan("EU loan", e.priya.ID, 100000, 5000, "EUR")); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/loans")
	if got := text(d, `[data-testid=loans-total]`); !strings.Contains(got, "₹84,000 outstanding") || !strings.Contains(got, "1 left out: no rate yet") {
		t.Errorf("EUR = %q", got)
	}
}

// ---- Insights ----

// T-92.12: the chart's milestone text gives years, the same as the ETA table.
func TestStep92_T12_MarkerYears(t *testing.T) {
	e := insightsEnv(t)
	d, _ := e.page("/insights")
	var chart struct {
		Markers []struct{ Label, Month, Years string }
	}
	if err := json.Unmarshal([]byte(d.Find(`#insight-projection`).Text()), &chart); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for i, m := range chart.Markers {
		if m.Month == "" {
			continue
		}
		seen++
		cell := strings.TrimSpace(d.Find(`[data-testid=insight-eta]`).Eq(i).Find("td").Last().Text())
		if m.Years == "" || m.Years != cell || !strings.HasSuffix(m.Years, " yrs") {
			t.Errorf("marker %s years = %q, ETA table = %q", m.Label, m.Years, cell)
		}
	}
	if seen == 0 {
		t.Error("no marker with an ETA to check")
	}
}

// ---- Reports ----

// reportsEnv: Priya alone, baseline Jun, then Jul and Aug (T-92.14 numbers). Her accounts: SBI Savings (cash), FD, a loan.
func reportsEnv(t *testing.T) *env {
	t.Helper()
	e := newSeeded(t)
	e.addAccount("Priya FD", "fixed_deposit", e.priya.ID, "", "")
	a, err := e.deps.Ledger.CreateAccount(t.Context(), ledgerLoan("Priya loan", e.priya.ID, rupees(1000000), rupees(30000), ""))
	if err != nil {
		t.Fatal(err)
	}
	e.acc["Priya loan"] = a.ID
	e.ckin(e.priya.ID, "2026-06-30", 0, nil, map[string]int64{"SBI Savings": 100000, "Priya FD": 0, "Priya loan": 1000000})
	e.ckin(e.priya.ID, "2026-07-31", 100000, map[string]int64{"Priya FD": 20000, "Priya loan": 30000}, map[string]int64{"SBI Savings": 140000, "Priya FD": 20000, "Priya loan": 970000})
	e.ckin(e.priya.ID, "2026-08-31", 200000, map[string]int64{"Priya FD": 40000, "Priya loan": 30000}, map[string]int64{"SBI Savings": 240000, "Priya FD": 60000, "Priya loan": 940000})
	e.scopeTo(e.priya.ID)
	return e
}

func cell(row *goquery.Selection, col string) string {
	return strings.Join(strings.Fields(row.Find(`[data-col=`+col+`]`).Text()), " ")
}

// T-92.14 and the baseline / empty-month half of T-92.15: May and Sep have no check-in, Jun is the baseline.
func TestStep92_T14_MonthlyAvg(t *testing.T) {
	e := reportsEnv(t)
	d, _ := e.page("/reports?tab=summary&from=2026-05&to=2026-09")
	avg := d.Find(`[data-testid=sum-avg]`)
	if avg.Length() != 1 || !strings.Contains(avg.Find("td").First().Text(), "Monthly avg") {
		t.Fatalf("avg row = %q", avg.Text())
	}
	for col, want := range map[string]string{"money-in": "₹1,50,000", "money-out": "₹50,000 · 33%EMI ₹30,000 / Other ₹20,000", "invested": "₹30,000 · 20%", "cash": "₹70,000 · 47%"} {
		if got := cell(avg, col); got != want {
			t.Errorf("avg %s = %q, want %q", col, got, want)
		}
	}
	total := d.Find(`[data-testid=sum-total]`)
	pctRe := regexp.MustCompile(`· (-?\d+)%`)
	for _, col := range []string{"money-out", "invested", "cash"} { // same percentages as the total row
		if a, b := pctRe.FindString(cell(total, col)), pctRe.FindString(cell(avg, col)); a == "" || a != b {
			t.Errorf("%s: total %q, avg %q", col, cell(total, col), cell(avg, col))
		}
	}
	if strings.Contains(avg.Text(), "owed on card") {
		t.Error("avg row shows a card balance")
	}
	if got := d.Find(`[data-testid=sum-total]`).Next(); got.AttrOr("data-testid", "") != "sum-avg" {
		t.Error("avg row is not directly under the total")
	}
}

// T-92.15: one counted month or none: no average. Odd value on purpose (rounding): ₹1,00,000 over 3 months.
func TestStep92_T15_AvgNeedsTwoMonths(t *testing.T) {
	e := reportsEnv(t)
	for _, q := range []string{"from=2026-06&to=2026-07", "from=2026-06&to=2026-06", "from=2026-09&to=2026-09"} {
		if d, _ := e.page("/reports?tab=summary&" + q); d.Find(`[data-testid=sum-avg]`).Length() != 0 {
			t.Errorf("%s shows an average", q)
		}
	}
	e = newSeeded(t)
	e.addAccount("Priya FD", "fixed_deposit", e.priya.ID, "", "")
	e.ckin(e.priya.ID, "2026-06-30", 0, nil, map[string]int64{"SBI Savings": 100000, "Priya FD": 0})
	e.ckin(e.priya.ID, "2026-07-31", 100000, map[string]int64{"Priya FD": 10000}, map[string]int64{"SBI Savings": 190000, "Priya FD": 10000})
	e.ckin(e.priya.ID, "2026-08-31", 0, nil, map[string]int64{"SBI Savings": 190000, "Priya FD": 10000})
	e.ckin(e.priya.ID, "2026-09-30", 0, nil, map[string]int64{"SBI Savings": 190000, "Priya FD": 10000})
	e.scopeTo(e.priya.ID)
	d, _ := e.page("/reports?tab=summary&from=2026-06&to=2026-09")
	avg := d.Find(`[data-testid=sum-avg]`)
	in, inv, cash, out := cell(avg, "money-in"), cell(avg, "invested"), cell(avg, "cash"), cell(avg, "money-out")
	if !strings.HasPrefix(in, "₹33,333") || !strings.HasPrefix(inv, "₹3,333") || !strings.HasPrefix(cash, "₹30,000") || !strings.HasPrefix(out, "₹0") {
		t.Errorf("avg = %q | %q | %q | %q", in, out, inv, cash) // 33,333 = 0 + 3,333 + 30,000
	}
}

// T-92.16 and T-92.17: presets end at the Scope's latest check-in month; the matching one is marked.
func TestStep92_T16_Presets(t *testing.T) {
	ranges := func(e *env, path string) (map[string][2]string, string) {
		d, _ := e.page(path)
		out, on := map[string][2]string{}, ""
		for _, id := range []string{"3m", "6m", "1y", "fy"} {
			a := d.Find(`[data-testid=preset-` + id + `]`)
			if a.Length() != 1 || a.Is("a") == false {
				t.Fatalf("preset-%s missing or not a link", id)
			}
			u := mustURL(a.AttrOr("href", ""))
			out[id] = [2]string{u.Query().Get("from"), u.Query().Get("to")}
			if a.HasClass("on") {
				on += id + " "
			}
		}
		return out, strings.TrimSpace(on)
	}
	e := newSeeded(t)
	e.ckin(e.priya.ID, "2026-11-30", 0, nil, map[string]int64{"SBI Savings": 10000})
	e.scopeTo(e.priya.ID) // latest Nov 2026
	got, on := ranges(e, "/reports")
	want := map[string][2]string{"3m": {"2026-09", "2026-11"}, "6m": {"2026-06", "2026-11"}, "1y": {"2025-12", "2026-11"}, "fy": {"2026-04", "2026-11"}}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("Nov 2026 %s = %v, want %v", k, got[k], w)
		}
	}
	if on != "6m" { // T-92.17: 6M on opening
		t.Errorf("marked on open = %q", on)
	}
	if got2, on := ranges(e, "/reports?tab=summary&from=2026-08&to=2026-10"); fmt.Sprint(got2) != fmt.Sprint(got) || on != "" { // custom range: none marked, presets unchanged
		t.Errorf("custom range: marked %q, presets %v", on, got2)
	}
	if _, on := ranges(e, "/reports?tab=summary&from=2026-09&to=2026-11"); on != "3m" {
		t.Errorf("3M range marked %q", on)
	}

	e = newSeeded(t) // household latest Feb 2027 (Sir's)
	if got, _ := ranges(e, "/reports"); got["fy"] != [2]string{"2026-04", "2027-02"} {
		t.Errorf("Feb 2027 fy = %v", got["fy"])
	}
	e.ckin(e.priya.ID, "2027-04-30", 0, nil, map[string]int64{"SBI Savings": 10000})
	if got, _ := ranges(e, "/reports"); got["fy"] != [2]string{"2027-04", "2027-04"} {
		t.Errorf("Apr 2027 fy = %v", got["fy"])
	}
	e.ckin(e.priya.ID, "2027-06-30", 0, nil, map[string]int64{"SBI Savings": 10000}) // 3M and FY are both Apr to Jun
	if _, on := ranges(e, "/reports?tab=summary&from=2027-04&to=2027-06"); on != "3m" {
		t.Errorf("Jun 2027 marked %q, want only 3m", on)
	}
}

// ---- Dashboard ----

// rateEnv: Priya alone with a baseline in Sep and one check-in per month after, each saving the given amount of a ₹1,00,000 income.
func rateEnv(t *testing.T, income int64, saved ...int64) *env {
	t.Helper()
	e := newSeeded(t)
	bal := int64(100000)
	e.ckin(e.priya.ID, "2026-09-30", 0, nil, map[string]int64{"SBI Savings": bal})
	for i, s := range saved {
		bal += s
		e.ckin(e.priya.ID, []string{"2026-10-31", "2026-11-30"}[i], income, nil, map[string]int64{"SBI Savings": bal})
	}
	e.scopeTo(e.priya.ID)
	return e
}

// T-92.18
func TestStep92_T18_RateChange(t *testing.T) {
	line := func(e *env) (string, string, string) {
		d, _ := e.page("/")
		k := d.Find(`[data-testid=kpi-rate-delta]`)
		return strings.TrimSpace(k.Text()), k.AttrOr("class", ""), text(d, `[data-testid=kpi-rate]`)
	}
	for _, c := range []struct {
		oct, nov    int64
		want, class string
	}{{40000, 55000, "▲ 15 pts vs Oct", "good"}, {55000, 40000, "▼ 15 pts vs Oct", "bad"}, {40000, 40000, "No change vs Oct", "muted"}} {
		e := rateEnv(t, 100000, c.oct, c.nov)
		got, class, _ := line(e)
		if got != c.want || !strings.Contains(class, c.class) {
			t.Errorf("%d -> %d: %q (%s), want %q (%s)", c.oct, c.nov, got, class, c.want, c.class)
		}
		if d, _ := e.page("/"); !strings.Contains(d.Find(".kpi").Text(), "(invested + cash left) ÷ money in") {
			t.Error("formula line gone")
		}
	}
	// Oct has a check-in but no money in; only a baseline; no check-in at all: no change line
	e := rateEnv(t, 0, 40000, 55000)
	if got, _, _ := line(e); got != "" {
		t.Errorf("no money in: %q", got)
	}
	e = newSeeded(t) // Priya: baseline in Oct, a real Nov
	e.ckin(e.priya.ID, "2026-10-31", 0, nil, map[string]int64{"SBI Savings": 100000})
	e.ckin(e.priya.ID, "2026-11-30", 100000, nil, map[string]int64{"SBI Savings": 150000})
	e.scopeTo(e.priya.ID)
	if got, _, _ := line(e); got != "" {
		t.Errorf("baseline Oct: %q", got)
	}
	e = newSeeded(t)
	e.ckin(e.priya.ID, "2026-11-30", 100000, nil, map[string]int64{"SBI Savings": 150000})
	e.scopeTo(e.priya.ID)
	if got, _, _ := line(e); got != "" {
		t.Errorf("no Oct check-in: %q", got)
	}
}

// T-92.19: goals by target date on the Dashboard, undated last, ties and undated in their current order; the Goals page keeps its order.
func TestStep92_T19_GoalOrder(t *testing.T) {
	e := newSeeded(t)
	for _, g := range []struct{ name, on string }{{"Dec A", "2027-12-31"}, {"Undated A", ""}, {"Mar", "2027-03-31"}, {"Undated B", ""}, {"Dec B", "2027-12-31"}} {
		if _, err := e.deps.Goals.CreateGoal(t.Context(), goalInput(g.name, rupees(1000000), g.on, []models.ID{e.sir.ID}, models.Allocation{AccountID: e.acc["FD1"], ShareBP: 1000})); err != nil {
			t.Fatal(err)
		}
	}
	names := func(path, sel string) []string {
		d, _ := e.page(path)
		return d.Find(sel).Map(func(_ int, s *goquery.Selection) string { return strings.TrimSpace(s.Text()) })
	}
	if got := strings.Join(names("/", `[data-testid=goal] .gname`), ","); got != "Mar,Dec A,Dec B,Undated A,Undated B" {
		t.Errorf("dashboard = %s", got)
	}
	if got := strings.Join(names("/goals", `[data-testid=goal-card] h3`), ","); strings.HasPrefix(got, "Mar,") {
		t.Errorf("Goals page was sorted: %s", got)
	}
}

// T-92.20: the dashboard bar uses the Goals page's band colour.
func TestStep92_T20_GoalBarColour(t *testing.T) {
	e := newSeeded(t) // FD1 is ₹1,00,000
	g, err := e.deps.Goals.CreateGoal(t.Context(), goalInput("Band", rupees(300000), "", []models.ID{e.sir.ID}, models.Allocation{AccountID: e.acc["FD1"], ShareBP: 10000}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		target int64
		want   string
	}{{300000, "var(--loans)"}, {294100, "var(--warn)"}, {151500, "var(--warn)"}, {149200, "var(--income)"}, {100000, "var(--income)"}} { // 33%, 34%, 66%, 67%, achieved
		if _, err := e.deps.Goals.EditGoal(t.Context(), g.ID, goalInput("Band", rupees(c.target), "", []models.ID{e.sir.ID}, models.Allocation{AccountID: e.acc["FD1"], ShareBP: 10000})); err != nil {
			t.Fatal(err)
		}
		d, _ := e.page("/")
		dash := d.Find(`[data-testid=goal] .bar > i`).AttrOr("style", "")
		gp, _ := e.page("/goals")
		card := gp.Find(`[data-testid=goal-card] .bar > i`).AttrOr("style", "")
		if !strings.Contains(dash, "background:"+c.want) || !strings.Contains(card, "background:"+c.want) {
			t.Errorf("target %d: dashboard %q, goals %q, want %s", c.target, dash, card, c.want)
		}
	}
}

// ---- Goals ----

// T-92.22
func TestStep92_T22_ChipTitle(t *testing.T) {
	e := newSeeded(t)
	if _, err := e.deps.Goals.CreateGoal(t.Context(), goalInput("Trip", rupees(1000000), "", []models.ID{e.sir.ID}, models.Allocation{AccountID: e.acc["HDFC Salary"], ShareBP: 10000})); err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/goals")
	chip := d.Find(`[data-testid=goal-card] .chip`).First()
	if !strings.Contains(chip.Text(), "₹2.9 L") || chip.AttrOr("title", "") != "₹2,90,000" {
		t.Errorf("chip %q title %q", chip.Text(), chip.AttrOr("title", ""))
	}
}

// ---- Text ----

// T-92.23: nothing under 12px, darker muted text, and the same in the app's chart scripts.
func TestStep92_T23_TextSize(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile("../../../web/static/" + p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	css := read("css/app.css")
	for _, m := range regexp.MustCompile(`font(?:-size)?:\s*(?:[a-z-]+\s+)?(\d+(?:\.\d+)?)px`).FindAllStringSubmatch(css, -1) {
		if n, _ := strconv.ParseFloat(m[1], 64); n < 12 {
			t.Errorf("app.css has %q", m[0])
		}
	}
	if !strings.Contains(css, "--muted:#52525b") {
		t.Error("--muted is not #52525b")
	}
	for _, f := range []string{"js/charts.js", "js/insights.js", "js/reports.js"} {
		js := read(f)
		for _, m := range regexp.MustCompile(`fontSize:\s*(\d+)`).FindAllStringSubmatch(js, -1) {
			if n, _ := strconv.Atoi(m[1]); n < 12 {
				t.Errorf("%s has %q", f, m[0])
			}
		}
		if strings.Contains(js, "#71717a") {
			t.Errorf("%s still has #71717a", f)
		}
	}
}

// ledgerLoan is a home-loan account for the step 92 fixtures; principal and emi in paise.
func ledgerLoan(name string, owner models.ID, principal, emi int64, currency string) ledger.CreateAccountInput {
	return ledger.CreateAccountInput{ProfileID: owner, Name: name, Kind: "home_loan", Currency: currency,
		Loan: &models.LoanTerms{Principal: principal, AnnualRatePPM: 85_000, TenureMonths: 180, StartOn: "2027-01-05", EMI: emi}}
}
