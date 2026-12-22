package handlers

import (
	"github.com/schadokar/munshiji/internal/usecase/commitment"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// febForm is check-in 2's inputs as the browser posts them.
func (e *env) febForm() url.Values {
	f := url.Values{"profile": {string(e.sir.ID)}, "date": {"2027-02-28"}}
	for name, v := range map[string]string{"HDFC Salary": "2,90,000", "ICICI Card": "25,000", "FD1": "1,00,000", "Zerodha Coin": "0",
		"PPFAS Flexi Cap": "61,000", "Home loan": "29,95,000", "Lent to Ramesh": "0"} {
		f.Set("acc."+string(e.acc[name]), v)
	}
	f.Set("con."+string(e.acc["PPFAS Flexi Cap"])+".0.val", "10,000")
	f.Set("con."+string(e.acc["Home loan"])+".0.val", "30,000")
	f.Set("inc.0.name", "Salary")
	f.Set("inc.0.val", "1,50,000")
	f.Set("exp.0.acc", string(e.acc["HDFC Salary"]))
	f.Set("exp.0.cat", "Groceries")
	f.Set("exp.0.val", "12,000")
	f.Set("exp.1.acc", string(e.acc["ICICI Card"]))
	f.Set("exp.1.cat", "Dining out")
	f.Set("exp.1.val", "5,000")
	return f
}

func live(d *goquery.Document, id string) string { return text(d, `[data-testid=`+id+`]`) }

// T-13.4: the Live panel returned by the preview post.
func TestCheckin_T13_04_LivePreview(t *testing.T) {
	e := newSeeded(t)
	resp, body := e.post("/checkins/preview", e.febForm())
	if resp.StatusCode != 200 {
		t.Fatalf("preview = %d\n%s", resp.StatusCode, body)
	}
	d := doc(t, body)
	want := map[string]string{"live-spent": "₹50,000", "live-untracked": "₹8,000 · 32%", "live-tracked": "₹17,000", "live-interest": "₹25,000",
		"live-invested": "₹10,000 · 7%", "live-principal": "₹5,000 · 3%", "live-tocash": "₹85,000 · 57%", "live-income": "₹1,50,000"}
	for id, v := range want {
		if got := live(d, id); got != v {
			t.Errorf("%s = %q, want %q", id, got, v)
		}
	}
	if !strings.Contains(live(d, "live-identity"), "✓") || !strings.Contains(live(d, "live-warning"), "Numbers add up") {
		t.Errorf("identity/warning: %q / %q", live(d, "live-identity"), live(d, "live-warning"))
	}
	if !strings.Contains(live(d, "live-nwchange"), "₹") || live(d, "live-networth") != "−₹25,69,000" {
		t.Errorf("net worth = %q change %q", live(d, "live-networth"), live(d, "live-nwchange"))
	}
	if !strings.Contains(body, `hx-swap-oob`) { // section totals ride along
		t.Error("no out-of-band section totals")
	}

	// removing the dining row leaves it out: untracked grows by 5,000
	f := e.febForm()
	f.Set("remove", "exp.1")
	_, body = e.post("/checkins/preview", f)
	if got := live(doc(t, body), "live-untracked"); !strings.HasPrefix(got, "₹13,000") {
		t.Errorf("without the dining row untracked = %q", got)
	}
	// negative spending shows the warning
	f = e.febForm()
	f.Set("acc."+string(e.acc["HDFC Salary"]), "5,40,000")
	_, body = e.post("/checkins/preview", f)
	if w := live(doc(t, body), "live-warning"); !strings.Contains(w, "negative") {
		t.Errorf("warning = %q", w)
	}
	// a field that is not a number is read as 0 and said so; an unknown category is a notice, not a crash
	f = e.febForm()
	f.Set("exp.0.val", "twelve")
	f.Set("inc.0.name", "Salry")
	resp, body = e.post("/checkins/preview", f)
	notices := doc(t, body).Find(`[data-testid=live-notice]`).Text()
	if resp.StatusCode != 200 || !strings.Contains(notices, "Salry") {
		t.Errorf("notices = %d %q", resp.StatusCode, notices)
	}
	if resp, _ := e.post("/checkins/preview", url.Values{"profile": {"nope"}}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown profile = %d", resp.StatusCode)
	}
}

func TestCheckin_T13_03_FormPages(t *testing.T) {
	e := newSeeded(t)
	// February exists: a second one is refused with a link to edit it
	resp, body := e.get("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-02-10")
	d := doc(t, body)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(text(d, `[data-testid=exists]`), "already has a check-in for Feb 2027") {
		t.Fatalf("existing month = %d", resp.StatusCode)
	}
	if href, _ := d.Find(`[data-testid=exists] a`).Attr("href"); href != "/checkins/"+string(e.feb.ID) {
		t.Errorf("edit link = %q", href)
	}
	// Household scope asks which profile
	d, _ = e.page("/checkins/new")
	if d.Find(`[data-testid=pick-profile] .pickdesk a`).Length() != 2 {
		t.Errorf("profile picker = %d links", d.Find(`[data-testid=pick-profile] .pickdesk a`).Length())
	}
	// phone rows show each profile's latest check-in (Feb), not the first one (Jan baseline)
	if got := d.Find(`.pickrow[href$="` + string(e.sir.ID) + `"] small`).Text(); !strings.Contains(got, "Feb") {
		t.Errorf("picker row last check-in = %q, want the Feb check-in", got)
	}

	// a new check-in in March is prefilled from February (D-043); an account added since is new
	wallet, err := e.deps.Ledger.CreateAccount(t.Context(), ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Wallet", Kind: "cash_in_hand"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Commitments.Create(t.Context(), commitment.Input{ProfileID: e.sir.ID, Name: "Home EMI", Amount: rupees(30000), AccountID: e.acc["Home loan"], DueDay: 5,
		Payment: "fixed", Frequency: "monthly", Type: "debt", Active: true}); err != nil {
		t.Fatal(err)
	}
	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	input := func(id models.ID) string { return d.Find(`input[name="acc.`+string(id)+`"]`).AttrOr("value", "?") }
	if input(e.acc["HDFC Salary"]) != "2,90,000" || input(e.acc["Home loan"]) != "29,95,000" || input(wallet.ID) != "0" {
		t.Errorf("prefill: hdfc %q loan %q wallet %q", input(e.acc["HDFC Salary"]), input(e.acc["Home loan"]), input(wallet.ID))
	}
	rowOf := func(name string) *goquery.Selection {
		return d.Find(`.row`).FilterFunction(func(_ int, s *goquery.Selection) bool { return s.Find(".name b").First().Text() == name })
	}
	if !strings.Contains(rowOf("Wallet").Find(".prev").Text(), "new") || strings.Contains(rowOf("HDFC Salary").Find(".prev").Text(), "new") {
		t.Error("new badge wrong")
	}
	if !rowOf("PPFAS Flexi Cap").HasClass("child") { // UT-4.2: indented under its brokerage
		t.Error("the fund is not indented under the brokerage")
	}
	// sections in order; the Money lent row sits in Assets; the card under Liabilities; no FX section
	order := d.Find(".sec h2").Map(func(_ int, s *goquery.Selection) string { return s.Text() })
	if strings.Join(order, ",") != "Assets,Liabilities,Income,Contributions,Expenses" {
		t.Errorf("sections = %v", order)
	}
	if !strings.Contains(d.Find("#s1").Text(), "Lent to Ramesh") || !strings.Contains(d.Find("#s2").Text(), "ICICI Card") {
		t.Error("Money lent or the card is in the wrong section")
	}
	if got := d.Find(`input[name="con.`+string(e.acc["Home loan"])+`.0.val"]`).AttrOr("value", "?"); got != "30,000" {
		t.Errorf("EMI prefill = %q", got)
	}
	if d.Find(`input[name=date]`).AttrOr("value", "") != "2027-03-31" || d.Find("#live").Length() != 1 {
		t.Error("date or live panel missing")
	}
	if !strings.Contains(d.Find(`input[hx-post]`).First().AttrOr("hx-trigger", ""), "delay:300ms") {
		t.Error("inputs do not refresh the panel after 300 ms")
	}

	// editing February: saved values, the edit pill, delete, and the panel at 50,000 / 8,000
	d, _ = e.page("/checkins/" + string(e.feb.ID))
	if !strings.Contains(text(d, ".pill"), "Editing the check-in of 28 Feb 2027") || d.Find(`details.delete`).Length() != 1 {
		t.Errorf("edit page: %q", text(d, ".pill"))
	}
	if live(d, "live-spent") != "₹50,000" || live(d, "live-untracked") != "₹8,000 · 32%" {
		t.Errorf("edit panel: spent %q untracked %q", live(d, "live-spent"), live(d, "live-untracked"))
	}
	if d.Find(`input[name="inc.0.name"]`).AttrOr("value", "") != "Salary" || d.Find(`input[name="exp.0.val"]`).AttrOr("value", "") != "12,000" {
		t.Error("saved income or expense not shown")
	}
	// the row endpoints return empty rows to append
	for _, kind := range []string{"expense", "withdrawal", "income"} {
		resp, body := e.get("/checkins/rows/" + kind + "?profile=" + string(e.sir.ID) + "&k=99")
		if resp.StatusCode != 200 || !strings.Contains(body, `.99.`) {
			t.Errorf("rows/%s = %d", kind, resp.StatusCode)
		}
	}
	if resp, _ := e.get("/checkins/rows/nonsense?profile=" + string(e.sir.ID)); resp.StatusCode != 404 {
		t.Errorf("unknown row kind = %d", resp.StatusCode)
	}
}

func TestCheckin_SaveEditDelete(t *testing.T) {
	e := newSeeded(t)
	ctx := t.Context()
	// March: new check-in saved, then listed on Transactions
	f := e.febForm()
	f.Set("date", "2027-03-31")
	f.Set("acc."+string(e.acc["HDFC Salary"]), "3,50,000")
	resp, _ := e.post("/checkins", f)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/transactions?saved=1" {
		t.Fatalf("save = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	list, _ := e.deps.Checkins.List(ctx, e.sirScope(), "2027-03-01", "2027-03-31")
	if len(list) != 1 || len(list[0].Transactions) != 2 || list[0].Income[0].Amount != rupees(150000) {
		t.Fatalf("saved = %+v", list)
	}
	d, _ := e.page("/transactions?saved=1")
	if d.Find(`[data-testid=tx-block]`).Length() != 3 {
		t.Errorf("blocks after saving = %d", d.Find(`[data-testid=tx-block]`).Length())
	}

	// the same month again: 409 with a link to the existing one, typed values kept
	resp, body := e.post("/checkins", f)
	d = doc(t, body)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(text(d, `[data-testid=error]`), "already have a check-in for Mar 2027") {
		t.Fatalf("duplicate = %d %q", resp.StatusCode, text(d, `[data-testid=error]`))
	}
	if href, _ := d.Find(`[data-testid=error] a`).Attr("href"); href != "/checkins/"+string(list[0].ID) {
		t.Errorf("link = %q", href)
	}
	if d.Find(`input[name="acc.`+string(e.acc["HDFC Salary"])+`"]`).AttrOr("value", "") != "3,50,000" {
		t.Error("typed value lost on the error page")
	}

	// edit February: the HDFC balance changes, so spending changes and March's too
	edit := e.febForm()
	edit.Set("edit", string(e.feb.ID))
	edit.Set("acc."+string(e.acc["HDFC Salary"]), "3,00,000")
	if resp, _ := e.post("/checkins", edit); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit = %d", resp.StatusCode)
	}
	v, _ := e.deps.Checkins.Get(ctx, e.feb.ID)
	if v.Figures.Spending.Minor != rupees(40000) {
		t.Errorf("february spending after the edit = %v", v.Figures.Spending)
	}

	// refusals re-render the form: bad number (422), unknown income category (422), missing balance (422)
	bad := e.febForm()
	bad.Set("date", "2027-04-30")
	bad.Set("acc."+string(e.acc["FD1"]), "lots")
	resp, body = e.post("/checkins", bad)
	if resp.StatusCode != 422 || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "not valid numbers") ||
		doc(t, body).Find(`input[name="acc.`+string(e.acc["FD1"])+`"]`).AttrOr("value", "") != "lots" {
		t.Errorf("bad number = %d", resp.StatusCode)
	}
	bad = e.febForm()
	bad.Set("date", "2027-04-30")
	bad.Set("inc.0.name", "Lottery")
	if resp, body = e.post("/checkins", bad); resp.StatusCode != 422 || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "Lottery") {
		t.Errorf("unknown income category = %d", resp.StatusCode)
	}
	bad = e.febForm()
	bad.Set("date", "2027-04-30")
	bad.Del("acc." + string(e.acc["HDFC Salary"]))
	if resp, body = e.post("/checkins", bad); resp.StatusCode != 422 || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "HDFC Salary") {
		t.Errorf("missing balance = %d %q", resp.StatusCode, text(doc(t, body), `[data-testid=error]`))
	}
	if resp, _ := e.post("/checkins", url.Values{"profile": {"nope"}}); resp.StatusCode != 404 {
		t.Errorf("unknown profile = %d", resp.StatusCode)
	}

	// delete
	if resp, _ := e.post("/checkins/"+string(list[0].ID)+"/delete", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete = %d", resp.StatusCode)
	}
	if resp, _ := e.get("/checkins/" + string(list[0].ID)); resp.StatusCode != 404 {
		t.Errorf("deleted check-in = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/checkins/"+string(list[0].ID)+"/delete", nil); resp.StatusCode != 404 {
		t.Errorf("delete twice = %d", resp.StatusCode)
	}
}

func TestCheckin_ForeignCurrencyNeedsARate(t *testing.T) {
	e := newSeeded(t)
	us, err := e.deps.Ledger.CreateAccount(t.Context(), ledger.CreateAccountInput{ProfileID: e.priya.ID, Name: "US Brokerage", Kind: "brokerage", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/checkins/new?profile=" + string(e.priya.ID) + "&date=2027-03-31")
	if d.Find(`input[name="fx.USD"]`).Length() != 1 || d.Find("#s6").Length() != 1 { // UT-4.1
		t.Fatal("no FX section for a USD account")
	}
	f := url.Values{"profile": {string(e.priya.ID)}, "date": {"2027-03-31"},
		"acc." + string(e.acc["SBI Savings"]): {"1,00,000"}, "acc." + string(us.ID): {"1,000"}, "fx.USD": {"84"}}
	resp, _ := e.post("/checkins", f)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save with a rate = %d", resp.StatusCode)
	}
	v, _ := e.deps.Checkins.List(t.Context(), mustScope(e.priya.ID), "", "")
	if len(v) != 1 || v[0].FXRates[0].RateMicros != 84_000_000 {
		t.Fatalf("saved rate = %+v", v)
	}
	// the Accounts page converts with that check-in's rate: USD 1,000 = 84,000
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ = e.page("/accounts")
	if !strings.Contains(d.Find(`[data-testid=acct-row]`).Text(), "₹84,000") {
		t.Errorf("accounts = %q", d.Find(`[data-testid=acct-row]`).Text())
	}
}

func mustScope(id models.ID) models.Scope { s, _ := models.NewScope(id); return s }

// A withdrawal between accounts in different currencies has its own "amount received" field.
func TestWithdrawal_DifferentCurrencies(t *testing.T) {
	e := newSeeded(t)
	ctx := t.Context()
	us := e.addAccount("US Brokerage", "brokerage", e.priya.ID, "", "USD")
	stock := e.addAccount("US Stock", "stock", e.priya.ID, "US Brokerage", "USD")
	sbi := string(e.acc["SBI Savings"])

	// the row's selects carry each account's currency, and a brokerage can receive a withdrawal
	_, body := e.get("/checkins/rows/withdrawal?profile=" + string(e.priya.ID) + "&k=7")
	d := doc(t, body)
	if got := d.Find(`select[name="wd.7.from"] option[value="`+string(stock)+`"]`).AttrOr("data-cur", ""); got != "USD" {
		t.Errorf("US Stock currency = %q", got)
	}
	if got := d.Find(`select[name="wd.7.to"] option[value="`+string(us)+`"]`).AttrOr("data-cur", ""); got != "USD" {
		t.Errorf("brokerage not offered as a destination (currency %q)", got)
	}
	if d.Find(`input[name="wd.7.to_val"]`).Length() != 1 {
		t.Error("no amount received field")
	}

	form := func(toVal string) url.Values {
		f := url.Values{"profile": {string(e.priya.ID)}, "date": {"2027-03-31"}, "fx.USD": {"84"},
			"acc." + sbi: {"1,00,000"}, "acc." + string(us): {"100"}, "acc." + string(stock): {"1,000"},
			"wd.0.from": {string(stock)}, "wd.0.to": {sbi}, "wd.0.val": {"500"}}
		if toVal != "" {
			f.Set("wd.0.to_val", toVal)
		}
		return f
	}
	// without the amount received: refused, with a message that names both currencies
	_, body = e.post("/checkins/preview", form(""))
	if n := doc(t, body).Find(`[data-testid=live-notice]`).Text(); !strings.Contains(n, "amount received") {
		t.Errorf("preview notice = %q", n)
	}
	resp, body := e.post("/checkins", form(""))
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(text(doc(t, body), `[data-testid=error]`), "amount received") {
		t.Errorf("save without it = %d", resp.StatusCode)
	}
	// with it: USD 500.00 leaves the stock and Rs 41,500 arrives. The first check-in is the baseline
	// and counts no transactions, so a February one comes first.
	feb := form("")
	feb.Set("date", "2027-02-28")
	for _, k := range []string{"wd.0.from", "wd.0.to", "wd.0.val"} {
		feb.Del(k)
	}
	if resp, _ = e.post("/checkins", feb); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("baseline save = %d", resp.StatusCode)
	}
	resp, _ = e.post("/checkins", form("41,500"))
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	v, _ := e.deps.Checkins.List(ctx, mustScope(e.priya.ID), "", "")
	if len(v) != 2 || len(v[1].Transactions) != 1 {
		t.Fatalf("saved = %+v", v)
	}
	v = v[1:]
	if tx := v[0].Transactions[0]; tx.FromAmount != rupees(500) || tx.ToAmount != rupees(41500) {
		t.Errorf("withdrawal = %+v", tx)
	}
	// the edit page shows both amounts; same-currency withdrawals show only one
	d, _ = e.page("/checkins/" + string(v[0].ID))
	if d.Find(`input[name="wd.0.val"]`).AttrOr("value", "") != "500" || d.Find(`input[name="wd.0.to_val"]`).AttrOr("value", "") != "41,500" {
		t.Errorf("edit form: %q / %q", d.Find(`input[name="wd.0.val"]`).AttrOr("value", ""), d.Find(`input[name="wd.0.to_val"]`).AttrOr("value", ""))
	}
	// a received amount typed for a same-currency pair is ignored: both sides are equal
	f := e.febForm()
	f.Set("date", "2027-03-31")
	f.Set("wd.0.from", string(e.acc["FD1"]))
	f.Set("wd.0.to", string(e.acc["HDFC Salary"]))
	f.Set("wd.0.val", "1,000")
	f.Set("wd.0.to_val", "999")
	if resp, _ := e.post("/checkins", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("same-currency withdrawal = %d", resp.StatusCode)
	}
	list, _ := e.deps.Checkins.List(ctx, e.sirScope(), "2027-03-01", "2027-03-31")
	for _, tx := range list[0].Transactions {
		if tx.ToAccountID != "" && (tx.FromAmount != rupees(1000) || tx.ToAmount != rupees(1000)) {
			t.Errorf("same-currency withdrawal = %+v", tx)
		}
	}
	// an invalid received amount is counted like any other bad number
	f.Set("wd.0.to_val", "abc")
	_, body = e.post("/checkins/preview", f)
	if !strings.Contains(doc(t, body).Find(`[data-testid=live-notice]`).Text(), "not valid numbers") {
		t.Error("an invalid received amount was not flagged")
	}
}

// T-46.6: empty and zero entries are not saved; an edit shows each stored entry with its date; "+ add entry"
// returns an empty entry dated the check-in date.
func TestCheckin_T46_06_DatedEntries(t *testing.T) {
	e := newSeeded(t)
	ppfas := string(e.acc["PPFAS Flexi Cap"])
	f := e.febForm()
	f.Set("con."+ppfas+".0.val", "5,000")
	f.Set("con."+ppfas+".0.on", "2027-02-10")
	f.Set("con."+ppfas+".1.val", "20,000")
	f.Set("con."+ppfas+".1.on", "2027-02-22")
	f.Set("con."+ppfas+".2.val", "") // empty: dropped
	f.Set("con."+ppfas+".2.on", "2027-02-23")
	f.Set("con."+ppfas+".3.val", "0") // zero: dropped
	f.Set("edit", string(e.feb.ID))
	if resp, body := e.post("/checkins", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d %s", resp.StatusCode, text(doc(t, body), `[data-testid=error]`))
	}
	v, _ := e.deps.Checkins.Get(t.Context(), e.feb.ID)
	var got []string
	for _, c := range v.Contributions {
		if string(c.AccountID) == ppfas {
			got = append(got, c.PaidOn+" "+models.FormatINR(c.Amount))
		}
	}
	if strings.Join(got, "|") != "2027-02-10 ₹5,000|2027-02-22 ₹20,000" {
		t.Errorf("stored entries = %v", got)
	}

	d, _ := e.page("/checkins/" + string(e.feb.ID))
	val := func(name string) string { return d.Find(`input[name="con.`+ppfas+name+`"]`).AttrOr("value", "?") }
	if val(".0.val") != "5,000" || val(".0.on") != "2027-02-10" || val(".1.val") != "20,000" || val(".1.on") != "2027-02-22" || val(".2.val") != "?" {
		t.Errorf("edit form entries: %q %q %q %q", val(".0.val"), val(".0.on"), val(".1.val"), val(".1.on"))
	}
	if got := text(d, `[data-testid="con-`+ppfas+`"] [data-sub]`); got != "₹25,000" {
		t.Errorf("subtotal = %q", got)
	}

	// every entry has a remove control; posting without the removed entry leaves it out
	if n := d.Find(`[data-testid="con-` + ppfas + `"] .conentry [data-remove]`).Length(); n != 2 {
		t.Errorf("remove controls on entries = %d", n)
	}
	sumC := func(remove string) string {
		f := e.febForm()
		f.Set("con."+ppfas+".0.val", "5,000")
		f.Set("con."+ppfas+".1.val", "20,000")
		f.Set("remove", remove)
		_, body := e.post("/checkins/preview", f)
		return text(doc(t, body), "#sumC")
	}
	if with, without := sumC(""), sumC("con."+ppfas+".1"); with == without {
		t.Errorf("contributions %q unchanged by removing an entry", with)
	}
	_, body := e.get("/checkins/rows/contribution?profile=" + string(e.sir.ID) + "&acc=" + ppfas + "&date=2027-03-31&k=7")
	if !strings.Contains(body, `data-remove`) || !strings.Contains(body, `"remove":"con.`+ppfas+`.7"`) {
		t.Errorf("new entry has no remove control = %s", body)
	}

	// a new entry row, and an account with no entry shows one empty dated entry
	_, body = e.get("/checkins/rows/contribution?profile=" + string(e.sir.ID) + "&acc=" + ppfas + "&date=2027-03-31&k=7")
	if !strings.Contains(body, `name="con.`+ppfas+`.7.on" value="2027-03-31"`) || !strings.Contains(body, `name="con.`+ppfas+`.7.val"`) {
		t.Errorf("new entry = %s", body)
	}
	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if got := d.Find(`input[name="con.`+ppfas+`.0.on"]`).AttrOr("value", "?"); got != "2027-03-31" {
		t.Errorf("empty entry date = %q", got)
	}
	// a lone empty entry has no visible ×; an entry with an amount does
	if d.Find(`[data-testid="con-`+ppfas+`"] .conentry[data-lone]`).Length() != 1 {
		t.Error("lone empty entry should be data-lone")
	}
	d, _ = e.page("/checkins/" + string(e.feb.ID))
	if d.Find(`[data-testid="con-`+ppfas+`"] .conentry[data-lone]`).Length() != 0 {
		t.Error("entries with amounts must not be data-lone")
	}
}
