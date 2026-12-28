package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
)

// T-13.3: each page shows real data from "Shubham's February": the same numbers the UI fixtures
// and the usecase tests use (money out 50,000, cash left 90,000, EMI 30,000, ...).

func TestDashboard_T13_03(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	if got := text(d, `.pagehead .monthnav b`); got != "Feb 2027" {
		t.Fatalf("month = %q (default is the latest month with check-ins)", got)
	}
	paise := func(label string) string {
		v, _ := d.Find(`[data-testid=kpi-` + label + `]`).Attr("data-paise")
		return v
	}
	if paise("money-in") != "15000000" || paise("money-out") != "5000000" || d.Find(`[data-testid=kpi-invested]`).Length() != 0 {
		t.Errorf("KPIs = money in %s money out %s", paise("money-in"), paise("money-out"))
	}
	if got := text(d, `[data-testid=kpi-rate]`); got != "67%" { // (10,000 invested + 90,000 cash left) / 1,50,000 (D-139)
		t.Errorf("savings rate = %q", got)
	}
	// the funnel adds up per D-139 and names every sink (UT-3.2)
	data := d.Find(`#sankey-data`).Text()
	for _, n := range []string{"EMI", "Other", "Invested", "Cash left", "Salary"} {
		if !strings.Contains(data, `"name":"`+n+`"`) {
			t.Errorf("sankey lacks %q", n)
		}
	}
	// Priya has not checked in for February: a due chip, and her state in the note
	if got := text(d, `[data-testid=due-chip]`); got != "Check-in due · Priya" {
		t.Errorf("due chip = %q", got)
	}
	if note := text(d, `[data-testid=funnel-note]`); !strings.Contains(note, "Shubham 28 Feb") || !strings.Contains(note, "Priya: no check-in yet") {
		t.Errorf("funnel note = %q", note)
	}
	// net worth: assets 4,51,000 - liabilities 30,20,000
	if v, _ := d.Find(`[data-testid=nw-value]`).Attr("data-paise"); v != "-256900000" {
		t.Errorf("net worth = %q", v)
	}
	if !d.Find(`[data-testid=nw-value]`).Closest(".kpigroup").HasClass("tone-neg") {
		t.Error("negative net worth card is not tinted red")
	}
	// an empty month shows the empty state with a link to start the check-in (UT-3.3)
	d, _ = e.page("/?month=2026-06")
	if d.Find(`[data-testid=dash-empty]`).Length() != 1 {
		t.Error("no empty state for a month without check-ins")
	}
	// January is a baseline: no flows to draw (the funnel says so)
	d, _ = e.page("/?month=2027-01")
	if !strings.Contains(text(d, `[data-testid=dash-warning]`), "baseline") {
		t.Errorf("baseline month: %q", text(d, `[data-testid=dash-warning]`))
	}
	// the next-month arrow stops at the latest month
	d, _ = e.page("/")
	if d.Find(`a[data-testid=month-next]`).Length() != 0 {
		t.Error("› offered past the latest month")
	}
}

func TestDashboard_NegativeSpendingWarns(t *testing.T) {
	e := newSeeded(t)
	mar := e.feb
	mar.ID, mar.CheckedOn, mar.Transactions = "", "2027-03-31", nil
	mar.Balances = nil
	for _, b := range e.feb.Balances {
		if b.AccountID == e.acc["HDFC Salary"] {
			b.Amount = rupees(475000) // FD matured into HDFC with no withdrawal recorded
		}
		if b.AccountID == e.acc["FD1"] {
			b.Amount = 0
		}
		mar.Balances = append(mar.Balances, b)
	}
	saved, err := e.deps.Checkins.Create(t.Context(), mar)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/")
	w := text(d, `[data-testid=dash-warning]`)
	if !strings.Contains(w, "negative") || d.Find(`#sankey-data`).Length() != 0 {
		t.Fatalf("warning = %q, sankey drawn: %v", w, d.Find(`#sankey-data`).Length() != 0)
	}
	if href, _ := d.Find(`[data-testid=dash-warning] a`).Attr("href"); href != "/checkins/"+string(saved.ID) {
		t.Errorf("warning link = %q", href)
	}
}

func TestTransactions_T13_03(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/transactions") // the clock reads 10 Mar 2027: the default range is Dec to Mar
	blocks := d.Find(`[data-testid=tx-block]`)
	if blocks.Length() != 2 { // Shubham's February, and January's baseline
		t.Fatalf("blocks = %d", blocks.Length())
	}
	feb := blocks.First()
	rows := feb.Find(`[data-testid=tx-row]`)
	if rows.Length() != 2 || !strings.Contains(rows.First().Text(), "Groceries") || !strings.Contains(rows.First().Text(), "₹12,000") {
		t.Errorf("rows = %q", feb.Find(`[data-testid=tx-row]`).Text())
	}
	foot := feb.Find(".txfoot").Text()
	for _, want := range []string{"Spent ₹50,000", "tracked ₹17,000", "loan interest ₹25,000", "untracked ₹8,000 · 32%"} {
		if !strings.Contains(foot, want) {
			t.Errorf("footer %q lacks %q", foot, want)
		}
	}
	if href, _ := feb.Find(`a.edit`).Attr("href"); href != "/checkins/"+string(e.feb.ID) {
		t.Errorf("edit link = %q", href)
	}
	d, _ = e.page("/transactions?category=Groceries")
	if d.Find(`[data-testid=tx-row]`).Length() != 1 {
		t.Errorf("category filter: %d rows", d.Find(`[data-testid=tx-row]`).Length())
	}
	d, _ = e.page("/transactions?kind=withdrawals")
	if d.Find(`[data-testid=tx-empty]`).Length() != 1 {
		t.Error("withdrawals filter should find nothing")
	}
	d, _ = e.page("/transactions?saved=1")
	if d.Find(`[data-testid=flash]`).Length() != 1 {
		t.Error("no saved flash")
	}
	// Scope: Priya has nothing
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/transactions")
	if d.Find(`[data-testid=tx-empty]`).Length() != 1 {
		t.Error("Priya's scope shows Shubham's transactions")
	}
}

func TestAccounts_T13_03(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts")
	if got := text(d, `[data-testid=nw-assets]`); got != "₹4,51,000" {
		t.Errorf("assets = %q", got)
	}
	if got := text(d, `[data-testid=nw-liabilities]`); got != "₹30,20,000" {
		t.Errorf("liabilities = %q", got)
	}
	if got := text(d, `[data-testid=as-of]`); !strings.Contains(got, "Shubham 28 Feb") {
		t.Errorf("as of = %q", got)
	}
	row := func(name string) *goquery.Selection {
		return d.Find(`[data-testid=acct-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Find("b").Text(), name) })
	}
	hdfc := row("HDFC Salary")
	if !strings.Contains(hdfc.Text(), "₹2,90,000") || !strings.Contains(hdfc.Text(), "▲ ₹90,000") || !strings.Contains(hdfc.Find(".av").Text(), "HD") {
		t.Errorf("HDFC row = %q", hdfc.Text())
	}
	if !strings.Contains(row("PPFAS").Text(), "unlinked") || !row("PPFAS").HasClass("child") {
		t.Errorf("PPFAS row = %q (class %v)", row("PPFAS").Text(), row("PPFAS").AttrOr("class", ""))
	}
	card := row("ICICI Card")
	if !strings.Contains(card.Text(), "₹25,000") || !strings.Contains(card.Text(), "▲ ₹5,000") || card.Find(".bad").Length() != 1 {
		t.Errorf("card row = %q", card.Text())
	}
	if !strings.Contains(row("SBI Savings").Find(".new").Text(), "new") {
		t.Error("an account with no check-in is not marked new")
	}
	// archive and "Show archived"
	if resp, _ := e.post("/accounts/"+string(e.acc["Lent to Ramesh"])+"/archive", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("archive = %d", resp.StatusCode)
	}
	d, _ = e.page("/accounts?archived=1")
	if d.Find(`[data-testid=archived-row]`).Length() != 1 || strings.Contains(d.Find(`[data-testid=sheet]`).Text(), "Lent to Ramesh") {
		t.Error("archived account not moved to the archived list")
	}
}

func TestLoans_T13_03(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/loans")
	item := d.Find(`[data-testid=loan-item]`)
	if item.Length() != 1 || !strings.Contains(item.Text(), "Home loan") || !strings.Contains(item.Text(), "Shubham") {
		t.Fatalf("items = %q", item.Text())
	}
	if got := text(d, `[data-testid=stat-outstanding] .v`); got != "₹29,95,000" {
		t.Errorf("outstanding = %q", got)
	}
	if got := text(d, `[data-testid=stat-rate] .v`); got != "8.50% · ₹30,000" {
		t.Errorf("rate and EMI = %q", got)
	}
	rows := d.Find(`[data-testid=emi-row]`)
	if rows.Length() != 2 {
		t.Fatalf("rows = %d", rows.Length())
	}
	feb, jan := rows.First().Text(), rows.Last().Text()
	for _, want := range []string{"28 Feb 2027", "₹30,000", "₹25,000", "₹5,000", "₹29,95,000", "8.50%"} {
		if !strings.Contains(feb, want) {
			t.Errorf("February row %q lacks %q", feb, want)
		}
	}
	if !strings.Contains(jan, "baseline") {
		t.Errorf("first check-in not marked baseline: %q", jan)
	}
	if d.Find(`[data-testid=stat-payoff]`).Length() != 1 || d.Find(`[data-testid=rate-row]`).Length() != 1 {
		t.Error("projection or rate history missing")
	}
	if got := text(d, `[data-testid=terms]`); !strings.Contains(got, "₹30,00,000") || !strings.Contains(got, "180 months") {
		t.Errorf("terms = %q", got)
	}
	// Priya has no loans
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/loans")
	if d.Find(`[data-testid=loans-empty]`).Length() != 1 {
		t.Error("Priya sees a loan")
	}
}

func TestLoans_ChangeRate(t *testing.T) {
	e := newSeeded(t)
	id := string(e.acc["Home loan"])
	d, _ := e.page("/loans/" + id + "/rate")
	if d.Find(`input[name=rate]`).Length() != 1 || d.Find(`input[name=date]`).Length() != 1 {
		t.Fatal("drawer lacks the rate and date fields")
	}
	resp, _ := e.post("/loans/"+id+"/rate", url.Values{"rate": {"9.25"}, "date": {"2027-04-05"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/loans?loan="+id {
		t.Fatalf("save = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	d, _ = e.page("/loans?loan=" + id)
	if d.Find(`[data-testid=rate-row]`).Length() != 2 || !strings.Contains(text(d, `[data-testid=stat-rate] .v`), "9.25%") {
		t.Errorf("after the change: %q", text(d, `[data-testid=stat-rate] .v`))
	}
	// htmx gets HX-Redirect, not a 303 it would follow into the drawer
	req, _ := http.NewRequest("POST", e.ts.URL+"/loans/"+id+"/rate", strings.NewReader(url.Values{"rate": {"9.5"}, "date": {"2027-05-05"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	if resp, _ := e.do(req); resp.Header.Get("HX-Redirect") != "/loans?loan="+id {
		t.Errorf("HX-Redirect = %q", resp.Header.Get("HX-Redirect"))
	}
	for name, f := range map[string]url.Values{
		"same date": {"rate": {"9"}, "date": {"2027-04-05"}},
		"no rate":   {"rate": {""}, "date": {"2027-06-05"}},
		"bad date":  {"rate": {"9"}, "date": {"soon"}},
		"too high":  {"rate": {"150"}, "date": {"2027-06-05"}},
	} {
		resp, body := e.post("/loans/"+id+"/rate", f)
		if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, `class="err"`) {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
}

func (e *env) emergencyGoal() models.Goal {
	e.t.Helper()
	g, err := e.deps.Goals.CreateGoal(e.t.Context(), goalInput("Emergency fund", rupees(1000000), "", []models.ID{e.sir.ID},
		models.Allocation{AccountID: e.acc["FD1"], ShareBP: 10000}, models.Allocation{AccountID: e.acc["HDFC Salary"], ShareBP: 10000}))
	if err != nil {
		e.t.Fatal(err)
	}
	return g
}

func TestGoals_T13_03(t *testing.T) {
	e := newSeeded(t)
	e.emergencyGoal() // FD1 1,00,000 + HDFC 2,90,000 = 3,90,000 of 10,00,000
	d, _ := e.page("/goals")
	card := d.Find(`[data-testid=goal-card]`)
	if card.Length() != 1 {
		t.Fatalf("cards = %d", card.Length())
	}
	txt := card.Text()
	for _, want := range []string{"Emergency fund", "₹3.9 L", "of ₹10.0 L", "39%", "Target: No date set", "₹6.1 L left"} {
		if !strings.Contains(txt, want) {
			t.Errorf("card %q lacks %q", txt, want)
		}
	}
	if a := card.Find(".alloc"); !strings.Contains(a.Text(), "₹2.9 L") || strings.Contains(a.Text(), "=") || !strings.Contains(a.Text(), "100%") || a.Find(".pill").Length() != 0 {
		t.Errorf("funding = %q", a.Text()) // T-30.5: plain % beside the amount, no "=", no pill (D-079)
	}
	if got := card.Find(`[data-testid=progress]`).Text(); got != "39% complete" { // T-30.5
		t.Errorf("progress badge = %q", got)
	}
	// a goal on the Dashboard too
	d, _ = e.page("/")
	if !strings.Contains(text(d, `[data-testid=goal]`), "39%") {
		t.Errorf("dashboard goal = %q", text(d, `[data-testid=goal]`))
	}
}

func TestGoals_DrawerSaveArchive(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	d, _ := e.page("/goals/drawer")
	if d.Find(`input[name=member][value="`+sir+`"]`).Length() != 1 {
		t.Fatal("no member checkbox")
	}
	if d.Find(`[data-testid=alloc-row]`).Length() != 0 {
		t.Fatal("a new goal starts with no rows") // T-30.1
	}
	d.Find(`select[name=add] option`).Each(func(_ int, s *goquery.Selection) { // UT-8.2: no loan, no money lent, no card
		for _, bad := range []string{"Home loan", "Lent to Ramesh", "ICICI Card"} {
			if strings.Contains(s.Text(), bad) {
				t.Errorf("drawer offers %s", bad)
			}
		}
	})
	if o := d.Find(`select[name=add] option`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.HasPrefix(s.Text(), "HDFC Salary") }); o.Text() != "HDFC Salary · ₹2.9 L · 0% used by others · Shubham" {
		t.Errorf("add option = %q", o.Text()) // Household Scope appends the owner
	}
	form := url.Values{"name": {"House"}, "target": {"5,00,000"}, "date": {"2028-12"}, "member": {sir}, "pct." + string(e.acc["HDFC Salary"]): {"50"}}
	resp, _ := e.post("/goals", form)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/goals" {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	d, _ = e.page("/goals")
	if txt := d.Find(`[data-testid=goal-card]`).Text(); !strings.Contains(txt, "House") || !strings.Contains(txt, "₹1.5 L") || !strings.Contains(txt, "Dec 2028") {
		t.Errorf("card = %q", txt)
	}
	// over 100% across goals is refused with the account named, before the usecase has to
	other := url.Values{"name": {"Second"}, "target": {"1,00,000"}, "member": {sir}, "pct." + string(e.acc["HDFC Salary"]): {"60"}}
	resp, body := e.post("/goals", other)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "over 100%") || !strings.Contains(body, `value="Second"`) {
		t.Fatalf("over the cap = %d", resp.StatusCode)
	}
	for name, f := range map[string]url.Values{
		"no name":   {"name": {""}, "target": {"1"}, "member": {sir}},
		"no target": {"name": {"x"}, "target": {"abc"}, "member": {sir}},
		"no member": {"name": {"x"}, "target": {"1"}},
		"bad date":  {"name": {"x"}, "target": {"1"}, "member": {sir}, "date": {"soon"}},
	} {
		if resp, _ := e.post("/goals", f); resp.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}
	// the live preview recomputes the summary and the over-100% state
	resp, body = e.post("/goals/preview", url.Values{"target": {"5,00,000"}, "member": {sir}, "pct." + string(e.acc["HDFC Salary"]): {"100"}})
	if resp.StatusCode != 200 || !strings.Contains(body, "₹2,90,000") {
		t.Errorf("preview = %d %.200s", resp.StatusCode, body)
	}
	// archive and unarchive
	list, _ := e.deps.Goals.ListGoals(t.Context(), e.sirScope(), false)
	id := string(list[0].Goal.ID)
	if resp, _ := e.post("/goals/"+id+"/archive", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("archive = %d", resp.StatusCode)
	}
	d, _ = e.page("/goals?archived=1")
	if d.Find(`[data-testid=archived-goal]`).Length() != 1 || d.Find(`[data-testid=goal-card]`).Length() != 0 {
		t.Error("archived goal not listed apart")
	}
	if resp, _ := e.post("/goals/"+id+"/unarchive", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("unarchive = %d", resp.StatusCode)
	}
	// editing a saved goal opens it with its values
	d, _ = e.page("/goals/drawer?id=" + id)
	if d.Find(`input[name=name]`).AttrOr("value", "") != "House" || d.Find(`input[name=date]`).AttrOr("value", "") != "2028-12" {
		t.Errorf("edit drawer: %q / %q", d.Find(`input[name=name]`).AttrOr("value", ""), d.Find(`input[name=date]`).AttrOr("value", ""))
	}
}

func (e *env) sirScope() models.Scope {
	s, err := e.deps.Household.Profile(e.t.Context(), e.sir.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

func TestCheckinsList(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts?tab=history")
	rows := d.Find(`[data-testid=ci-row]`)
	if rows.Length() != 2 {
		t.Fatalf("rows = %d", rows.Length())
	}
	feb, jan := rows.First().Text(), rows.Last().Text()
	for _, want := range []string{"Feb 2027", "Shubham", "28 Feb", "₹50,000", "32%"} {
		if !strings.Contains(feb, want) {
			t.Errorf("Feb row %q lacks %q", feb, want)
		}
	}
	if !strings.Contains(jan, "Jan 2027") || !strings.Contains(jan, "₹0") {
		t.Errorf("Jan (baseline) row = %q", jan)
	}
	if href, _ := rows.First().Find(`[data-testid=edit]`).Attr("href"); href != "/checkins/"+string(e.feb.ID) {
		t.Errorf("edit link = %q", href)
	}
	// the clock reads March: both profiles still owe it
	var due []string
	d.Find(`[data-testid=ci-due]`).Each(func(_ int, s *goquery.Selection) { due = append(due, strings.TrimSpace(s.Find("span").First().Text())) })
	if len(due) != 2 {
		t.Errorf("due = %v", due)
	}
	// Priya's Scope lists nothing but owes a check-in
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/accounts?tab=history")
	if d.Find(`[data-testid=ci-row]`).Length() != 0 || d.Find(`[data-testid=ci-due]`).Length() != 1 {
		t.Error("Priya's list wrong")
	}
	// a negative-spending check-in is flagged (D-035)
	e.get("/scope?to=household")
	mar := e.feb
	mar.ID, mar.CheckedOn, mar.Transactions, mar.Balances = "", "2027-03-31", nil, nil
	for _, b := range e.feb.Balances {
		if b.AccountID == e.acc["HDFC Salary"] {
			b.Amount = rupees(475000)
		}
		mar.Balances = append(mar.Balances, b)
	}
	if _, err := e.deps.Checkins.Create(t.Context(), mar); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/accounts?tab=history")
	if d.Find(`[data-testid=warn]`).Length() != 1 || d.Find(`[data-testid=ci-due]`).Length() != 1 { // Shubham has now checked in for March
		t.Errorf("warnings %d, due %d", d.Find(`[data-testid=warn]`).Length(), d.Find(`[data-testid=ci-due]`).Length())
	}
}

func TestDashboard_WelcomeOnANewInstall(t *testing.T) { // D-10
	e := newEnv(t)
	e.post("/setup", url.Values{"username": {"shubham"}, "password": {pw}, "confirm": {pw}})
	d, _ := e.page("/")
	if d.Find(`[data-testid=dash-welcome]`).Length() != 1 || d.Find(`[data-testid=kpi-money-in]`).Length() != 0 {
		t.Fatal("no welcome on an install without check-ins")
	}
	if d.Find(`[data-testid=dash-welcome] a[href="/checkins/new"]`).Length() != 1 {
		t.Error("welcome has no link to the first check-in")
	}
}

func TestGoals_T30_Picker(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	fd, hdfc := string(e.acc["FD1"]), string(e.acc["HDFC Salary"])
	e.emergencyGoal() // uses FD1 and HDFC Salary at 100%
	// T-30.3: fully used accounts are disabled, in their own group
	d, _ := e.page("/goals/drawer")
	full := d.Find(`select[name=add] optgroup[label="Fully used by other goals"] option[disabled]`)
	if full.Length() != 2 || d.Find(`select[name=add] > option[disabled]`).Length() != 0 {
		t.Fatalf("fully used options = %d", full.Length())
	}
	// a brokerage is a container for holdings, not something that funds a goal (D-067)
	if d.Find(`select[name=add] option[value="`+string(e.acc["Zerodha Coin"])+`"]`).Length() != 0 {
		t.Error("brokerage offered as a goal funding account")
	}
	sel := d.Find(`select[name=add]`)
	if sel.AttrOr("aria-label", "") == "" || sel.AttrOr("hx-get", "") != "/goals/drawer" || sel.AttrOr("hx-include", "") != "#goalform" {
		t.Error("the dropdown re-renders the drawer")
	}
	// T-30.2: picking adds one empty row, which leaves the dropdown; remove brings it back
	ppfas := string(e.acc["PPFAS Flexi Cap"])
	d, _ = e.page("/goals/drawer?member=" + sir + "&name=X&add=" + ppfas)
	rows := d.Find(`[data-testid=alloc-row]`)
	if rows.Length() != 1 || rows.AttrOr("data-id", "") != ppfas || rows.Find(`input.pct`).AttrOr("value", "x") != "" {
		t.Fatalf("rows after add = %d", rows.Length())
	}
	if d.Find(`select[name=add] option[value="`+ppfas+`"]`).Length() != 0 {
		t.Error("shown account still in the dropdown")
	}
	if b := rows.Find(`button[name=remove]`); b.AttrOr("value", "") != ppfas || !strings.HasPrefix(b.AttrOr("aria-label", ""), "Remove ") {
		t.Error("no remove button")
	}
	d, _ = e.page("/goals/drawer?member=" + sir + "&name=X&pct." + ppfas + "=&remove=" + ppfas)
	if d.Find(`[data-testid=alloc-row]`).Length() != 0 || d.Find(`select[name=add] option[value="`+ppfas+`"]`).Length() != 1 {
		t.Error("remove did not return the account to the dropdown")
	}
	// T-30.4: the edit drawer shows only the saved allocations; saving unchanged keeps them
	list, _ := e.deps.Goals.ListGoals(t.Context(), e.sirScope(), false)
	id := string(list[0].Goal.ID)
	d, _ = e.page("/goals/drawer?id=" + id)
	if d.Find(`[data-testid=alloc-row]`).Length() != 2 {
		t.Fatalf("edit rows = %d", d.Find(`[data-testid=alloc-row]`).Length())
	}
	e.post("/goals", url.Values{"id": {id}, "name": {"Emergency fund"}, "target": {"10,00,000"}, "member": {sir}, "pct." + fd: {"100"}, "pct." + hdfc: {"100"}})
	if g, _ := e.deps.Goals.GetGoal(t.Context(), models.ID(id)); len(g.Allocations) != 2 {
		t.Errorf("allocations after unchanged save = %d", len(g.Allocations))
	}
	// a removed row means no allocation
	e.post("/goals", url.Values{"id": {id}, "name": {"Emergency fund"}, "target": {"10,00,000"}, "member": {sir}, "pct." + fd: {"100"}})
	if g, _ := e.deps.Goals.GetGoal(t.Context(), models.ID(id)); len(g.Allocations) != 1 {
		t.Errorf("allocations after removing one = %d", len(g.Allocations))
	}
}

// T-33.1, T-33.3 to T-33.6 through the drawer and the card. Progress is 3,90,000 of 10,00,000.
func TestGoals_T33_Milestone(t *testing.T) {
	e := newSeeded(t)
	g := e.emergencyGoal()
	save := func(target, milestone string) (int, string) {
		resp, body := e.post("/goals", url.Values{"id": {string(g.ID)}, "name": {"Emergency fund"}, "target": {target}, "milestone": {milestone}, "member": {string(e.sir.ID)},
			"pct." + string(e.acc["FD1"]): {"100"}, "pct." + string(e.acc["HDFC Salary"]): {"100"}})
		return resp.StatusCode, body
	}
	if d, _ := e.page("/goals"); d.Find(`[data-testid=milestone-mark]`).Length() != 0 || d.Find(`[data-testid=milestone-badge]`).Length() != 0 {
		t.Error("a goal without a milestone shows no marker or badge")
	}
	if code, _ := save("10,00,000", "5,00,000"); code != http.StatusSeeOther {
		t.Fatalf("save = %d", code)
	}
	d, _ := e.page("/goals")
	if m := d.Find(`[data-testid=milestone-mark]`); m.Length() != 1 || !strings.Contains(m.AttrOr("style", ""), "left:50.0%") || d.Find(`[data-testid=milestone-badge]`).Length() != 0 {
		t.Errorf("below the milestone: marker %q", m.AttrOr("style", ""))
	}
	if d, _ = e.page("/goals/drawer?id=" + string(g.ID)); d.Find(`input[name=milestone]`).AttrOr("value", "") != "5,00,000" {
		t.Error("the edit drawer shows the milestone")
	}
	if code, _ := save("10,00,000", "3,00,000"); code != http.StatusSeeOther {
		t.Fatalf("save = %d", code)
	}
	if d, _ = e.page("/goals"); !strings.Contains(text(d, `[data-testid=milestone-badge]`), "Milestone reached") {
		t.Error("progress 3.9 L passes the 3 L milestone")
	}
	for _, bad := range []string{"0", "-100", "10,00,000", "12,00,000", "abc"} {
		if code, body := save("10,00,000", bad); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Enter an amount above 0") {
			t.Errorf("milestone %q = %d", bad, code)
		}
	}
	if code, _ := save("3,00,000", "3,00,000"); code != http.StatusUnprocessableEntity { // lowering the target to the milestone
		t.Errorf("target = milestone = %d", code)
	}
	if code, _ := save("10,00,000", ""); code != http.StatusSeeOther {
		t.Errorf("clearing the milestone = %d", code)
	}
}

// T-36.3, T-36.1: KPIs show the full amount and the short form; goals sit in a column beside the funnel and net worth.
func TestDashboard_T36_Grid(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	if got := text(d, `[data-testid=kpi-money-in]`); !strings.Contains(got, "₹1,50,000") {
		t.Errorf("KPI lacks the full amount: %q", got)
	}
	if got := text(d, `[data-testid=kpi-money-in-short]`); got != "₹1.5 L" {
		t.Errorf("KPI short form = %q", got)
	}
	if v, _ := d.Find(`[data-testid=kpi-money-in]`).Attr("data-paise"); v != "15000000" {
		t.Errorf("data-paise = %q", v)
	}
	// T-99.7 (amends T-36): cards are direct children of the grid, in order; no wrappers
	if d.Find(`.dashmain, .dashgrid > aside`).Length() != 0 {
		t.Error("the grid still has .dashmain or an aside")
	}
	var classes []string
	d.Find(`.dashgrid > *`).Each(func(_ int, s *goquery.Selection) {
		for _, c := range []string{"funnelcard", "mixcard", "trendcard", "goalscard"} {
			if s.HasClass(c) {
				classes = append(classes, c)
			}
		}
	})
	if got := strings.Join(classes, ","); got != "funnelcard,mixcard,trendcard,goalscard" {
		t.Errorf("grid children = %s", got)
	}
	if d.Find(`.dashgrid > .funnelcard #sankey`).Length() != 1 || d.Find(`.dashgrid > .trendcard #nwchart`).Length() != 1 || d.Find(`.dashgrid > .mixcard[data-testid=asset-mix]`).Length() != 1 {
		t.Error("funnel, trend or asset mix is not a direct card of the grid")
	}
	if d.Find(`.dashgrid > .goalscard [data-testid=goal]`).Length() == 0 && d.Find(`.dashgrid > .goalscard .empty`).Length() == 0 {
		t.Error("goals card has neither goals nor the empty line")
	}
	// no check-in: the empty card takes the funnel's place and class
	d, _ = e.page("/?month=2026-06")
	if d.Find(`.dashgrid > [data-testid=dash-empty].funnelcard`).Length() != 1 || d.Find(`.dashgrid > .card`).First().AttrOr("data-testid", "") != "dash-empty" {
		t.Error("empty month: dash-empty is not the first funnelcard")
	}
}

// T-99.6: Commitments' KPI markup is unchanged by the shared kpi-body template.
func TestCommitments_T99_06_KPIsUnchanged(t *testing.T) {
	e := newSeeded(t)
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "5,000", string(e.acc["PPFAS Flexi Cap"]), nil))
	e.post("/commitments", commitForm(e, "Netflix", "subscription", "800", "", nil))
	e.post("/commitments", commitForm(e, "Electricity", "bills", "1,200", "", nil))
	d, _ := e.page("/commitments")
	got, _ := goquery.OuterHtml(d.Find(".kpis"))
	want, err := os.ReadFile("testdata/commitments_kpis.golden.html")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("Commitments KPIs changed:\n%s", got)
	}
}

// T-37.1 (amended by T-99.5), T-37.5: two KPI cards, six figures in order; the trend card is only a titled chart with three equal series.
func TestDashboard_T37_KPIsAndTrend(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	var labels []string
	if d.Find(`.kpis > section.card.kpigroup`).Length() != 2 || d.Find(`.kpis > .kpigroup:nth-child(1) > .kpi.lead [data-testid=nw-value]`).Length() != 1 ||
		d.Find(`.kpis > .kpigroup:nth-child(2) > .kpi.lead [data-testid=kpi-rate]`).Length() != 1 || d.Find(`.kpigroup > .kpi:not(.lead)`).Length() != 4 {
		t.Error("KPIs are not two groups of a lead and two figures")
	}
	if g := d.Find(`.kpis > .kpigroup`).First(); g.AttrOr("aria-label", "") != "What you have" || !g.HasClass("tone-neg") || d.Find(`.kpis > .kpigroup`).Eq(1).AttrOr("aria-label", "") != "This month" {
		t.Errorf("group labels or tone: %q %q", g.AttrOr("aria-label", ""), g.AttrOr("class", ""))
	}
	for _, id := range []string{"kpi-money-in-delta", "kpi-money-out-delta", "nw-delta"} {
		if d.Find(`[data-testid=`+id+`]`).Length() != 1 {
			t.Errorf("lost %s", id)
		}
	}
	d.Find(`.kpis .kpi .label`).Each(func(_ int, s *goquery.Selection) { labels = append(labels, strings.TrimSpace(s.Text())) })
	if got := strings.Join(labels, ","); got != "Net worth,Assets,Liabilities,Savings rate,Money in,Money out" {
		t.Errorf("KPI cards = %s", got)
	}
	for id, want := range map[string]string{"nw-assets": "45100000", "nw-liabilities": "302000000"} {
		if v, _ := d.Find(`[data-testid=` + id + `]`).Attr("data-paise"); v != want {
			t.Errorf("%s data-paise = %q, want %s", id, v, want)
		}
	}
	card := d.Find(`.card:has(#nwchart)`)
	if got := strings.TrimSpace(card.Find("h3").Text()); got != "Net worth trend (12 months)" {
		t.Errorf("trend title = %q", got)
	}
	if card.Find(`[data-testid^=nw-], .big, .split`).Length() != 0 {
		t.Error("the trend card still repeats the value, delta or split")
	}
	var s struct {
		Labels                      []string
		Assets, Liabilities, Values []int64
	}
	if err := json.Unmarshal([]byte(d.Find(`#nw-data`).Text()), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Labels) != 12 || len(s.Assets) != 12 || len(s.Liabilities) != 12 || len(s.Values) != 12 {
		t.Fatalf("series lengths %d %d %d %d", len(s.Labels), len(s.Assets), len(s.Liabilities), len(s.Values))
	}
	for i := range s.Values {
		if s.Values[i] != s.Assets[i]-s.Liabilities[i] {
			t.Errorf("month %s: net worth %d != %d - %d", s.Labels[i], s.Values[i], s.Assets[i], s.Liabilities[i])
		}
	}
	// a month with no check-in still shows the balance cards, but not the flow cards
	d, _ = e.page("/?month=2026-06")
	if d.Find(`[data-testid=nw-value]`).Length() != 1 || d.Find(`[data-testid=nw-assets]`).Length() != 1 || d.Find(`[data-testid=kpi-money-in]`).Length() != 0 {
		t.Error("empty month: want balance cards only")
	}
	if d.Find(`.kpis > .kpigroup`).Length() != 1 || d.Find(`[data-testid=kpi-rate]`).Length() != 0 {
		t.Error("empty month: want one KPI group")
	}
}
