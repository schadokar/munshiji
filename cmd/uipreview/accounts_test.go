package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func acctPage(t *testing.T, e *env, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	return page(e, "/accounts"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

func txt(s *goquery.Selection) string { return strings.Join(strings.Fields(s.Text()), " ") }

func acctRow(d *goquery.Document, id string) *goquery.Selection {
	return d.Find(`[data-testid="acct-row"][data-id="` + id + `"]`)
}

func TestAccountsBalanceSheet(t *testing.T) { // A-01..A-04, UT-5.1, UT-5.6
	d := acctPage(t, newEnv(t, true), "")
	for id, want := range map[string]string{"nw-value": "₹5,40,376", "nw-assets": "₹37,08,700", "nw-liabilities": "₹31,68,324"} {
		if got := txt(d.Find(`[data-testid="` + id + `"]`)); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
	if got := txt(d.Find(`[data-testid="as-of"]`)); !strings.Contains(got, "Self 30 Nov · Spouse 28 Nov · Mom 31 Oct") {
		t.Errorf("as of %q", got)
	}
	var sheets []string
	d.Find(`[data-testid="sheet"]`).Each(func(_ int, s *goquery.Selection) {
		var g []string
		s.Find(".grp b").Each(func(_ int, x *goquery.Selection) { g = append(g, x.Text()) })
		sheets = append(sheets, s.Find(".sheet-title").Text()+":"+strings.Join(g, "/"))
	})
	if strings.Join(sheets, " ") != "Assets:Cash & bank/Brokerages/Investments/Money lent Liabilities:Credit cards/Loans" {
		t.Errorf("sheets %v", sheets)
	}
	if got := txt(d.Find(`[data-testid="sheet"]`).First().Find(".grp").First()); got != "Cash & bank₹3,25,700" {
		t.Errorf("first group %q", got)
	}
	if d.Find(`[data-testid="acct-row"]`).Length() != 17 {
		t.Errorf("%d rows", d.Find(`[data-testid="acct-row"]`).Length())
	}
	hdfc := acctRow(d, "hdfc-savings")
	for sel, want := range map[string]string{".av": "HD", ".kind": "Savings account", ".owner": "Self", ".tg": "salary account", ".val": "₹1,84,200", ".chg": "▲ ₹34,200"} {
		if got := txt(hdfc.Find(sel)); got != want {
			t.Errorf("hdfc %s = %q, want %q", sel, got, want)
		}
	}
	// colours: asset up is good, liability up is bad, liability down is good
	if !hdfc.Find(".chg span").HasClass("good") || !acctRow(d, "icici-amazon").Find(".chg span").HasClass("bad") ||
		!acctRow(d, "hdfc-millennia").Find(".chg span").HasClass("good") {
		t.Error("change colours wrong")
	}
	car := acctRow(d, "car-loan")
	if txt(car.Find(".chg")) != "new" || car.Find(".chg .new").Length() != 1 {
		t.Errorf("car loan change %q", txt(car.Find(".chg")))
	}
	if next := acctRow(d, "zerodha-coin").Next(); next.AttrOr("data-id", "") != "axis-bluechip" || !next.HasClass("child") {
		t.Error("holding is not indented right under its brokerage")
	}
	for id, want := range map[string]bool{"sbi-savings": true, "stocks-zerodha": true, "hdfc-savings": false} {
		if (acctRow(d, id).Find(".unl").Length() == 1) != want {
			t.Errorf("%s unlinked badge should be %v", id, want)
		}
	}
	if d.Find(`[data-id="dad-ppf"]`).Length() != 0 || d.Find(`[data-id="old-axis"]`).Length() != 0 {
		t.Error("archived profile or archived account shown")
	}
}

func TestAccountsArchivedAndScope(t *testing.T) { // A-14 (list part), X-05
	e := newEnv(t, true)
	d := acctPage(t, e, "")
	if a := d.Find(`a[data-testid="show-archived"]`); a.AttrOr("href", "") != "/accounts?archived=1" || !strings.Contains(a.Text(), "Show archived (2)") {
		t.Errorf("toggle %q", a.Text())
	}
	d = acctPage(t, e, "?archived=1")
	if d.Find(`[data-testid="archived-row"]`).Length() != 2 || !strings.Contains(d.Find(`[data-testid="archived"]`).Text(), "Paytm Wallet") {
		t.Error("archived accounts not listed")
	}
	d = acctPage(t, e, "", scopeCookie("spouse"))
	if got := txt(d.Find(`[data-testid="nw-value"]`)); got != "₹2,14,374" || d.Find(`[data-testid="acct-row"]`).Length() != 6 {
		t.Errorf("spouse net worth %q, %d rows", got, d.Find(`[data-testid="acct-row"]`).Length())
	}
}

func drawer(t *testing.T, e *env, path string) *goquery.Document {
	t.Helper()
	return page(e, path, signedIn(e, "shubham"))
}

func TestDrawerBlocksFollowKind(t *testing.T) { // A-05, UT-5.2
	e := newEnv(t, true)
	d := drawer(t, e, "/accounts/drawer")
	if d.Find(`select[name=kind] option[selected]`).AttrOr("value", "") != "savings" || d.Find(`select[name=currency] option[selected]`).Text() != "INR" {
		t.Error("defaults should be Savings and INR")
	}
	var groups []string
	d.Find(`select[name=kind] optgroup`).Each(func(_ int, g *goquery.Selection) { groups = append(groups, g.AttrOr("label", "")) })
	if strings.Join(groups, ",") != "Cash & bank,Brokerage,Money lent,Credit cards,Investments,Loans" {
		t.Errorf("kind groups %v", groups)
	}
	if k := d.Find(`select[name=kind]`); k.AttrOr("hx-get", "") != "/accounts/drawer" || k.AttrOr("hx-trigger", "") != "change" {
		t.Error("kind select does not reload the drawer")
	}
	if d.Find(`[data-testid="loan-terms"], [name=parent]`).Length() != 0 {
		t.Error("savings must not show loan terms or a brokerage")
	}
	q := d.Find(`input[name=q]`)
	if q.AttrOr("hx-get", "") != "/catalogue/search?type=bank" || !strings.Contains(q.AttrOr("hx-trigger", ""), "delay:250ms") {
		t.Errorf("catalogue search: %q %q", q.AttrOr("hx-get", ""), q.AttrOr("hx-trigger", ""))
	}
	if d.Find(`#typeit`).Length() != 1 {
		t.Error("no 'Not in list? Type the name'")
	}

	mf := func(owner string) []string {
		d := drawer(t, e, "/accounts/drawer?kind=mutual_fund&owner="+owner)
		if d.Find(`select[name=parent][required]`).Length() != 1 || d.Find(`input[name=q]`).AttrOr("hx-get", "") != "/catalogue/search?type=mf" {
			t.Error("mutual fund needs a required brokerage and the mf catalogue")
		}
		var o []string
		d.Find(`select[name=parent] option[value!=""]`).Each(func(_ int, s *goquery.Selection) { o = append(o, s.AttrOr("value", "")) })
		return o
	}
	if got := mf("self"); strings.Join(got, ",") != "zerodha-coin" {
		t.Errorf("Self's brokerages %v", got)
	}
	if got := mf("spouse"); strings.Join(got, ",") != "groww" {
		t.Errorf("Spouse's brokerages %v", got)
	}
	d = drawer(t, e, "/accounts/drawer?kind=home_loan")
	for _, n := range []string{"principal", "rate", "tenure", "start", "emi"} {
		if d.Find(`[data-testid="loan-terms"] input[name=`+n+`]`).Length() != 1 {
			t.Errorf("loan terms lack %s", n)
		}
	}
	if d.Find(`[name=parent]`).Length() != 0 {
		t.Error("a loan has no brokerage")
	}
	d = drawer(t, e, "/accounts/drawer?kind=ppf")
	if d.Find(`[data-testid="loan-terms"], [name=parent], input[name=q]`).Length() != 0 {
		t.Error("PPF has no extra blocks")
	}
	if d.Find(`select[name=owner] option`).Length() != 3 {
		t.Error("owner list is the 3 active profiles")
	}
}

func TestDrawerEMI(t *testing.T) { // A-08 (server side)
	e := newEnv(t, true)
	d := drawer(t, e, "/accounts/drawer?kind=car_loan&principal=6,50,000&rate=8.75&tenure=60")
	if d.Find(`input[name=emi]`).AttrOr("value", "") != "13,414" || !strings.Contains(d.Find(`#emihint`).Text(), "₹13,414") {
		t.Errorf("emi %q hint %q", d.Find(`input[name=emi]`).AttrOr("value", ""), d.Find(`#emihint`).Text())
	}
	// the bank's figure, once typed, is kept
	d = drawer(t, e, "/accounts/drawer?kind=car_loan&principal=6,50,000&rate=8.75&tenure=60&emi=13,500&emi_touched=1")
	if d.Find(`input[name=emi]`).AttrOr("value", "") != "13,500" {
		t.Error("typed EMI was overwritten")
	}
	d = drawer(t, e, "/accounts/emi?principal=650000&rate=8.75&tenure=60")
	if o := d.Find(`input[name=emi][hx-swap-oob]`); o.AttrOr("value", "") != "13,414" || !strings.Contains(d.Text(), "₹13,414") {
		t.Errorf("emi endpoint: %q", d.Text())
	}
	d = drawer(t, e, "/accounts/emi?principal=650000&rate=8.75&tenure=60&emi_touched=1")
	if d.Find(`input[name=emi]`).Length() != 0 {
		t.Error("EMI endpoint must not replace a typed EMI")
	}
}

func TestCatalogueSearch(t *testing.T) { // UT-5.3
	e := newEnv(t, true)
	names := func(q string) []string {
		d := drawer(t, e, "/catalogue/search?"+q)
		var out []string
		d.Find("li[data-name]").Each(func(_ int, s *goquery.Selection) { out = append(out, s.AttrOr("data-name", "")) })
		return out
	}
	got := names("type=mf&q=parag+flexi")
	if len(got) == 0 || got[0] != "Parag Parikh Flexi Cap Fund - Direct Plan - Growth" {
		t.Fatalf("results %v", got)
	}
	for _, n := range got {
		if strings.Contains(strings.ToLower(n), "regular") || strings.Contains(strings.ToLower(n), "idcw") {
			t.Errorf("non Direct/Growth fund listed: %s", n)
		}
	}
	d := drawer(t, e, "/catalogue/search?type=mf&q=parag+flexi")
	if d.Find("li[data-id]").First().AttrOr("data-id", "") != "in:mf:122639" {
		t.Error("result has no catalogue id")
	}
	if got := names("type=bank&q=hdfc"); len(got) == 0 || !strings.Contains(got[0], "HDFC") {
		t.Errorf("banks %v", got)
	}
	if got := names("type=mf&q="); len(got) != 0 {
		t.Errorf("empty query should list nothing, got %d", len(got))
	}
	if d := drawer(t, e, "/catalogue/search?type=mf&q=zzzzzz"); d.Find("li.none").Length() != 1 {
		t.Error("no 'no match' hint")
	}
	if res := e.do("GET", "/catalogue/search?type=nope&q=a", nil, signedIn(e, "shubham")); res.StatusCode != 400 {
		t.Errorf("bad type: %d", res.StatusCode)
	}
}

func TestEditDrawer(t *testing.T) { // UT-5.5, A-12, A-13, A-15
	e := newEnv(t, true)
	d := drawer(t, e, "/accounts/axis-bluechip/edit")
	if !strings.Contains(d.Find("h2").First().Text(), "Edit account") || d.Find(`select[name=kind][disabled]`).Length() != 1 ||
		d.Find(`input[type=hidden][name=kind]`).AttrOr("value", "") != "mutual_fund" {
		t.Error("kind must be read-only on edit")
	}
	if d.Find(`input[name=name]`).AttrOr("value", "") != "Axis Bluechip Fund – Direct Growth" || d.Find(`select[name=parent] option[selected]`).AttrOr("value", "") != "zerodha-coin" {
		t.Error("edit does not show the saved values")
	}
	if d.Find(`input[name=q]`).Length() != 0 {
		t.Error("catalogue search is for new accounts only")
	}
	if got := d.Find(`a[data-testid="history"]`).AttrOr("href", ""); got != "/reports?tab=timeline&account=axis-bluechip" {
		t.Errorf("history link %q", got)
	}
	w := d.Find(`[data-testid="goal-warning"]`).Text()
	if !strings.Contains(w, "Home down payment") || !strings.Contains(w, "Europe trip") {
		t.Errorf("archive warning %q", w)
	}
	if d.Find(`details form[action="/accounts/axis-bluechip/archive"]`).Length() != 1 {
		t.Error("no archive form")
	}
	d = drawer(t, e, "/accounts/ppf/edit")
	if d.Find(`[data-testid="goal-warning"]`).Length() != 0 {
		t.Error("PPF is in no goal")
	}
	d = drawer(t, e, "/accounts/home-loan/edit")
	if d.Find(`[data-testid="loan-terms"] input[name=principal]`).AttrOr("value", "") != "48,50,000" || d.Find(`input[name=emi]`).AttrOr("value", "") != "42,100" {
		t.Error("loan terms not shown on edit")
	}
	if !strings.Contains(drawer(t, e, "/accounts/sbi-savings/edit").Find(`[data-testid="link-note"]`).Text(), "typed by hand") {
		t.Error("unlinked note missing")
	}
	if e.do("GET", "/accounts/nope/edit", nil, signedIn(e, "shubham")).StatusCode != 404 {
		t.Error("unknown account should be 404")
	}
}

func TestSaveAndArchive(t *testing.T) { // A-10, A-14, UT-5.4
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	save := func(v url.Values) *http.Response { return e.do("POST", "/accounts", v, c) }

	res := save(url.Values{"name": {"Federal Savings"}, "kind": {"savings"}, "owner": {"self"}, "currency": {"INR"}})
	if res.StatusCode != 303 || loc(res) != "/accounts" {
		t.Fatalf("save: %d %q", res.StatusCode, loc(res))
	}
	d := page(e, "/accounts", c)
	row := d.Find(`[data-testid="acct-row"]:contains("Federal Savings")`)
	if row.Length() != 1 || row.Find(".chg .new").Length() != 1 || txt(row.Find(".av")) != "FE" || row.Find(".unl").Length() != 1 {
		t.Errorf("new account row: %q", txt(row))
	}
	if g := row.PrevAll().Filter(".grp").First(); !strings.Contains(g.Text(), "Cash & bank") {
		t.Errorf("new account is under %q", g.Text())
	}
	// picked from the catalogue: linked
	save(url.Values{"name": {"HDFC Bank"}, "kind": {"savings"}, "owner": {"spouse"}, "catalogue_id": {"in:bank:HDFC"}})
	if r := page(e, "/accounts", c).Find(`[data-testid="acct-row"]:contains("HDFC Bank")`); r.Length() != 1 || r.Find(".unl").Length() != 0 {
		t.Error("catalogue pick should not be unlinked")
	}
	// edit renames
	save(url.Values{"edit": {"ppf"}, "name": {"PPF (Self)"}, "kind": {"ppf"}, "owner": {"self"}, "currency": {"INR"}})
	if acctRow(page(e, "/accounts", c), "ppf").Find(".nm").Text() == "" || !strings.Contains(txt(acctRow(page(e, "/accounts", c), "ppf").Find(".nm")), "PPF (Self)") {
		t.Error("edit did not rename")
	}

	before := txt(page(e, "/accounts", c).Find(`[data-testid="nw-assets"]`))
	res = e.do("POST", "/accounts/hdfc-savings/archive", url.Values{}, c)
	if res.StatusCode != 303 || loc(res) != "/accounts" {
		t.Fatalf("archive: %d", res.StatusCode)
	}
	d = page(e, "/accounts", c)
	if d.Find(`[data-id="hdfc-savings"][data-testid="acct-row"]`).Length() != 0 || txt(d.Find(`[data-testid="nw-assets"]`)) == before {
		t.Error("archived account still in the list or totals")
	}
	d = page(e, "/accounts?archived=1", c)
	if !strings.Contains(d.Find(`[data-testid="archived"]`).Text(), "HDFC Savings") || !strings.Contains(d.Find(`[data-testid="show-archived"]`).Text(), "Hide archived (3)") {
		t.Error("archived account not under Show archived")
	}
	// htmx save: redirect header instead of a 303
	res = e.do("POST", "/accounts", url.Values{"name": {"Another"}, "kind": {"savings"}, "owner": {"self"}}, c)
	_ = res
	req := url.Values{"name": {"Via htmx"}, "kind": {"savings"}, "owner": {"self"}}
	hr := doHX(e, "POST", "/accounts", req, c)
	if hr.StatusCode != 200 || hr.Header.Get("HX-Redirect") != "/accounts" {
		t.Errorf("htmx save: %d %q", hr.StatusCode, hr.Header.Get("HX-Redirect"))
	}
}

func TestSaveValidation(t *testing.T) { // A-09, A-11, X-14, step 5 rules
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	rowsBefore := page(e, "/accounts", c).Find(`[data-testid="acct-row"]`).Length()
	post := func(v url.Values) *goquery.Document {
		res := e.do("POST", "/accounts", v, c)
		if res.StatusCode != 422 {
			t.Fatalf("status %d for %v", res.StatusCode, v)
		}
		return doc(t, res)
	}
	errOf := func(d *goquery.Document, f string) string { return txt(d.Find(`[data-testid="err-` + f + `"]`)) }

	d := post(url.Values{"name": {"My fund"}, "kind": {"mutual_fund"}, "owner": {"self"}})
	if !strings.Contains(errOf(d, "parent"), "brokerage") || d.Find(`input[name=name]`).AttrOr("value", "") != "My fund" {
		t.Errorf("MF without brokerage: %q", errOf(d, "parent"))
	}
	d = post(url.Values{"name": {"My fund"}, "kind": {"mutual_fund"}, "owner": {"self"}, "parent": {"groww"}}) // Spouse's brokerage
	if !strings.Contains(errOf(d, "parent"), "same owner") {
		t.Errorf("other owner's brokerage: %q", errOf(d, "parent"))
	}
	d = post(url.Values{"name": {"Car 2"}, "kind": {"car_loan"}, "owner": {"self"}, "principal": {"5,00,000"}})
	if errOf(d, "rate") == "" || errOf(d, "tenure") == "" || errOf(d, "start") == "" || d.Find(`input[name=principal]`).AttrOr("value", "") != "5,00,000" {
		t.Errorf("loan without terms: rate %q tenure %q", errOf(d, "rate"), errOf(d, "tenure"))
	}
	d = post(url.Values{"name": {" "}, "kind": {"savings"}, "owner": {"self"}})
	if errOf(d, "name") == "" {
		t.Error("empty name accepted")
	}
	d = post(url.Values{"name": {"hdfc savings"}, "kind": {"savings"}, "owner": {"self"}})
	if !strings.Contains(errOf(d, "name"), "already") {
		t.Errorf("duplicate: %q", errOf(d, "name"))
	}
	if res := e.do("POST", "/accounts", url.Values{"name": {"HDFC Savings"}, "kind": {"savings"}, "owner": {"mom"}}, c); res.StatusCode != 303 {
		t.Errorf("same name for another owner: %d", res.StatusCode)
	}
	if got := page(e, "/accounts", c).Find(`[data-testid="acct-row"]`).Length(); got != rowsBefore+1 {
		t.Errorf("rows %d, want %d (errors must not save)", got, rowsBefore+1)
	}
	ok := url.Values{"name": {"Car 3"}, "kind": {"car_loan"}, "owner": {"self"}, "principal": {"5,00,000"}, "rate": {"9"}, "tenure": {"48"}, "start": {"2026-12-01"}}
	if res := e.do("POST", "/accounts", ok, c); res.StatusCode != 303 {
		t.Errorf("valid loan: %d", res.StatusCode)
	}
}
