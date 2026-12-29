package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// T-94.1: "+ New Loan" on the Loans page opens the loan drawer, and a saved loan comes back selected there.
func TestLoans_T94_01_AddButton(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	d, _ := e.page("/loans")
	b := d.Find(`[data-testid=loan-new]`)
	if b.Text() != "+ New Loan" || b.AttrOr("hx-target", "") != "#drawer-body" {
		t.Fatalf("button = %q", b.Text())
	}
	d, _ = e.page(b.AttrOr("hx-get", ""))
	if d.Find(`[data-testid=loan-terms]`).Length() != 1 || d.Find(`input[name=next]`).AttrOr("value", "") != "/loans" {
		t.Error("button should open the drawer on a loan and remember the Loans page")
	}

	loc := func(f url.Values) string {
		t.Helper()
		resp, body := e.post("/accounts", f)
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("create = %d\n%s", resp.StatusCode, body)
		}
		return resp.Header.Get("Location")
	}
	got := loc(e.loanForm(url.Values{"name": {"Car loan"}, "kind": {"car_loan"}, "owner": {sir}, "next": {"/loans"}}))
	if want := "/loans?loan=" + string(e.accountID("Car loan")); got != want {
		t.Errorf("after save = %q, want %q", got, want)
	}
	if d, _ = e.page(got); text(d, `[data-testid=loan-title]`) != "Car loan" {
		t.Errorf("selected loan = %q", text(d, `[data-testid=loan-title]`))
	}
	if got := text(d, `[data-testid=stat-outstanding] .v`); got != "₹5,000" { // the amount owed, not the principal
		t.Errorf("outstanding = %q", got)
	}
	// from Snapshot, or with any other next, saving still lands on Snapshot
	for name, next := range map[string]string{"Loan A": "", "Loan B": "//evil.com"} {
		if got := loc(e.loanForm(url.Values{"name": {name}, "kind": {"car_loan"}, "owner": {sir}, "next": {next}})); got != "/accounts" {
			t.Errorf("next %q = %q", next, got)
		}
	}
	// a failed save keeps next
	_, body := e.post("/accounts", e.loanForm(url.Values{"name": {""}, "kind": {"car_loan"}, "owner": {sir}, "next": {"/loans"}}))
	d, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if d.Find(`input[name=next]`).AttrOr("value", "") != "/loans" {
		t.Error("next lost after an error")
	}
}
