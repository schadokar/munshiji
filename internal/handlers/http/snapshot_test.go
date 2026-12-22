package handlers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// T-62.1 to T-62.6: the Snapshot tab replaces Accounts and Check-ins (D-122).
func TestSnapshot_T62(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts") // Transactions is on in tests (D-121)
	var labels []string
	for _, a := range d.Find("nav.nav a").EachIter() {
		labels = append(labels, strings.TrimSpace(a.Text()))
		if a.AttrOr("href", "") == "/checkins" {
			t.Error("nav still links /checkins")
		}
	}
	if got := strings.Join(labels, ","); got != "Dashboard,Snapshot,Transactions,Loans,Goals,Commitments,Reports,Insights,Settings" {
		t.Errorf("T-62.1 nav = %s", got)
	}
	if d.Find(`nav.nav a[href="/accounts"]`).HasClass("on") == false && d.Find(`nav.nav a[href="/accounts"][aria-current]`).Length() == 0 {
		t.Error("T-62.1 Snapshot not active on /accounts")
	}

	if h := text(d, "h1"); h != "Snapshot" {
		t.Errorf("T-62.2 heading = %q", h)
	}
	if b := d.Find(`[data-testid=snapshot-btn]`); strings.TrimSpace(b.Text()) != "Take snapshot" || b.AttrOr("href", "") != "/checkins/new" || d.Find("#add").Length() != 1 {
		t.Errorf("T-62.2 buttons: %q %q", b.Text(), b.AttrOr("href", ""))
	}
	if h, _ := e.page("/accounts?tab=history"); h.Find("#past").Length() != 1 || h.Find(`[data-testid=ci-row]`).Length() != 2 {
		t.Error("T-62.4 past snapshots missing")
	}

	// T-62.3: Household with two profiles asks who; one profile or a solo Scope goes to the form
	_, body := e.get("/checkins/new")
	if !strings.Contains(body, "pick-profile") {
		t.Error("T-62.3 no chooser for two profiles")
	}
	e.get("/scope?to=" + string(e.priya.ID))
	if _, body = e.get("/checkins/new?profile=" + string(e.priya.ID)); strings.Contains(body, "pick-profile") {
		t.Error("T-62.3 solo Scope shows the chooser")
	}
	if dd, _ := e.page("/"); !strings.Contains(dd.Find(`[data-testid=checkin-btn]`).AttrOr("href", ""), "profile="+string(e.priya.ID)) || text(dd, `[data-testid=checkin-btn]`) != "Take snapshot" {
		t.Error("T-62.6 dashboard button")
	}
	e.get("/scope?to=household")
	if resp, body := e.get("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-02-10"); resp.StatusCode != http.StatusConflict || !strings.Contains(body, "/checkins/"+string(e.feb.ID)) {
		t.Errorf("T-62.3 existing month: %d", resp.StatusCode)
	}

	// T-62.5
	if resp, _ := e.get("/checkins"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/accounts?tab=history" {
		t.Errorf("T-62.5 /checkins = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// T-62.6 form title and save button
	dd, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if !strings.Contains(text(dd, "h1"), "Snapshot") || !strings.Contains(text(dd, `.actions button`), "Save snapshot") {
		t.Errorf("T-62.6 form: %q / %q", text(dd, "h1"), text(dd, `.actions button`))
	}
}

// T-65.1 to T-65.4: Balances and History tabs (D-124).
func TestSnapshot_T65(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts")
	if !d.Find(`[data-testid=tab-balances]`).HasClass("on") || d.Find(`[data-testid=tab-history]`).HasClass("on") || d.Find(`[data-testid=tab-history]`).AttrOr("href", "") != "/accounts?tab=history" {
		t.Error("T-65.1 tabs")
	}
	if d.Find(`[data-testid=nw-line]`).Length() != 1 || d.Find(`[data-testid=sheet]`).Length() == 0 || d.Find("#past").Length() != 0 || d.Find(`[data-testid=ci-row]`).Length() != 0 {
		t.Error("T-65.1 balances content")
	}

	d, _ = e.page("/accounts?tab=history")
	if !d.Find(`[data-testid=tab-history]`).HasClass("on") || d.Find(`[data-testid=tab-balances]`).HasClass("on") {
		t.Error("T-65.2 tabs")
	}
	if d.Find("#past").Length() != 1 || d.Find(`[data-testid=ci-row]`).Length() != 2 || d.Find(`[data-testid=ci-due]`).Length() != 2 {
		t.Error("T-65.2 past list or due chips")
	}
	if d.Find(`[data-testid=nw-line]`).Length() != 0 || d.Find(`[data-testid=sheet]`).Length() != 0 || d.Find(`[data-testid=snapshot-btn]`).Length() != 1 || d.Find("#add").Length() != 1 {
		t.Error("T-65.2 sheets shown, or header actions missing")
	}

	// T-65.4 (same check as T-62.1, on History)
	if !d.Find(`nav.nav a[href="/accounts"]`).HasClass("on") && d.Find(`nav.nav a[href="/accounts"][aria-current]`).Length() == 0 {
		t.Error("T-65.4 Snapshot not active on History")
	}

	// T-65.3
	if resp, _ := e.get("/checkins"); resp.Header.Get("Location") != "/accounts?tab=history" {
		t.Errorf("T-65.3 /checkins -> %s", resp.Header.Get("Location"))
	}
	if resp, _ := e.post("/checkins/"+string(e.feb.ID)+"/delete", nil); resp.Header.Get("Location") != "/accounts?tab=history" {
		t.Errorf("T-65.3 delete -> %s", resp.Header.Get("Location"))
	}
}

// T-66.1, T-66.2: "+ New" on each group header opens the drawer with that group's kind (D-124).
func TestSnapshot_T66(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts")
	want := map[string]string{"Cash & bank": "savings", "Investments": "fixed_deposit",
		"Money lent": "money_lent", "Credit cards": "credit_card", "Loans": "home_loan"}
	n := 0
	d.Find(".arow.grp").Each(func(_ int, g *goquery.Selection) {
		n++
		title := g.Find("b").Text()
		if got := g.Find(`[data-testid=grp-new]`).AttrOr("hx-get", ""); got != "/accounts/drawer?kind="+want[title] {
			t.Errorf("T-66.1 %s: %q", title, got)
		}
	})
	if n == 0 {
		t.Error("T-66.1 no group rows")
	}

	d, _ = e.page("/accounts/drawer?kind=credit_card")
	if d.Find(`select[name=kind] option[selected]`).AttrOr("value", "") != "credit_card" || d.Find(`input[name=limit]`).Length() != 1 {
		t.Error("T-66.2 credit_card: not selected, or no limit field")
	}
	d, _ = e.page("/accounts/drawer?kind=home_loan")
	if d.Find(`[data-testid=loan-terms]`).Length() != 1 {
		t.Error("T-66.2 home_loan: no loan terms")
	}
}

// T-67.1 to T-67.4: three asset sections; brokerages sit first under Investments (D-125).
func TestSnapshot_T67(t *testing.T) {
	e := newSeeded(t)
	e.editFeb(map[string]string{"acc." + string(e.acc["Zerodha Coin"]): "5,000"}) // brokerage cash
	d, _ := e.page("/accounts")
	var titles []string
	for _, g := range d.Find(".arow.grp").EachIter() {
		titles = append(titles, strings.TrimSpace(g.Find(".gt b").Text()))
	}
	if got := strings.Join(titles, ","); got != "Cash & bank,Investments,Money lent,Credit cards,Loans" { // T-67.1
		t.Errorf("T-67.1 groups = %s", got)
	}

	// T-67.2: brokerage first, then FD1; holdings stay inside it; totals follow the rows
	inv := d.Find(".arow.grp").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), "Investments") })
	var order []string
	for _, n := range inv.NextUntil(".arow.grp").EachIter() {
		if n.Is("details") || n.Is("[data-testid=acct-row]") {
			order = append(order, strings.TrimSpace(n.Find("b").First().Text()))
		}
	}
	if got := strings.Join(order, ","); got != "Zerodha Coin,FD1" {
		t.Errorf("T-67.2 order = %s", got)
	}
	brk := d.Find(`details[data-testid=brk]`).First()
	if brk.Find(`[data-testid=acct-row]`).Length() != 2 || rowOf(d, "PPFAS").Closest("details").Length() != 1 {
		t.Error("T-67.2 holdings left their brokerage")
	}
	grpTotal := func(title string) string {
		g := d.Find(".arow.grp").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), title) })
		return g.Find(`[data-testid=grp-total]`).Text()
	}
	// 5,000 cash + 61,000 holding + 1,00,000 FD1
	if got := grpTotal("Investments"); got != "₹1,66,000" {
		t.Errorf("T-67.2 investments total = %q", got)
	}
	if got := grpTotal("Cash & bank"); got != "₹2,90,000" {
		t.Errorf("T-67.2 cash total = %q", got)
	}
	if got := text(d, `[data-testid=nw-assets]`); got != "₹4,56,000" {
		t.Errorf("T-67.2 assets = %q", got)
	}

	// T-67.3: the snapshot form has the same sections, brokerage first, hint on Investments
	f, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	titles = nil
	for _, g := range f.Find("#s1 .group").EachIter() {
		titles = append(titles, strings.TrimSpace(g.Find("b").Text()))
	}
	if got := strings.Join(titles, ","); got != "Cash & bank,Investments,Money lent" {
		t.Errorf("T-67.3 form groups = %s", got)
	}
	var names []string
	for _, b := range f.Find("#s1 .group").Eq(1).NextUntil(".group").Find(".name b").EachIter() {
		names = append(names, b.Text())
	}
	if got := strings.Join(names, ","); got != "Zerodha Coin,PPFAS Flexi Cap,FD1" {
		t.Errorf("T-67.3 investment rows = %s", got)
	}
	if !strings.Contains(f.Find("#s1 .group").Eq(1).Text(), "holdings sit underneath") || strings.Contains(f.Find("#s1 .group").Eq(0).Text(), "holdings") {
		t.Error("T-67.3 hint not on Investments only")
	}

	// T-67.4: "+ New" sits in the first cell, Investments opens fixed_deposit, none opens brokerage
	for _, g := range d.Find(".arow.grp").EachIter() {
		if g.Children().First().Find(`[data-testid=grp-new]`).Length() != 1 || g.Find(`[data-testid=grp-new]`).Length() != 1 {
			t.Errorf("T-67.4 %q: + New not in the first cell", g.Text())
		}
	}
	if got := inv.Find(`[data-testid=grp-new]`).AttrOr("hx-get", ""); got != "/accounts/drawer?kind=fixed_deposit" {
		t.Errorf("T-67.4 investments + New = %q", got)
	}
	if d.Find(`[data-testid=grp-new][hx-get$="kind=brokerage"]`).Length() != 0 {
		t.Error("T-67.4 a + New still opens brokerage")
	}
}
