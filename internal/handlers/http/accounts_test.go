package handlers

import (
	"github.com/PuerkitoBio/goquery"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAccountDrawer_KindsAndBlocks(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	has := func(kind, sel string) bool {
		d, _ := e.page("/accounts/drawer?kind=" + kind + "&owner=" + sir)
		return d.Find(sel).Length() > 0
	}
	if !has("mutual_fund", `select[name=parent]`) || has("savings", `select[name=parent]`) { // UT-5.2
		t.Error("brokerage field follows the kind wrongly")
	}
	if !has("home_loan", `[data-testid=loan-terms]`) || has("savings", `[data-testid=loan-terms]`) || has("mutual_fund", `[data-testid=loan-terms]`) {
		t.Error("loan terms follow the kind wrongly")
	}
	if !has("savings", `input[name=q]`) || has("cash_in_hand", `input[name=q]`) {
		t.Error("catalogue search follows the kind wrongly")
	}
	d, _ := e.page("/accounts/drawer?kind=mutual_fund&owner=" + sir)
	if !strings.Contains(d.Find(`select[name=parent]`).Text(), "Zerodha Coin") {
		t.Error("the owner's brokerage is not offered")
	}
	// kinds are grouped, from the pack
	if d.Find(`select[name=kind] optgroup`).Length() < 5 {
		t.Error("kind select not grouped")
	}
	// a prepaid wallet is offered under Cash & bank and can be created
	if d.Find(`select[name=kind] optgroup[label="Cash & bank"] option[value=prepaid_wallet]`).Length() != 1 {
		t.Error("prepaid wallet not offered under Cash & bank")
	}
	e.post("/accounts", url.Values{"name": {"Sodexo card"}, "kind": {"prepaid_wallet"}, "owner": {sir}})
	rows, _ := e.deps.Ledger.ListAccounts(t.Context(), e.sirScope(), false)
	found := false
	for _, r := range rows {
		if r.Name == "Sodexo card" {
			found = r.Kind == "prepaid_wallet" && r.Nature == "asset" && r.Class == "cash"
		}
	}
	if !found {
		t.Error("prepaid wallet account not created as a cash asset")
	}
	// the EMI hint follows the loan fields
	_, body := e.get("/accounts/emi?principal=30,00,000&rate=8.5&tenure=240")
	if !strings.Contains(body, "Formula gives ₹26,035") || !strings.Contains(body, `hx-swap-oob`) {
		t.Errorf("emi = %s", body)
	}
	_, body = e.get("/accounts/emi?principal=30,00,000&rate=8.5&tenure=240&emi_touched=1")
	if strings.Contains(body, `hx-swap-oob`) {
		t.Error("the EMI field was overwritten after the bank's figure was typed")
	}
}

func TestCatalogueSearch_UT_5_3(t *testing.T) {
	e := newSeeded(t)
	_, body := e.get("/catalogue/search?type=mf&q=parag+flexi")
	d := doc(t, body)
	if !strings.Contains(d.Text(), "Parag Parikh Flexi Cap Fund - Direct Plan - Growth") {
		t.Errorf("search = %q", d.Text())
	}
	if strings.Contains(body, "Regular") || strings.Contains(body, "IDCW") {
		t.Error("a Regular or IDCW plan in the results")
	}
	if _, body = e.get("/catalogue/search?type=bank&q=hdfc"); !strings.Contains(body, "HDFC Bank") || strings.Contains(body, "Mutual") {
		t.Errorf("bank search = %q", body)
	}
	if _, body = e.get("/catalogue/search?type=mf&q=zzzzzz"); !strings.Contains(body, "No match") {
		t.Errorf("empty result = %q", body)
	}
	if resp, _ := e.get("/catalogue/search?type=stock&q=x"); resp.StatusCode != 422 {
		t.Errorf("unknown type = %d", resp.StatusCode)
	}
}

func TestAccounts_SaveEditArchive(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)

	// a typed-name savings account with a tag
	resp, _ := e.post("/accounts", url.Values{"name": {"Axis Salary"}, "kind": {"savings"}, "owner": {sir}, "currency": {"INR"}, "tag": {"Emergency"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/accounts" {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	d, _ := e.page("/accounts")
	row := d.Find(`[data-testid=acct-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), "Axis Salary") })
	if !strings.Contains(row.Text(), "unlinked") || !strings.Contains(row.Text(), "Emergency") || !strings.Contains(row.Text(), "new") {
		t.Errorf("new account row = %q", row.Text())
	}

	// a fund needs a brokerage of the same owner
	resp, body := e.post("/accounts", url.Values{"name": {"Some fund"}, "kind": {"mutual_fund"}, "owner": {sir}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-parent]`).Length() != 1 || !strings.Contains(body, `value="Some fund"`) {
		t.Fatalf("fund without a brokerage = %d", resp.StatusCode)
	}
	resp, _ = e.post("/accounts", url.Values{"name": {"Some fund"}, "kind": {"mutual_fund"}, "owner": {sir}, "parent": {string(e.acc["Zerodha Coin"])}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("fund under a brokerage = %d", resp.StatusCode)
	}
	// a catalogue link of the right type is kept
	_, hit := e.get("/catalogue/search?type=bank&q=hdfc+bank")
	id := doc(t, hit).Find("li").First().AttrOr("data-id", "")
	if id == "" {
		t.Fatal("no catalogue item to link")
	}
	if resp, _ = e.post("/accounts", url.Values{"name": {"HDFC Bank"}, "kind": {"savings"}, "owner": {sir}, "catalogue_id": {id}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("linked save = %d", resp.StatusCode)
	}
	if resp, body = e.post("/accounts", url.Values{"name": {"Wrong"}, "kind": {"mutual_fund"}, "owner": {sir}, "parent": {string(e.acc["Zerodha Coin"])}, "catalogue_id": {id}}); resp.StatusCode != 422 {
		t.Errorf("a bank item on a fund = %d", resp.StatusCode)
	}
	// field errors
	for name, f := range map[string]url.Values{
		"no name":       {"name": {""}, "kind": {"savings"}, "owner": {sir}},
		"no owner":      {"name": {"x"}, "kind": {"savings"}},
		"unknown kind":  {"name": {"x"}, "kind": {"bitcoin"}, "owner": {sir}},
		"unknown tag":   {"name": {"x"}, "kind": {"savings"}, "owner": {sir}, "tag": {"nope"}},
		"loan no terms": {"name": {"x"}, "kind": {"home_loan"}, "owner": {sir}},
	} {
		if resp, _ := e.post("/accounts", f); resp.StatusCode != 422 {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}

	// a loan with terms: the first rate row and the EMI come along
	resp, _ = e.post("/accounts", url.Values{"name": {"Car loan"}, "kind": {"car_loan"}, "owner": {sir}, "principal": {"6,50,000"}, "rate": {"8.75"},
		"tenure": {"60"}, "start": {"2027-03-05"}, "emi": {"13,414"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("loan save = %d", resp.StatusCode)
	}
	d, _ = e.page("/loans")
	if d.Find(`[data-testid=loan-item]`).Length() != 2 {
		t.Errorf("loans = %d", d.Find(`[data-testid=loan-item]`).Length())
	}

	// edit: the kind is fixed (disabled select + hidden kind), the name changes, the loan terms show
	d, _ = e.page("/accounts/" + string(e.acc["HDFC Salary"]) + "/edit")
	if d.Find(`select[name=kind][disabled]`).Length() != 1 || d.Find(`input[type=hidden][name=kind]`).AttrOr("value", "") != "savings" { // UT-5.5
		t.Error("the kind is editable")
	}
	if d.Find(`[data-testid=history]`).Length() != 1 {
		t.Error("no history link")
	}
	resp, _ = e.post("/accounts", url.Values{"edit": {string(e.acc["HDFC Salary"])}, "name": {"HDFC Primary"}, "kind": {"fixed_deposit"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit = %d", resp.StatusCode)
	}
	a, _ := e.deps.Ledger.GetAccount(t.Context(), e.acc["HDFC Salary"])
	if a.Name != "HDFC Primary" || a.Kind != "savings" {
		t.Errorf("after edit: %q %q (the kind must not change)", a.Name, a.Kind)
	}
	d, _ = e.page("/accounts/" + string(e.acc["Home loan"]) + "/edit")
	if d.Find(`input[name=principal]`).AttrOr("value", "") != "30,00,000" || d.Find(`input[name=rate]`).AttrOr("value", "") != "8.5" {
		t.Errorf("loan terms in the drawer: %q %q", d.Find(`input[name=principal]`).AttrOr("value", ""), d.Find(`input[name=rate]`).AttrOr("value", ""))
	}
	if resp, _ = e.post("/accounts", url.Values{"edit": {string(e.acc["Home loan"])}, "name": {"Home loan"}, "principal": {"35,00,000"}, "rate": {"8.5"},
		"tenure": {"200"}, "start": {"2027-01-05"}, "emi": {"31,000"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("loan edit = %d", resp.StatusCode)
	}
	if l, _ := e.deps.Loans.GetLoan(t.Context(), e.acc["Home loan"]); l.Principal != rupees(3500000) || l.EMI != rupees(31000) {
		t.Errorf("terms after edit: %+v", l.Loan)
	}

	// a brokerage with an active holding cannot be archived (409)
	if resp, _ = e.post("/accounts/"+string(e.acc["Zerodha Coin"])+"/archive", nil); resp.StatusCode != http.StatusConflict {
		t.Errorf("archiving a brokerage with holdings = %d", resp.StatusCode)
	}
	if resp, _ = e.post("/accounts/nope/archive", nil); resp.StatusCode != 404 {
		t.Errorf("archiving an unknown account = %d", resp.StatusCode)
	}
}

// T-85.4 to T-85.6: Current and Invested in the drawer go into this month's snapshot (D-134).
func TestAccountDrawer_T85_Values(t *testing.T) {
	e := newSeeded(t) // clock 10 Mar 2027; snapshots in Jan and Feb
	ctx := t.Context()
	sir := string(e.sir.ID)
	count := func() int {
		l, _ := e.deps.Checkins.List(ctx, e.sirScope(), "", "")
		return len(l)
	}
	input := func(d *goquery.Document, name string) string {
		return d.Find("input[name="+name+"]").AttrOr("value", "")
	}

	// T-85.4: blank Current writes nothing, a value creates this month's snapshot
	e.post("/accounts", url.Values{"name": {"Blank FD"}, "kind": {"fixed_deposit"}, "owner": {sir}})
	if count() != 2 {
		t.Errorf("T-85.4 blank current wrote a snapshot: %d", count())
	}
	if resp, _ := e.post("/accounts", url.Values{"name": {"Bank FD"}, "kind": {"fixed_deposit"}, "owner": {sir}, "current": {"20,000"}, "invested": {"15000"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("T-85.4 status %d", resp.StatusCode)
	}
	latest, _ := e.deps.Checkins.LatestCheckin(ctx, e.sir.ID)
	if latest.CheckedOn != "2027-03-10" || count() != 3 {
		t.Errorf("T-85.4 snapshot %s, count %d", latest.CheckedOn, count())
	}
	rows, _ := e.deps.Ledger.ListAccounts(ctx, e.sirScope(), false)
	for _, r := range rows {
		for _, b := range latest.Balances {
			if b.AccountID == r.ID && r.Name == "Bank FD" && (b.Amount != rupees(20000) || b.Invested == nil || *b.Invested != rupees(15000)) {
				t.Errorf("T-85.4 Bank FD line = %+v", b)
			}
			if b.AccountID == r.ID && r.Name == "HDFC Salary" && b.Amount != rupees(290000) {
				t.Errorf("T-85.4 HDFC not carried: %d", b.Amount)
			}
		}
	}

	// T-85.5: prefilled from the latest snapshot; a rename alone writes nothing
	hdfc := string(e.acc["HDFC Salary"])
	d, _ := e.page("/accounts/" + hdfc + "/edit")
	if got := input(d, "current"); got != "2,90,000" {
		t.Errorf("T-85.5 current = %q", got)
	}
	before, _ := e.deps.Checkins.LatestCheckin(ctx, e.sir.ID)
	e.post("/accounts", url.Values{"edit": {hdfc}, "name": {"HDFC Pay"}, "current": {"2,90,000"}})
	if after, _ := e.deps.Checkins.LatestCheckin(ctx, e.sir.ID); after.CheckedOn != before.CheckedOn || count() != 3 {
		t.Error("T-85.5 a rename wrote a snapshot")
	}
	e.post("/accounts", url.Values{"edit": {hdfc}, "name": {"HDFC Pay"}, "current": {"3,00,000"}})
	if after, _ := e.deps.Checkins.LatestCheckin(ctx, e.sir.ID); after.ID != before.ID || after.CheckedOn != "2027-03-10" {
		t.Errorf("T-85.5 changed current: %+v", after)
	}
	d, _ = e.page("/accounts/" + hdfc + "/edit")
	if got := input(d, "current"); got != "3,00,000" {
		t.Errorf("T-85.5 current after save = %q", got)
	}
	resp, body := e.post("/accounts", url.Values{"edit": {hdfc}, "name": {"HDFC Pay"}, "current": {"abc"}})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, `data-testid="err-current"`) {
		t.Errorf("T-85.5 bad amount: %d", resp.StatusCode)
	}

	// T-85.6: Invested only for investment kinds, before Current
	for kind, want := range map[string]bool{"mutual_fund": true, "fixed_deposit": true, "savings": false, "home_loan": false} {
		d, _ := e.page("/accounts/drawer?kind=" + kind + "&owner=" + sir)
		if got := d.Find("input[name=invested]").Length() == 1; got != want || d.Find("input[name=current]").Length() != 1 {
			t.Errorf("T-85.6 %s: invested box %v", kind, got)
		}
	}
	d, _ = e.page("/accounts/drawer?kind=fixed_deposit&owner=" + sir)
	if d.Find("input[name=invested]").Parent().NextAllFiltered("label").Find("input[name=current]").Length() != 1 {
		t.Error("T-85.6 Invested is not before Current")
	}
}
