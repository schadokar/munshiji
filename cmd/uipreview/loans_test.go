package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func loansPage(t *testing.T, e *env, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	return page(e, "/loans"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

func stat(d *goquery.Document, id string) string {
	return txt(d.Find(`[data-testid="stat-` + id + `"]`))
}

func TestLoansListAndSelection(t *testing.T) { // N-01 (H part), UT-7.1
	e := newEnv(t, true)
	d := loansPage(t, e, "")
	items := d.Find(`[data-testid="loan-item"]`)
	if items.Length() != 2 {
		t.Fatalf("%d loans", items.Length())
	}
	home := items.First()
	for _, want := range []string{"Home loan · HDFC", "Self · ₹24.8 L left", "32% of principal repaid"} {
		if !strings.Contains(txt(home), want) {
			t.Errorf("home item %q lacks %q", txt(home), want)
		}
	}
	if !home.HasClass("on") || home.Find(".bar i").AttrOr("style", "") != "width:32%" {
		t.Error("first loan should be selected, with a 32% bar")
	}
	if got := home.AttrOr("href", ""); got != "/loans?loan=home-loan" {
		t.Errorf("item link %q", got)
	}
	d = loansPage(t, e, "?loan=car-loan")
	if !strings.Contains(txt(d.Find(`[data-testid="loan-item"].on`)), "Car loan · SBI") || txt(d.Find(`[data-testid="loan-title"]`)) != "Car loan · SBI" {
		t.Error("?loan=car-loan should select the car loan")
	}
	if got := loansPage(t, e, "?loan=nope"); txt(got.Find(`[data-testid="loan-title"]`)) != "Home loan · HDFC" {
		t.Error("unknown loan falls back to the first")
	}
}

func TestLoanSummary(t *testing.T) { // N-02, N-03
	d := loansPage(t, newEnv(t, true), "")
	for id, want := range map[string]string{
		"outstanding": "₹24,82,798", "rate": "8.50% · ₹42,100", "payoff": "Apr 2033", "interest-left": "₹7.6 L", "expected": "₹27,05,823", "gap": "▼ ₹2.2 L",
	} {
		if got := stat(d, id); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	if !strings.Contains(stat(d, "payoff"), "77 EMIs left at current rate") || !strings.Contains(stat(d, "outstanding"), "after latest EMI, as per statement") {
		t.Error("stat notes missing")
	}
	gap := stat(d, "gap")
	for _, want := range []string{"ahead of schedule", "₹2.0 L prepaid in Aug", "₹23,025 less interest and drift"} {
		if !strings.Contains(gap, want) {
			t.Errorf("gap note %q lacks %q", gap, want)
		}
	}
	if !d.Find(`[data-testid="stat-gap"] .v`).HasClass("good") {
		t.Error("ahead of schedule is good")
	}
	// the car loan has only its baseline, so it is exactly on schedule
	d = loansPage(t, newEnv(t, true), "?loan=car-loan")
	if g := stat(d, "gap"); !strings.Contains(g, "₹0") || !strings.Contains(g, "on schedule") {
		t.Errorf("car gap %q", g)
	}
	if !strings.Contains(stat(d, "payoff"), "Nov 2031") {
		t.Errorf("car payoff %q", stat(d, "payoff"))
	}
}

func cells(tr *goquery.Selection) []string {
	var c []string
	tr.Find("td").Each(func(_ int, td *goquery.Selection) { c = append(c, txt(td)) })
	return c
}

func TestLoanTable(t *testing.T) { // N-04, N-05, UT-7.2
	d := loansPage(t, newEnv(t, true), "")
	rows := d.Find(`[data-testid="emi-row"]`)
	if rows.Length() != 6 {
		t.Fatalf("%d rows", rows.Length())
	}
	nov := cells(rows.First())
	if strings.Join(nov, "|") != "30 Nov 2026|₹42,100|₹17,759|₹24,341|₹24,82,798|8.50%" {
		t.Errorf("Nov row %v", nov)
	}
	if rows.First().Find(".isplit i").First().AttrOr("style", "") != "width:42%;background:var(--loans)" {
		t.Errorf("interest bar %q", rows.First().Find(".isplit i").First().AttrOr("style", ""))
	}
	aug := rows.Eq(3)
	if c := cells(aug); c[1] != "₹2,42,100" || c[2] != "₹19,676" || c[3] != "₹2,22,424" || !strings.Contains(c[0], "prepaid ₹2.0 L") {
		t.Errorf("Aug row %v", c)
	}
	base := rows.Last()
	c := cells(base)
	if !strings.Contains(c[0], "baseline") || c[2] != "—" || c[3] != "—" || c[4] != "₹28,00,000" || base.Find(".isplit").Length() != 0 {
		t.Errorf("baseline row %v", c)
	}
	// newest first
	if !strings.HasPrefix(cells(rows.Eq(1))[0], "31 Oct 2026") {
		t.Error("rows are not newest first")
	}
}

func TestLoanRateHistoryAndTerms(t *testing.T) {
	d := loansPage(t, newEnv(t, true), "")
	var h []string
	d.Find(`[data-testid="rate-row"]`).Each(func(_ int, s *goquery.Selection) { h = append(h, txt(s)) })
	if strings.Join(h, "|") != "8.50% from Jul 2026 · current|8.40% from Jul 2023|7.25% from Jan 2023" {
		t.Errorf("rate history %v", h)
	}
	terms := txt(d.Find(`[data-testid="terms"]`))
	for _, want := range []string{"Principal ₹36,50,000", "Tenure 135 months", "Start Jan 2023", "EMI ₹42,100"} {
		if !strings.Contains(terms, want) {
			t.Errorf("terms %q lacks %q", terms, want)
		}
	}
	if a := d.Find(`a[data-testid="edit-terms"]`); a.AttrOr("hx-get", "") != "/accounts/home-loan/edit" || a.AttrOr("hx-target", "") != "#drawer-body" { // N-09
		t.Error("Edit terms should open the Accounts drawer for this loan")
	}
}

func TestChangeRate(t *testing.T) { // UT-7.3, N-06, N-07, X-14
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	dr := page(e, "/loans/home-loan/rate", c)
	if dr.Find(`input[name=rate]`).Length() != 1 || dr.Find(`input[data-pick=date][name=date]`).Length() != 1 {
		t.Error("rate drawer needs rate and date fields")
	}
	if dr.Find(`form[hx-post="/loans/home-loan/rate"]`).Length() != 1 {
		t.Error("drawer form should post to the loan")
	}

	res := e.do("POST", "/loans/home-loan/rate", url.Values{"rate": {"8.25"}, "date": {"2026-12-01"}}, c)
	if res.StatusCode != 303 || loc(res) != "/loans?loan=home-loan" {
		t.Fatalf("add rate: %d %q", res.StatusCode, loc(res))
	}
	d := page(e, "/loans?loan=home-loan", c)
	var h []string
	d.Find(`[data-testid="rate-row"]`).Each(func(_ int, s *goquery.Selection) { h = append(h, txt(s)) })
	if strings.Join(h, "|") != "8.25% from Dec 2026 · current|8.50% from Jul 2026|8.40% from Jul 2023|7.25% from Jan 2023" {
		t.Errorf("history %v", h)
	}
	if !strings.Contains(stat(d, "rate"), "8.25% · ₹42,100") || !strings.Contains(stat(d, "payoff"), "76 EMIs left") || !strings.Contains(stat(d, "payoff"), "Mar 2033") ||
		!strings.Contains(stat(d, "interest-left"), "₹7.2 L") {
		t.Errorf("projection did not use 8.25%%: %q / %q", stat(d, "payoff"), stat(d, "interest-left"))
	}
	if stat(d, "expected") != "Expected by schedule ₹27,05,823 from terms + rate history" && !strings.Contains(stat(d, "expected"), "₹27,05,823") {
		t.Errorf("older months must not change: %q", stat(d, "expected"))
	}
	if d.Find(`[data-testid="emi-row"]`).First().Find("td").Last().Text() != "8.50%" {
		t.Error("the Nov row keeps the rate in effect on its date")
	}

	for name, v := range map[string]struct {
		form url.Values
		err  string
		msg  string
	}{
		"same date": {url.Values{"rate": {"9"}, "date": {"2026-12-01"}}, "date", "already"},
		"bad rate":  {url.Values{"rate": {"abc"}, "date": {"2027-01-01"}}, "rate", "rate"},
		"no date":   {url.Values{"rate": {"9"}}, "date", "date"},
	} {
		res := e.do("POST", "/loans/home-loan/rate", v.form, c)
		if res.StatusCode != 422 {
			t.Errorf("%s: status %d", name, res.StatusCode)
			continue
		}
		d := doc(t, res)
		if got := txt(d.Find(`[data-testid="err-` + v.err + `"]`)); !strings.Contains(strings.ToLower(got), v.msg) {
			t.Errorf("%s: error %q", name, got)
		}
		if d.Find(`input[name=rate]`).AttrOr("value", "") != v.form.Get("rate") {
			t.Errorf("%s: rate not kept", name)
		}
	}
	if got := doHX(e, "POST", "/loans/home-loan/rate", url.Values{"rate": {"8"}, "date": {"2027-01-01"}}, c); got.Header.Get("HX-Redirect") != "/loans?loan=home-loan" {
		t.Errorf("htmx add: %q", got.Header.Get("HX-Redirect"))
	}
	if e.do("POST", "/loans/nope/rate", url.Values{"rate": {"8"}, "date": {"2027-01-01"}}, c).StatusCode != 404 {
		t.Error("unknown loan should be 404")
	}
}

func TestProjectionError(t *testing.T) { // EMI below the monthly interest
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	e.do("POST", "/loans/home-loan/rate", url.Values{"rate": {"40"}, "date": {"2026-12-01"}}, c)
	d := page(e, "/loans?loan=home-loan", c)
	if m := txt(d.Find(`[data-testid="projection-error"]`)); !strings.Contains(m, "below the monthly interest") {
		t.Errorf("message %q", m)
	}
	if d.Find(`[data-testid="stat-payoff"], [data-testid="stat-interest-left"]`).Length() != 0 {
		t.Error("payoff figures shown despite the error")
	}
	if d.Find(`[data-testid="stat-outstanding"]`).Length() != 1 {
		t.Error("the other figures should remain")
	}
}

func TestLoansScope(t *testing.T) { // N-10, X-05
	e := newEnv(t, true)
	d := loansPage(t, e, "?loan=home-loan", scopeCookie("spouse"))
	if d.Find(`[data-testid="loan-item"]`).Length() != 1 || txt(d.Find(`[data-testid="loan-title"]`)) != "Car loan · SBI" {
		t.Error("Spouse sees only the car loan")
	}
	d = loansPage(t, e, "", scopeCookie("mom"))
	empty := d.Find(`[data-testid="loans-empty"]`)
	if !strings.Contains(txt(empty), "No loans. Add one in Accounts.") || empty.Find(`a[href="/accounts"]`).Length() != 1 {
		t.Errorf("empty state %q", txt(empty))
	}
	if d.Find(`[data-testid="loan-item"]`).Length() != 0 {
		t.Error("Mom has no loans")
	}
}

func TestChangeRateBackfill(t *testing.T) { // an earlier date is inserted in date order (only the same date is refused)
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	if res := e.do("POST", "/loans/home-loan/rate", url.Values{"rate": {"9"}, "date": {"2026-01-01"}}, c); res.StatusCode != 303 {
		t.Fatalf("back-filled rate: %d", res.StatusCode)
	}
	d := page(e, "/loans?loan=home-loan", c)
	var h []string
	d.Find(`[data-testid="rate-row"]`).Each(func(_ int, s *goquery.Selection) { h = append(h, txt(s)) })
	if strings.Join(h, "|") != "8.50% from Jul 2026 · current|9.00% from Jan 2026|8.40% from Jul 2023|7.25% from Jan 2023" {
		t.Errorf("history %v", h)
	}
	if !strings.Contains(stat(d, "rate"), "8.50%") {
		t.Error("the current rate is the newest by date, not the last added")
	}
	if res := e.do("POST", "/loans/home-loan/rate", url.Values{"rate": {"9.5"}, "date": {"2026-01-01"}}, c); res.StatusCode != 422 {
		t.Errorf("same date again: %d", res.StatusCode)
	}
}
