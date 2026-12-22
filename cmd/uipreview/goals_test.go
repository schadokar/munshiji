package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func goalsPage(t *testing.T, e *env, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	return page(e, "/goals"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

func card(d *goquery.Document, id string) *goquery.Selection {
	return d.Find(`[data-testid="goal-card"][data-id="` + id + `"]`)
}

func names(d *goquery.Document) string {
	var n []string
	d.Find(`[data-testid="goal-card"] h3`).Each(func(_ int, s *goquery.Selection) { n = append(n, txt(s)) })
	return strings.Join(n, ",")
}

func TestGoalCards(t *testing.T) { // G-01, G-02, G-05
	d := goalsPage(t, newEnv(t, true), "")
	if got := names(d); got != "Home down payment,Europe trip,Emergency fund" {
		t.Fatalf("cards %s", got)
	}
	home := card(d, "home-dp")
	for _, want := range []string{"Dec 2027", "₹9.7 L of ₹30.0 L", "32% complete", "₹20.3 L left", "12 months", "Needed ₹1.7 L / mo", "Self ₹7.9 L", "Spouse ₹1.9 L", "shared",
		"Stocks · Zerodha · Self 100% ₹4.8 L", "Axis Bluechip Fund – Direct Growth · Self 50% ₹3.1 L", "Kotak Savings · Spouse 40% ₹38,600"} {
		if !strings.Contains(txt(home), want) {
			t.Errorf("Home card %q lacks %q", txt(home), want)
		}
	}
	segs := home.Find(".bar > i") // 32% is in the orange band (D-080)
	if segs.Length() != 1 || !strings.Contains(segs.First().AttrOr("style", ""), "background:var(--loans)") {
		t.Error("bar should be one fill coloured by band")
	}
	eu := card(d, "europe")
	for _, want := range []string{"Jun 2027", "₹3.6 L left", "6 months", "Needed ₹59,930 / mo", "Self ₹1.4 L"} {
		if !strings.Contains(txt(eu), want) {
			t.Errorf("Europe card %q lacks %q", txt(eu), want)
		}
	}
	em := card(d, "emergency")
	if !em.HasClass("done") || !strings.Contains(txt(em.Find(".badge")), "achieved") || em.Find(".pace").Length() != 0 || !strings.Contains(txt(em), "₹2.5 L of ₹2.4 L") {
		t.Errorf("achieved card: %q", txt(em))
	}
}

func TestGoalsScope(t *testing.T) { // G-13, X-05
	e := newEnv(t, true)
	for scope, want := range map[string]string{"mom": "Emergency fund", "spouse": "Home down payment", "self": "Home down payment,Europe trip"} {
		if got := names(goalsPage(t, e, "", scopeCookie(scope))); got != want {
			t.Errorf("%s: %s, want %s", scope, got, want)
		}
	}
}

func drawerDoc(t *testing.T, e *env, path string) *goquery.Document {
	t.Helper()
	return page(e, path, signedIn(e, "shubham"))
}

func rowIDs(d *goquery.Document) string {
	var ids []string
	d.Find(`[data-testid="alloc-row"]`).Each(func(_ int, r *goquery.Selection) { ids = append(ids, r.AttrOr("data-id", "")) })
	return strings.Join(ids, ",")
}

func addIDs(d *goquery.Document) string {
	var ids []string
	d.Find(`select[name=add] option[value!=""]`).Each(func(_ int, r *goquery.Selection) { ids = append(ids, r.AttrOr("value", "")) })
	return strings.Join(ids, ",")
}

func TestGoalDrawerNew(t *testing.T) { // G-06 (H), G-07, G-12, UT-8.2
	e := newEnv(t, true)
	d := drawerDoc(t, e, "/goals/drawer")
	if !strings.Contains(d.Find("h2").First().Text(), "New goal") {
		t.Error("title")
	}
	for _, n := range []string{"name", "target", "date"} {
		if d.Find(`input[name=`+n+`]`).Length() != 1 {
			t.Errorf("missing %s", n)
		}
	}
	if d.Find(`input[name=date]`).AttrOr("data-pick", "") != "month" {
		t.Error("date is a month input")
	}
	var mem []string
	d.Find(`input[name=member]`).Each(func(_ int, s *goquery.Selection) {
		if _, on := s.Attr("checked"); on {
			mem = append(mem, s.AttrOr("value", "")+"*")
		} else {
			mem = append(mem, s.AttrOr("value", ""))
		}
	})
	if strings.Join(mem, ",") != "self*,spouse,mom" {
		t.Errorf("members %v (Self ticked, Dad never listed)", mem)
	}
	// a new goal has no rows; the dropdown offers only Self's cash and investment assets: no loan, no card, no money lent (T-30.1)
	if got := rowIDs(d); got != "" {
		t.Errorf("allocation rows %s", got)
	}
	if got := addIDs(d); got != "hdfc-savings,axis-bluechip,ppf,epf-self,stocks-zerodha" { // Stocks is 100% used: last, in the disabled group
		t.Errorf("dropdown %s", got)
	}
	for _, bad := range []string{"home-loan", "icici-amazon", "lent-ramesh", "car-loan", "hdfc-millennia"} {
		if d.Find(`option[value="`+bad+`"]`).Length() != 0 {
			t.Errorf("%s must never be listed", bad)
		}
	}
	if o := txt(d.Find(`option[value="axis-bluechip"]`)); !strings.Contains(o, "₹6.1 L · 70% used by others") {
		t.Errorf("axis option %q", o)
	}
	// picking adds one empty row and it leaves the dropdown; × brings it back (T-30.2)
	d = drawerDoc(t, e, "/goals/drawer?member=self&add=axis-bluechip")
	if rowIDs(d) != "axis-bluechip" || d.Find(`option[value="axis-bluechip"]`).Length() != 0 || d.Find(`button[name=remove][value="axis-bluechip"]`).Length() != 1 {
		t.Errorf("after add: rows %q", rowIDs(d))
	}
	d = drawerDoc(t, e, "/goals/drawer?member=self&pct.axis-bluechip=&remove=axis-bluechip")
	if rowIDs(d) != "" || d.Find(`option[value="axis-bluechip"]`).Length() != 1 {
		t.Error("remove should put the account back in the dropdown")
	}
	d = drawerDoc(t, e, "/goals/drawer?member=self&add=axis-bluechip")
	// G-07: value, used by other goals, free, this goal's % input
	axis := d.Find(`[data-testid="alloc-row"][data-id="axis-bluechip"]`)
	if !strings.Contains(txt(axis), "₹6.1 L") || !strings.Contains(txt(axis), "70% other · 30% free") || axis.Find(`input[name="pct.axis-bluechip"]`).Length() != 1 {
		t.Errorf("axis row %q", txt(axis))
	}
	if p := axis.Find(`input[name="pct.axis-bluechip"]`); p.AttrOr("hx-post", "") != "/goals/preview" || !strings.Contains(p.AttrOr("hx-trigger", ""), "delay:250ms") {
		t.Error("% inputs update the panel live")
	}
	if mc := d.Find(`input[name=member]`).First(); mc.AttrOr("hx-get", "") != "/goals/drawer" {
		t.Error("members reload the allocation table")
	}
	// another scope ticks that profile instead
	d = page(e, "/goals/drawer", signedIn(e, "shubham"), scopeCookie("spouse"))
	if _, on := d.Find(`input[name=member][value=spouse]`).Attr("checked"); !on {
		t.Error("spouse scope should tick Spouse")
	}
	d = drawerDoc(t, e, "/goals/drawer?member=self&member=spouse")
	if got := addIDs(d); !strings.Contains(got, "kotak-savings") || !strings.Contains(got, "ppfas-flexi") || strings.Contains(got, "car-loan") {
		t.Errorf("Self + Spouse options %s", got)
	}
	if o := txt(d.Find(`option[value="kotak-savings"]`)); !strings.HasSuffix(o, "Spouse") { // Household Scope names the owner
		t.Errorf("owner in option %q", o)
	}
}

func TestGoalDrawerEdit(t *testing.T) {
	e := newEnv(t, true)
	d := drawerDoc(t, e, "/goals/drawer?id=home-dp")
	if !strings.Contains(d.Find("h2").First().Text(), "Edit goal") || d.Find(`input[name=name]`).AttrOr("value", "") != "Home down payment" ||
		d.Find(`input[name=target]`).AttrOr("value", "") != "30,00,000" || d.Find(`input[name=date]`).AttrOr("value", "") != "2027-12" {
		t.Error("edit does not show the saved goal")
	}
	axis := d.Find(`[data-testid="alloc-row"][data-id="axis-bluechip"]`)
	if axis.Find("input").AttrOr("value", "") != "50" || !strings.Contains(txt(axis), "20% other · 80% free") {
		t.Errorf("axis row %q", txt(axis))
	}
	if d.Find(`form[action="/goals/home-dp/archive"]`).Length() != 1 {
		t.Error("no archive action")
	}
	// removing a member drops their allocations, with a notice
	d = drawerDoc(t, e, "/goals/drawer?id=home-dp&name=Home&member=self&prev=self,spouse&pct.kotak-savings=40&pct.ppfas-flexi=100")
	if n := txt(d.Find(`[data-testid="dropped"]`)); !strings.Contains(n, "Spouse") || !strings.Contains(n, "2") || !strings.Contains(n, "removed") {
		t.Errorf("dropped notice %q", n)
	}
	if d.Find(`[data-id="kotak-savings"]`).Length() != 0 {
		t.Error("Spouse's accounts are still listed")
	}
}

func goalPreview(t *testing.T, v url.Values) *goquery.Document {
	t.Helper()
	e := newEnv(t, true)
	res := e.do("POST", "/goals/preview", v, signedIn(e, "shubham"))
	if res.StatusCode != 200 {
		t.Fatalf("preview %d", res.StatusCode)
	}
	return doc(t, res)
}

func TestGoalPreview(t *testing.T) { // UT-8.3, G-08, G-09
	base := func(axis string) url.Values {
		return url.Values{"id": {"home-dp"}, "target": {"30,00,000"}, "member": {"self", "spouse"}, "pct.axis-bluechip": {axis}}
	}
	d := goalPreview(t, base("90")) // Europe already uses 20%
	if st := txt(d.Find(`#st-axis-bluechip`)); !strings.Contains(st, "over") {
		t.Errorf("row status %q", st)
	}
	if o := txt(d.Find(`[data-testid="over"]`)); !strings.Contains(o, "Axis Bluechip Fund – Direct Growth") {
		t.Errorf("warning %q", o)
	}
	if b := d.Find(`button#save[hx-swap-oob]`); b.Length() != 1 {
		t.Error("save button is not swapped")
	} else if _, off := b.Attr("disabled"); !off {
		t.Error("Save must be disabled")
	}
	d = goalPreview(t, base("80"))
	if d.Find(`[data-testid="over"]`).Length() != 0 || strings.Contains(txt(d.Find(`#st-axis-bluechip`)), "over") {
		t.Error("80% should clear the warning")
	}
	if _, off := d.Find(`button#save`).Attr("disabled"); off {
		t.Error("Save should be enabled again")
	}
	if s := txt(d.Find(`#gsum`)); !strings.Contains(s, "₹4,88,000") || !strings.Contains(s, "16%") || !strings.Contains(s, "₹30,00,000") {
		t.Errorf("summary %q", s)
	}
}

func TestGoalSaveRules(t *testing.T) { // G-11, X-14
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	post := func(v url.Values) *goquery.Document {
		res := e.do("POST", "/goals", v, c)
		if res.StatusCode != 422 {
			t.Fatalf("status %d for %v", res.StatusCode, v)
		}
		return doc(t, res)
	}
	errOf := func(d *goquery.Document, k string) string { return txt(d.Find(`[data-testid="err-` + k + `"]`)) }

	d := post(url.Values{"name": {"Trip"}, "target": {"5,00,000"}})
	if !strings.Contains(errOf(d, "members"), "at least one") || d.Find(`input[name=name]`).AttrOr("value", "") != "Trip" {
		t.Errorf("no members: %q", errOf(d, "members"))
	}
	d = post(url.Values{"name": {""}, "target": {"abc"}, "member": {"self"}})
	if errOf(d, "name") == "" || errOf(d, "target") == "" || d.Find(`input[name=target]`).AttrOr("value", "") != "abc" {
		t.Error("name and target errors, values kept")
	}
	d = post(url.Values{"name": {"Big"}, "target": {"1,00,000"}, "member": {"self"}, "date": {"nope"}})
	if errOf(d, "date") == "" {
		t.Error("bad date accepted")
	}
	d = post(url.Values{"name": {"Over"}, "target": {"1,00,000"}, "member": {"self"}, "pct.axis-bluechip": {"90"}, "pct.hdfc-savings": {"abc"}})
	if !strings.Contains(errOf(d, "pct-axis-bluechip"), "over 100%") || errOf(d, "pct-hdfc-savings") == "" ||
		d.Find(`input[name="pct.axis-bluechip"]`).AttrOr("value", "") != "90" || !strings.Contains(txt(d.Find(`[data-testid="over"]`)), "Axis Bluechip") {
		t.Errorf("allocation errors: %q / %q", errOf(d, "pct-axis-bluechip"), errOf(d, "pct-hdfc-savings"))
	}
	if names(goalsPage(t, e, "")) != "Home down payment,Europe trip,Emergency fund" {
		t.Error("an invalid save must not create a goal")
	}
}

func TestGoalSaveEditArchive(t *testing.T) { // G-03, G-04, G-14
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	// no date: only the amount left; Spouse's account ignored because Spouse is not a member
	res := e.do("POST", "/goals", url.Values{"name": {"Car fund"}, "target": {"5,00,000"}, "member": {"self"}, "pct.hdfc-savings": {"50"}, "pct.kotak-savings": {"100"}}, c)
	if res.StatusCode != 303 || loc(res) != "/goals" {
		t.Fatalf("save: %d %q", res.StatusCode, loc(res))
	}
	d := goalsPage(t, e, "")
	car := card(d, "car-fund")
	if car.Length() != 1 || !strings.Contains(txt(car), "₹4.1 L left") || !strings.Contains(txt(car), "Target: No date set") || strings.Contains(txt(car), "/ mo") || strings.Contains(txt(car), "Kotak") {
		t.Errorf("no-date card: %q", txt(car))
	}
	// passed date: flagged, no per-month figure
	e.do("POST", "/goals", url.Values{"name": {"Old plan"}, "target": {"5,00,000"}, "date": {"2026-06"}, "member": {"self"}, "pct.ppf": {"10"}}, c)
	old := card(goalsPage(t, e, ""), "old-plan")
	if !strings.Contains(txt(old), "Target date passed") || strings.Contains(txt(old), "/ mo") {
		t.Errorf("passed card: %q", txt(old))
	}
	// edit
	e.do("POST", "/goals", url.Values{"id": {"europe"}, "name": {"Europe 2027"}, "target": {"5,00,000"}, "date": {"2027-06"}, "member": {"self"}, "pct.axis-bluechip": {"20"}, "pct.hdfc-savings": {"10"}}, c)
	if !strings.Contains(names(goalsPage(t, e, "")), "Europe 2027") {
		t.Error("edit did not rename")
	}

	// archive: leaves the grid, frees its %; unarchive brings it back
	if d := goalsPage(t, e, ""); !strings.Contains(txt(d.Find(`[data-testid="show-archived"]`)), "Show archived (1)") {
		t.Errorf("seeded archived goal: %q", txt(d.Find(`[data-testid="show-archived"]`)))
	}
	if res := e.do("POST", "/goals/europe/archive", url.Values{}, c); res.StatusCode != 303 || loc(res) != "/goals" {
		t.Fatalf("archive: %d", res.StatusCode)
	}
	d = goalsPage(t, e, "?archived=1")
	if card(d, "europe").Length() != 0 || d.Find(`[data-testid="archived-goal"][data-id="europe"] form[action="/goals/europe/unarchive"]`).Length() != 1 ||
		!strings.Contains(txt(d.Find(`[data-testid="show-archived"]`)), "Hide archived (2)") {
		t.Error("archived goal not under Show archived")
	}
	dr := drawerDoc(t, e, "/goals/drawer?member=self&add=axis-bluechip")
	if got := txt(dr.Find(`[data-testid="alloc-row"][data-id="axis-bluechip"]`)); !strings.Contains(got, "50% other · 50% free") {
		t.Errorf("archiving should free its %%: %q", got)
	}
	e.do("POST", "/goals/europe/unarchive", url.Values{}, c)
	if got := txt(drawerDoc(t, e, "/goals/drawer?member=self&add=axis-bluechip").Find(`[data-testid="alloc-row"][data-id="axis-bluechip"]`)); !strings.Contains(got, "70% other · 30% free") {
		t.Errorf("after unarchive: %q", got)
	}
	if e.do("POST", "/goals/nope/archive", url.Values{}, c).StatusCode != 404 {
		t.Error("unknown goal should be 404")
	}
	if got := doHX(e, "POST", "/goals", url.Values{"name": {"Via htmx"}, "target": {"1,00,000"}, "member": {"self"}}, c); got.Header.Get("HX-Redirect") != "/goals" {
		t.Errorf("htmx save: %q", got.Header.Get("HX-Redirect"))
	}
}

func TestGoalSummaryCard(t *testing.T) { // D-129
	e := newEnv(t, true)
	d := goalsPage(t, e, "")
	if d.Find(`[data-testid=goal-summary] + .ggrid`).Length() != 1 || d.Find(`[data-testid=goal-summary] > div`).Length() != 4 {
		t.Fatal("summary card should sit above the cards with four cells")
	}
	if got := txt(d.Find(`[data-testid=sum-goals]`)); !strings.Contains(got, "3") || !strings.Contains(got, "1 shared") {
		t.Errorf("goals cell = %q", got)
	}
}
