package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// designForm posts check-in 2 of design/ui-02-checkin.html (Self, 30 Nov 2026).
func designForm() url.Values {
	v := url.Values{"profile": {"self"}, "edit": {"ci-self-nov"}}
	for k, a := range map[string]string{"hdfc": "1,84,200", "zc": "2000", "axis": "6,10,000", "zer": "4,80,000", "ppf": "3,20,000",
		"epf": "9,50,000", "ram": "50000", "icici": "32,400", "home": "24,82,798"} {
		v.Set("acc."+k, a)
	}
	v.Set("inc.0.name", "Salary")
	v.Set("inc.0.val", "2,10,000")
	v.Set("inc.1.name", "Interest")
	v.Set("inc.1.val", "3200")
	v.Set("con.axis.0.val", "40000")
	v.Set("con.ppf.0.val", "12500")
	v.Set("con.home.0.val", "42100")
	for i, e := range [][]string{{"hdfc", "Rent", "Nov rent", "35000"}, {"icici", "Groceries", "BigBasket", "14500"},
		{"hdfc", "Utilities", "", "3200"}, {"icici", "Dining out", "", "6800"}} {
		k := string(rune('0' + i))
		v.Set("exp."+k+".acc", e[0])
		v.Set("exp."+k+".cat", e[1])
		v.Set("exp."+k+".note", e[2])
		v.Set("exp."+k+".val", e[3])
	}
	return v
}

func preview(t *testing.T, v url.Values) *goquery.Document {
	t.Helper()
	e := newEnv(t, true)
	res := e.do("POST", "/checkins/preview", v, signedIn(e, "shubham"))
	if res.StatusCode != 200 {
		t.Fatalf("preview status %d", res.StatusCode)
	}
	return doc(t, res)
}

func live(d *goquery.Document, id string) string {
	return strings.TrimSpace(d.Find(`[data-testid="live-` + id + `"]`).Text())
}

func TestCheckinSectionsAndGroups(t *testing.T) { // C-01, C-03, C-04, UT-4.1-4.4
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/checkins/new?profile=self", c)
	var heads []string
	d.Find("section.sec h2").Each(func(_ int, h *goquery.Selection) { heads = append(heads, h.Text()) })
	if strings.Join(heads, ",") != "Assets,Liabilities,Income,Contributions,Expenses" {
		t.Errorf("sections %v (Self has no foreign account, so no FX section)", heads)
	}
	groups := func(sel string) string {
		var g []string
		d.Find(sel + " .group b").Each(func(_ int, s *goquery.Selection) { g = append(g, s.Text()) })
		return strings.Join(g, ",")
	}
	if got := groups("#s1"); got != "Cash & bank,Brokerages,Investments,Money lent" {
		t.Errorf("asset groups %q", got)
	}
	if got := groups("#s2"); got != "Credit cards,Loans" {
		t.Errorf("liability groups %q", got)
	}
	// holdings are indented under their brokerage (UT-4.2)
	zc := d.Find(`#s1 .row:has(input[name="acc.zc"])`)
	if next := zc.Next(); !next.HasClass("child") || next.Find(`input[name="acc.axis"]`).Length() != 1 {
		t.Error("Axis fund is not an indented row under Zerodha Coin")
	}
	// Money lent has its own group inside Assets (UT-4.3); the card sits under Liabilities (UT-4.4)
	if d.Find(`#s1 input[name="acc.ram"]`).Length() != 1 || d.Find(`#s2 input[name="acc.icici"]`).Length() != 1 || d.Find(`#s1 input[name="acc.icici"]`).Length() != 0 {
		t.Error("Money lent / credit card in the wrong section")
	}
	// C-18: no add-account control, only the hint linking to Accounts
	for _, s := range []string{"#s1", "#s2"} {
		if d.Find(s+` .hint a[href="/accounts"]`).Length() != 1 {
			t.Errorf("%s: missing 'Add it in Accounts' hint", s)
		}
	}
	// FX section only for a profile with a USD account
	d = page(e, "/checkins/new?profile=spouse", c)
	if d.Find("#s6").Length() != 1 || d.Find(`input[name="fx.USD"]`).Length() != 1 {
		t.Error("Spouse (USD account) needs the FX section")
	}
}

func TestCheckinHTMXAttributes(t *testing.T) { // UT-4.5
	e := newEnv(t, true)
	d := page(e, "/checkins/new?profile=self", signedIn(e, "shubham"))
	n := 0
	d.Find("#checkin input.amt, #checkin select").Each(func(_ int, s *goquery.Selection) {
		n++
		if s.AttrOr("hx-post", "") != "/checkins/preview" || !strings.Contains(s.AttrOr("hx-trigger", ""), "delay:300ms") ||
			s.AttrOr("hx-target", "") != "#live" || s.AttrOr("hx-include", "") != "#checkin" {
			t.Errorf("input %q lacks the htmx attributes", s.AttrOr("name", ""))
		}
		if s.Is("input") && s.AttrOr("pattern", "") == "" {
			t.Errorf("amount %q has no pattern (C-15)", s.AttrOr("name", ""))
		}
	})
	if n < 10 {
		t.Errorf("only %d inputs checked", n)
	}
	if d.Find(`#live`).Length() != 1 {
		t.Error("no #live panel")
	}
}

func TestCheckinPrefillVsEdit(t *testing.T) { // C-02, C-22
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/checkins/new?profile=self", c)
	if d.Find(`input[name="acc.hdfc"]`).AttrOr("value", "") != "1,84,200" || len(d.Find(`input[name^="exp."]`).Nodes) != 0 {
		t.Error("new form should prefill balances from the last check-in and start with no expenses")
	}
	if !strings.Contains(d.Find(".pill").Text(), "Prefilled from 30 Nov 2026") {
		t.Errorf("pill %q", d.Find(".pill").Text())
	}
	d = page(e, "/checkins/ci-self-nov", c)
	row := d.Find(`.row:has(input[name="acc.hdfc"])`)
	if row.Find("input").AttrOr("value", "") != "1,84,200" || !strings.Contains(row.Find(".prev").Text(), "₹1,50,000") {
		t.Errorf("edit row: %q", row.Text())
	}
	if d.Find(`input[name$=".val"][name^="exp."]`).Length() != 4 {
		t.Error("edit should load the 4 saved expenses")
	}
	if e.do("GET", "/checkins/nope", nil, c).StatusCode != 404 {
		t.Error("unknown check-in should be 404")
	}
}

func TestCheckinNewAndBaseline(t *testing.T) { // C-16, C-17, C-11, UT-4.6, UT-4.7
	e := newEnv(t, true)
	d := page(e, "/checkins/new?profile=spouse", signedIn(e, "shubham"))
	usb := d.Find(`.row:has(input[name="acc.usb"])`)
	if usb.Find(".tag.new").Length() != 1 || strings.Contains(usb.Find(".prev").Text(), "last") {
		t.Errorf("new account row: %q", usb.Text())
	}
	if car := d.Find(`.row:has(input[name="acc.car"])`); !strings.Contains(car.Text(), "baseline") {
		t.Errorf("loan row: %q", car.Text())
	}
	if d.Find(`.row:has(input[name="acc.kotak"]) .tag.new`).Length() != 0 {
		t.Error("an old account must not show new")
	}
	var from []string
	d.Find(`#exp-rows select[name$=".acc"] option`).Each(func(_ int, o *goquery.Selection) { from = append(from, o.Text()) })
	d2 := page(e, "/checkins/ci-spouse-nov", signedIn(e, "shubham"))
	d2.Find(`select[name="exp.0.acc"] option`).Each(func(_ int, o *goquery.Selection) { from = append(from, o.Text()) })
	if strings.Join(from, ",") != "Kotak Savings,HDFC Millennia,US Brokerage" && strings.Join(from, ",") != "Kotak Savings,HDFC Millennia" {
		t.Errorf("paid-from options %v", from)
	}
	if strings.Contains(strings.Join(from, ","), "HDFC Savings") || strings.Contains(strings.Join(from, ","), "Groww") {
		t.Error("paid-from lists another profile's or a brokerage account")
	}
}

func TestLivePanelDesignNumbers(t *testing.T) { // C-05, UT-4.5, UT-4.5b
	e := newEnv(t, true)
	pages := map[string]*goquery.Document{
		"edit page":    page(e, "/checkins/ci-self-nov", signedIn(e, "shubham")),
		"preview post": preview(t, designForm()),
	}
	want := map[string]string{"assets": "₹25,96,200", "liabilities": "₹25,15,198", "networth": "₹81,002", "nwchange": "▲ ₹1,46,141",
		"income": "₹2,13,200", "invested": "₹52,500 · 25%", "principal": "₹24,341 · 11%", "tocash": "₹31,300 · 15%",
		"spent": "₹1,05,059", "tracked": "₹59,500", "untracked": "₹27,800 · 32%", "interest": "₹17,759"}
	for name, d := range pages {
		for id, w := range want {
			if got := live(d, id); got != w {
				t.Errorf("%s: %s = %q, want %q", name, id, got, w)
			}
		}
		if !strings.Contains(live(d, "identity"), "✓") || d.Find(`[data-testid="live-warning"]`).HasClass("bad") {
			t.Errorf("%s: identity %q", name, live(d, "identity"))
		}
	}
	d := pages["preview post"]
	if d.Find(`#sumA[hx-swap-oob]`).Length() != 1 || strings.TrimSpace(d.Find("#sumX").Text()) != "₹59,500" {
		t.Error("section totals are not sent as out-of-band swaps")
	}
}

func TestLivePanelChanges(t *testing.T) { // C-06 (as H), C-07, C-08, C-09, C-10, C-12
	base := preview(t, designForm())
	change := func(name string, mod func(url.Values)) *goquery.Document {
		v := designForm()
		mod(v)
		return preview(t, v)
	}
	// C-06 HDFC +₹10,000
	d := change("hdfc", func(v url.Values) { v.Set("acc.hdfc", "1,94,200") })
	for id, w := range map[string]string{"assets": "₹26,06,200", "networth": "₹91,002", "spent": "₹95,059", "untracked": "₹17,800 · 23%"} {
		if got := live(d, id); got != w {
			t.Errorf("C-06 %s = %q, want %q", id, got, w)
		}
	}
	// C-07 card owes +₹5,000: liabilities up, net worth down, spent up
	d = change("card", func(v url.Values) { v.Set("acc.icici", "37,400") })
	for id, w := range map[string]string{"liabilities": "₹25,20,198", "networth": "₹76,002", "spent": "₹1,10,059"} {
		if got := live(d, id); got != w {
			t.Errorf("C-07 %s = %q, want %q", id, got, w)
		}
	}
	// C-08 loan outstanding −₹10,000 more: interest falls, spent falls, principal rises
	d = change("loan", func(v url.Values) { v.Set("acc.home", "24,72,798") })
	for id, w := range map[string]string{"interest": "₹7,759", "spent": "₹95,059", "principal": "₹34,341 · 16%"} {
		if got := live(d, id); got != w {
			t.Errorf("C-08 %s = %q, want %q", id, got, w)
		}
	}
	// C-09 one more expense of ₹5,000: tracked up, untracked down, spent unchanged
	d = change("exp", func(v url.Values) {
		v.Set("exp.9.acc", "hdfc")
		v.Set("exp.9.cat", "Other")
		v.Set("exp.9.val", "5000")
	})
	for id, w := range map[string]string{"tracked": "₹64,500", "untracked": "₹22,800 · 26%", "spent": "₹1,05,059"} {
		if got := live(d, id); got != w {
			t.Errorf("C-09 %s = %q, want %q", id, got, w)
		}
	}
	// C-10 removing a row (the row's fields are left out of the post)
	v := designForm()
	for _, f := range []string{"acc", "cat", "note", "val"} {
		v.Del("exp.3." + f)
	}
	if got := live(preview(t, v), "tracked"); got != "₹52,700" {
		t.Errorf("C-10 tracked %q", got)
	}
	// C-12 withdrawal FD → savings ₹1,50,000 adds to spent
	v = designForm()
	v.Set("wd.0.from", "ppf")
	v.Set("wd.0.to", "hdfc")
	v.Set("wd.0.val", "1,50,000")
	if got := live(preview(t, v), "spent"); got != "₹2,55,059" {
		t.Errorf("C-12 spent %q", got)
	}
	_ = base
}

func TestLivePanelNegativeAndInvalid(t *testing.T) { // C-13, C-15
	v := designForm()
	v.Set("acc.hdfc", "6,00,000")
	d := preview(t, v)
	w := d.Find(`[data-testid="live-warning"]`)
	if !w.HasClass("bad") || !strings.Contains(w.Text(), "unrecorded withdrawal or income?") || w.Find(`a[href="#s5"]`).Length() != 1 {
		t.Errorf("warning %q", w.Text())
	}
	if !strings.HasPrefix(live(d, "spent"), "−₹") {
		t.Errorf("spent %q", live(d, "spent"))
	}

	// letters or a negative are ignored by the panel (the field keeps its last value)
	for _, bad := range []string{"abc", "-5000"} {
		v = designForm()
		v.Set("acc.hdfc", bad)
		d = preview(t, v)
		if live(d, "spent") != "₹1,05,059" || !strings.Contains(d.Find(`[data-testid="live-notice"]`).Text(), "1 field(s)") {
			t.Errorf("%q: spent %q, notice %q", bad, live(d, "spent"), d.Find(`[data-testid="live-notice"]`).Text())
		}
	}
	e := newEnv(t, true)
	v = designForm()
	v.Set("acc.hdfc", "abc")
	if got := e.do("POST", "/checkins", v, signedIn(e, "shubham")).StatusCode; got != 422 {
		t.Errorf("save with an invalid amount: %d", got)
	}
}

func TestLivePanelFX(t *testing.T) { // C-19
	post := func(rate string) *goquery.Document {
		return preview(t, url.Values{"profile": {"spouse"}, "acc.usb": {"1000"}, "fx.USD": {rate}})
	}
	a, b := live(post("83.5"), "assets"), live(post("90"), "assets")
	if a == b {
		t.Errorf("rate does not change totals: %s %s", a, b)
	}
	// 1000 USD at 83.5 is ₹83,500; the rest of Spouse's assets are ₹2,48,000
	if a != "₹3,31,000" {
		t.Errorf("assets at 83.5 = %q", a)
	}
}

func TestCheckinSaveRefuseDelete(t *testing.T) { // C-20, C-21, C-23
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	res := e.do("POST", "/checkins", designForm(), c)
	if res.StatusCode != 303 || loc(res) != "/transactions?saved=1" {
		t.Fatalf("save: %d %q", res.StatusCode, loc(res))
	}
	if !strings.Contains(page(e, "/transactions?saved=1", c).Find(`[data-testid="flash"]`).Text(), "Check-in saved") {
		t.Error("no flash on Transactions")
	}
	res = e.do("GET", "/checkins/new?profile=self&date=2026-11-20", nil, c)
	if res.StatusCode != 409 || doc(t, res).Find(`a[href="/checkins/ci-self-nov"]`).Length() < 1 {
		t.Errorf("second check-in in a month: %d", res.StatusCode)
	}
	d := page(e, "/checkins/ci-self-nov", c)
	f := d.Find(`details form[action="/checkins/ci-self-nov/delete"]`)
	if f.Length() != 1 || !strings.Contains(d.Find("details").Text(), "expenses and withdrawals") {
		t.Error("delete needs a confirmation block on the edit page")
	}
	if res = e.do("POST", "/checkins/ci-self-nov/delete", url.Values{}, c); res.StatusCode != 303 {
		t.Errorf("delete: %d", res.StatusCode)
	}
	if d := page(e, "/checkins/new?profile=self", c); d.Find(`a[href="/accounts"]`).Length() < 1 {
		t.Error("Cancel link missing")
	}
}

func TestCheckinRowPartials(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for kind, fields := range map[string][]string{"expense": {"acc", "cat", "note", "val"}, "withdrawal": {"from", "to", "note", "val"}, "income": {"name", "val"}} {
		res := e.do("GET", "/checkins/rows/"+kind+"?profile=self&k=77", nil, c)
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d", kind, res.StatusCode)
		}
		d := doc(t, res)
		prefix := map[string]string{"expense": "exp", "withdrawal": "wd", "income": "inc"}[kind]
		for _, f := range fields {
			if d.Find(`[name="`+prefix+`.77.`+f+`"]`).Length() != 1 {
				t.Errorf("%s: missing field %s", kind, f)
			}
		}
		if d.Find(`[data-testid="remove-row"]`).Length() != 1 {
			t.Errorf("%s: no remove button", kind)
		}
	}
	d := page(e, "/checkins/ci-self-nov", c)
	add := d.Find(`#addx`)
	if add.AttrOr("hx-get", "") != "/checkins/rows/expense?profile=self" || add.AttrOr("hx-target", "") != "#exp-rows" || add.AttrOr("hx-swap", "") != "beforeend" {
		t.Errorf("add expense button: %v", add.Nodes[0].Attr)
	}
}

var _ = http.StatusOK

func TestSaveErrorKeepsValues(t *testing.T) { // X-14
	e := newEnv(t, true)
	c := signedIn(e, "shubham")

	// 422: an invalid amount comes back on the form, with everything else the user typed
	v := designForm()
	v.Set("acc.hdfc", "abc")
	v.Set("exp.0.note", "Rent for Nov")
	v.Set("inc.55.name", "Bonus")
	v.Set("inc.55.val", "5000")
	v.Set("fx.USD", "")
	res := e.do("POST", "/checkins", v, c)
	if res.StatusCode != 422 {
		t.Fatalf("status %d", res.StatusCode)
	}
	d := doc(t, res)
	if got := d.Find(`#checkin [data-testid="error"]`).Text(); !strings.Contains(got, "not valid numbers") {
		t.Errorf("error %q", got)
	}
	for name, want := range map[string]string{"acc.hdfc": "abc", "acc.icici": "32,400", "exp.0.note": "Rent for Nov", "exp.3.val": "6800",
		"inc.55.name": "Bonus", "inc.55.val": "5000", "con.home.0.val": "42100"} {
		if got := d.Find(`[name="`+name+`"]`).AttrOr("value", "<missing>"); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if d.Find(`#live`).Length() != 1 || live(d, "spent") != "₹1,10,059" { // +₹5,000 for the Bonus line
		t.Errorf("Live panel missing or wrong after the error: %q", live(d, "spent"))
	}

	// 409: a second check-in for the same month is refused, values kept, link to the existing one
	n := url.Values{"profile": {"self"}, "date": {"2026-11-20"}, "acc.hdfc": {"9,99,999"}}
	res = e.do("POST", "/checkins", n, c)
	if res.StatusCode != 409 {
		t.Fatalf("status %d", res.StatusCode)
	}
	d = doc(t, res)
	if d.Find(`#checkin [data-testid="error"] a[href="/checkins/ci-self-nov"]`).Length() != 1 {
		t.Error("409 error lacks the link to the existing check-in")
	}
	if got := d.Find(`[name="acc.hdfc"]`).AttrOr("value", ""); got != "9,99,999" {
		t.Errorf("value not kept: %q", got)
	}
}

func TestWithdrawalReceivedAmount(t *testing.T) { // a second amount, only for accounts in different currencies
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/checkins/rows/withdrawal?profile=spouse&k=5", c)
	recv := d.Find(`input[name="wd.5.to_val"]`)
	if recv.Length() != 1 || recv.AttrOr("aria-label", "") != "Amount received" || recv.AttrOr("pattern", "") == "" {
		t.Fatal("no labelled 'Amount received' input")
	}
	if _, hidden := recv.Attr("hidden"); !hidden {
		t.Error("the received amount shows only when the currencies differ")
	}
	if d.Find(`input[name="wd.5.val"]`).Length() != 1 {
		t.Error("the amount sent stays")
	}
	// the options carry their currency so the page can decide without asking the server
	if got := d.Find(`select[name="wd.5.to"] option[value="usb"]`).AttrOr("data-cur", ""); got != "USD" {
		t.Errorf("US Brokerage currency %q", got)
	}
	if got := d.Find(`select[name="wd.5.from"] option[value="ppfas"]`).AttrOr("data-cur", ""); got != "INR" {
		t.Errorf("PPFAS currency %q", got)
	}
	// an invalid received amount is flagged by the panel, not summed
	v := designForm()
	v.Set("wd.0.from", "ppf")
	v.Set("wd.0.to", "hdfc")
	v.Set("wd.0.val", "1000")
	v.Set("wd.0.to_val", "abc")
	got := preview(t, v)
	if !strings.Contains(got.Find(`[data-testid="live-notice"]`).Text(), "1 field(s)") || live(got, "spent") != "₹1,06,059" {
		t.Errorf("notice %q spent %q", got.Find(`[data-testid="live-notice"]`).Text(), live(got, "spent"))
	}
}
