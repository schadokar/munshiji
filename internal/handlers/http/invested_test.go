package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/loan"
)

// Step 22 (D-064): invested per check-in, card limit, sanctioned.

func inv(e *env, name string) string { return "inv." + string(e.acc[name]) }

// editFeb re-saves February with the given form changes.
func (e *env) editFeb(set map[string]string) {
	e.t.Helper()
	f := e.febForm()
	f.Set("edit", string(e.feb.ID))
	for k, v := range set {
		f.Set(k, v)
	}
	if resp, body := e.post("/checkins", f); resp.StatusCode != http.StatusSeeOther {
		e.t.Fatalf("edit = %d\n%s", resp.StatusCode, body)
	}
}

func TestInvested_T22_01_and_02_Form(t *testing.T) {
	e := newSeeded(t)
	e.editFeb(map[string]string{"acc." + string(e.acc["PPFAS Flexi Cap"]): "1,56,000", inv(e, "PPFAS Flexi Cap"): "1,20,000", inv(e, "FD1"): ""})
	v, _ := e.deps.Checkins.Get(t.Context(), e.feb.ID)
	got := map[models.ID]*int64{}
	for _, b := range v.Balances {
		got[b.AccountID] = b.Invested
	}
	if p := got[e.acc["PPFAS Flexi Cap"]]; p == nil || *p != rupees(120000) {
		t.Errorf("PPFAS invested = %v", p)
	}
	if got[e.acc["FD1"]] != nil {
		t.Error("blank invested not stored as NULL")
	}
	// edit shows it
	d, _ := e.page("/checkins/" + string(e.feb.ID))
	if d.Find(`input[name="`+inv(e, "PPFAS Flexi Cap")+`"]`).AttrOr("value", "") != "1,20,000" {
		t.Error("edit form lacks the invested value")
	}
	// a new check-in prefills it; liabilities have no box
	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if d.Find(`input[name="`+inv(e, "PPFAS Flexi Cap")+`"]`).AttrOr("value", "") != "1,20,000" {
		t.Error("new form does not prefill invested")
	}
	if d.Find(`input[name="`+inv(e, "FD1")+`"]`).Length() != 1 || d.Find(`input[name="`+inv(e, "FD1")+`"]`).AttrOr("value", "x") != "" {
		t.Error("asset row without invested should have an empty box")
	}
	for _, liab := range []string{"ICICI Card", "Home loan"} {
		if d.Find(`input[name="`+inv(e, liab)+`"]`).Length() != 0 {
			t.Errorf("%s has an invested box", liab)
		}
	}
	// a typed value survives a refused save
	bad := e.febForm()
	bad.Set("date", "2027-04-30")
	bad.Set("acc."+string(e.acc["FD1"]), "lots")
	bad.Set(inv(e, "PPFAS Flexi Cap"), "90,000")
	_, body := e.post("/checkins", bad)
	if doc(t, body).Find(`input[name="`+inv(e, "PPFAS Flexi Cap")+`"]`).AttrOr("value", "") != "90,000" {
		t.Error("typed invested lost on the error page")
	}
}

func rowOf(d *goquery.Document, name string) *goquery.Selection {
	return d.Find(`[data-testid=acct-row]`).FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Find("b").Text(), name) })
}

func TestInvested_T22_03_and_04_AccountsPage(t *testing.T) {
	e := newSeeded(t)
	ctx := t.Context()
	e.editFeb(map[string]string{"acc." + string(e.acc["PPFAS Flexi Cap"]): "1,56,000", inv(e, "PPFAS Flexi Cap"): "1,20,000",
		"acc." + string(e.acc["ICICI Card"]): "45,000", "acc." + string(e.acc["Home loan"]): "32,00,000"})
	if err := e.deps.Ledger.EditAccount(ctx, e.acc["ICICI Card"], ledger.EditAccountInput{Name: "ICICI Card", CreditLimit: rupees(500000)}); err != nil {
		t.Fatal(err)
	}
	if err := e.deps.Loans.EditTerms(ctx, e.acc["Home loan"], loan.TermsInput{Principal: rupees(4000000), TenureMonths: 180, StartOn: "2027-01-05", EMI: rupees(30000)}); err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/accounts")
	p := rowOf(d, "PPFAS")
	for _, want := range []string{"₹1,20,000", "₹1,56,000", "+₹36,000 (30%)"} {
		if !strings.Contains(p.Text(), want) {
			t.Errorf("PPFAS row %q lacks %q", p.Text(), want)
		}
	}
	if fd := rowOf(d, "FD1"); strings.Contains(fd.Find(".metric").Text(), "₹") || fd.Find(".basis").Text() != "—" {
		t.Errorf("FD1 (no invested) shows a gain: %q", fd.Text())
	}
	// the Investments subtotal counts only PPFAS: Zerodha Coin has no invested
	grp := d.Find(".arow.grp").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), "Investments") })
	if got := text(&goquery.Document{Selection: grp}, `[data-testid=grp-basis]`); got != "₹1,20,000" {
		t.Errorf("investments invested subtotal = %q", got)
	}
	if got := grp.Find(`[data-testid=grp-metric]`).Text(); got != "+₹36,000 (30%)" {
		t.Errorf("investments gain subtotal = %q", got)
	}
	card := rowOf(d, "ICICI Card")
	if !strings.Contains(card.Text(), "₹5,00,000") || !strings.Contains(card.Text(), "9% used") {
		t.Errorf("card row = %q", card.Text())
	}
	hl := rowOf(d, "Home loan")
	if !strings.Contains(hl.Text(), "₹40,00,000") || !strings.Contains(hl.Text(), "20% repaid") {
		t.Errorf("loan row = %q", hl.Text())
	}
	// no limit: nothing shown
	if err := e.deps.Ledger.EditAccount(ctx, e.acc["ICICI Card"], ledger.EditAccountInput{Name: "ICICI Card"}); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/accounts")
	if m := rowOf(d, "ICICI Card").Find(".metric").Text(); strings.Contains(m, "%") {
		t.Errorf("card without a limit shows %q", m)
	}
	// Solo: grid has the same number of cells in header and rows
	e.get("/scope?to=" + string(e.sir.ID))
	d, _ = e.page("/accounts")
	if h, r := d.Find(".arow.h").First().Children().Length(), rowOf(d, "FD1").Children().Length(); h != r || h != 7 {
		t.Errorf("solo cells: header %d, row %d", h, r)
	}
}

func TestInvested_T22_05_Drawer(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts/drawer?kind=credit_card")
	if d.Find(`input[name=limit]`).Length() != 1 {
		t.Error("no limit field for a credit card")
	}
	for _, k := range []string{"savings", "home_loan", "mutual_fund"} {
		d, _ = e.page("/accounts/drawer?kind=" + k)
		if d.Find(`input[name=limit]`).Length() != 0 {
			t.Errorf("limit field for %s", k)
		}
	}
	resp, body := e.post("/accounts", url.Values{"current": {"5,000"}, "edit": {string(e.acc["ICICI Card"])}, "name": {"ICICI Card"}, "limit": {"5,00,000"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d\n%s", resp.StatusCode, body)
	}
	d, _ = e.page("/accounts/" + string(e.acc["ICICI Card"]) + "/edit")
	if got := d.Find(`input[name=limit]`).AttrOr("value", ""); got != "5,00,000" {
		t.Errorf("limit on edit = %q", got)
	}
	resp, body = e.post("/accounts", url.Values{"current": {"5,000"}, "edit": {string(e.acc["ICICI Card"])}, "name": {"ICICI Card"}, "limit": {"lots"}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-limit]`).Length() != 1 {
		t.Errorf("bad limit = %d", resp.StatusCode)
	}
}

func TestInvested_T22_04_LoansPageShowsSanctioned(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/loans")
	if !strings.Contains(text(d, `[data-testid=loan-item]`), "of ₹30.0 L") || text(d, `[data-testid=stat-sanctioned] .v`) != "₹30,00,000" {
		t.Errorf("loans page: %q / %q", text(d, `[data-testid=loan-item]`), text(d, `[data-testid=stat-sanctioned]`))
	}
	// Expected by schedule is hidden until phase 3 decides on it
	if d.Find(`[data-testid=stat-expected]`).Length() != 0 {
		t.Error("Expected by schedule should be hidden")
	}
}
