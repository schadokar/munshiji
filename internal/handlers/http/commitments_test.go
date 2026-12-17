package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/schadokar/munshiji/internal/models"
)

func commitForm(e *env, name, typ, amount, account string, more url.Values) url.Values {
	f := url.Values{"owner": {string(e.sir.ID)}, "name": {name}, "type": {typ}, "amount": {amount}, "account": {account},
		"due_day": {"5"}, "payment": {"fixed"}, "frequency": {"monthly"}, "active": {"1"}}
	for k, v := range more {
		f[k] = v
	}
	return f
}

func TestCommitments_T32_01_to_04_Page(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	link := d.Find(`nav a[href="/commitments"]`)
	if got := strings.TrimSpace(link.Text()); got != "Commitments" {
		t.Errorf("menu label = %q", got)
	}
	if strings.Contains(d.Find("nav").Text(), "Monthly") {
		t.Error("nav still says Monthly")
	}
	d, _ = e.page("/commitments")
	if got := strings.TrimSpace(d.Find("h1").Text()); got != "Commitments" {
		t.Errorf("heading = %q", got)
	}
	if d.Find(`[data-testid=commitments-empty]`).Length() != 1 {
		t.Error("empty page")
	}
	save := func(f url.Values) (*http.Response, string) { return e.post("/commitments", f) }
	if resp, body := save(commitForm(e, "PPFAS SIP", "sip", "5,000", string(e.acc["PPFAS Flexi Cap"]), url.Values{"autopay": {"1"}})); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save sip = %d %s", resp.StatusCode, body)
	}
	save(commitForm(e, "Netflix", "subscription", "800", "", nil))
	save(commitForm(e, "Electricity", "bills", "1,200", "", nil))

	d, _ = e.page("/commitments")
	if n := d.Find(`[data-testid=commitment-row]`).Length(); n != 3 {
		t.Fatalf("rows = %d", n)
	}
	// filter by type
	d, _ = e.page("/commitments?type=sip")
	if rows := d.Find(`[data-testid=commitment-row]`); rows.Length() != 1 || !strings.Contains(rows.Text(), "PPFAS SIP") || !strings.Contains(rows.Text(), "₹5,000") || !strings.Contains(rows.Text(), "autopay") {
		t.Errorf("sip filter = %q", rows.Text())
	}

	// the drawer comes back with the saved values; an edit and a delete work
	id, _ := d.Find(`[data-testid=commitment-row]`).Attr("data-id")
	d, _ = e.page("/commitments/drawer?id=" + id)
	if d.Find(`input[name=name]`).AttrOr("value", "") != "PPFAS SIP" || d.Find(`input[name=amount]`).AttrOr("value", "") != "5,000" {
		t.Error("drawer values")
	}
	f := commitForm(e, "PPFAS SIP", "sip", "6,000", string(e.acc["PPFAS Flexi Cap"]), url.Values{"id": {id}})
	if resp, _ := save(f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit = %d", resp.StatusCode)
	}
	if d, _ = e.page("/commitments?type=sip"); !strings.Contains(d.Text(), "₹6,000") {
		t.Error("edit not shown")
	}

	// T-32.2: a SIP on a cash account, an amount of 0 and a bad due day are refused with the form back
	for name, f := range map[string]url.Values{
		"sip on cash": commitForm(e, "x", "sip", "100", string(e.acc["HDFC Salary"]), nil),
		"amount 0":    commitForm(e, "x", "sip", "0", string(e.acc["PPFAS Flexi Cap"]), nil),
		"due day 32":  commitForm(e, "x", "sip", "100", string(e.acc["PPFAS Flexi Cap"]), url.Values{"due_day": {"32"}}),
		"yearly":      commitForm(e, "x", "sip", "100", string(e.acc["PPFAS Flexi Cap"]), url.Values{"frequency": {"yearly"}}),
		"one-time":    commitForm(e, "x", "sip", "100", string(e.acc["PPFAS Flexi Cap"]), url.Values{"payment": {"one-time"}}),
	} {
		resp, body := save(f)
		if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, `class="err"`) || !strings.Contains(body, `value="x"`) {
			t.Errorf("%s = %d", name, resp.StatusCode)
		}
	}

	if resp, _ := e.post("/commitments/"+id+"/delete", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete = %d", resp.StatusCode)
	}
	if d, _ = e.page("/commitments"); d.Find(`[data-testid=commitment-row]`).Length() != 2 {
		t.Error("delete did not remove the row")
	}
}

// T-32.5 to T-32.11: the check-in prefill comes from commitments, not from the last check-in.
func TestCommitments_T32_05_to_11_Prefill(t *testing.T) {
	e := newSeeded(t)
	ppfas, loan, fd := string(e.acc["PPFAS Flexi Cap"]), string(e.acc["Home loan"]), string(e.acc["FD1"])
	// T-32.9 first: no commitments, so Feb's 10,000 and 30,000 are not copied
	con := func(d *goquery.Document, id string) string {
		return d.Find(`input[name="con.`+id+`.0.val"]`).AttrOr("value", "?")
	}
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if con(d, ppfas) != "" || con(d, loan) != "" {
		t.Errorf("last month leaked: ppfas %q loan %q", con(d, ppfas), con(d, loan))
	}

	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "5,000", ppfas, nil))
	e.post("/commitments", commitForm(e, "Home EMI", "debt", "8,000", loan, nil))
	e.post("/commitments", commitForm(e, "Netflix", "subscription", "800", string(e.acc["HDFC Salary"]), nil))
	e.post("/commitments", commitForm(e, "Electricity", "bills", "1,200", string(e.acc["HDFC Salary"]), nil))
	e.post("/commitments", commitForm(e, "Yearly FD", "sip", "12,000", fd, url.Values{"frequency": {"yearly"}, "due_month": {"6"}}))
	e.post("/commitments", commitForm(e, "Switched off", "sip", "9,000", fd, url.Values{"active": nil}))

	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if con(d, ppfas) != "5,000" || con(d, loan) != "8,000" || con(d, fd) != "" {
		t.Errorf("March: ppfas %q loan %q fd %q", con(d, ppfas), con(d, loan), con(d, fd))
	}
	if d.Find(`input[name="con.`+string(e.acc["HDFC Salary"])+`.0.val"]`).Length() != 0 {
		t.Error("a subscription or bill became a contribution row")
	}
	if got := text(d, "#sumC"); got != "₹13,000" {
		t.Errorf("section sum = %q", got)
	}
	if !d.Find("#s4").HasClass("closed") {
		t.Error("Contributions is open on a new check-in")
	}
	if d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-06-30"); con(d, fd) != "12,000" {
		t.Errorf("June fd = %q", con(d, fd))
	}

	// T-32.10: February keeps what it saved, and its section is collapsed too
	d, _ = e.page("/checkins/" + string(e.feb.ID))
	if con(d, ppfas) != "10,000" || con(d, loan) != "30,000" || con(d, fd) != "" {
		t.Errorf("February: ppfas %q loan %q fd %q", con(d, ppfas), con(d, loan), con(d, fd))
	}
	if !d.Find("#s4").HasClass("closed") {
		t.Error("Contributions is open on an edit")
	}
}

// T-32.12: saving the prefilled form stores those contributions, and the figures follow D-033.
func TestCommitments_T32_12_SaveKeepsPrefill(t *testing.T) {
	e := newSeeded(t)
	ppfas, loan := e.acc["PPFAS Flexi Cap"], e.acc["Home loan"]
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "5,000", string(ppfas), nil))
	e.post("/commitments", commitForm(e, "Home EMI", "debt", "8,000", string(loan), nil))
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	form := url.Values{}
	d.Find("#checkin input, #checkin select").Each(func(_ int, s *goquery.Selection) {
		if n, ok := s.Attr("name"); ok {
			form.Set(n, s.AttrOr("value", ""))
		}
	})
	if resp, body := e.post("/checkins", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d\n%.400s", resp.StatusCode, body)
	}
	latest, err := e.deps.Checkins.LatestCheckin(t.Context(), e.sir.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[models.ID]int64{}
	for _, c := range latest.Contributions {
		got[c.AccountID] = c.Amount
	}
	if len(got) != 2 || got[ppfas] != rupees(5000) || got[loan] != rupees(8000) {
		t.Errorf("stored contributions = %v", got)
	}
}

// T-59.3 to T-59.6: the KPI row counts active fixed commitments in base currency, ignores the type filter and follows the Scope.
func TestCommitments_T59_KPIs(t *testing.T) {
	e := newSeeded(t)
	kpi := func(d *goquery.Document, id string) string {
		return d.Find(`[data-testid=`+id+`]`).AttrOr("data-paise", "none")
	}
	// T-59.5: no commitments, no row
	if d, _ := e.page("/commitments"); d.Find(`.kpis`).Length() != 0 {
		t.Error("KPI row on an empty page")
	}
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "8,000", string(e.acc["PPFAS Flexi Cap"]), nil))
	e.post("/commitments", commitForm(e, "Insurance", "bills", "12,000", "", url.Values{"frequency": {"yearly"}, "due_month": {"6"}}))
	e.post("/commitments", commitForm(e, "Old EMI", "debt", "5,000", string(e.acc["Home loan"]), url.Values{"active": nil}))
	// T-59.5: only inactive / one-time -> still no row for a profile that has none (Priya)
	for _, path := range []string{"/commitments", "/commitments?type=sip"} { // T-59.4
		d, _ := e.page(path)
		got := []string{kpi(d, "kpi-commit-monthly"), kpi(d, "kpi-commit-sip"), kpi(d, "kpi-commit-bills"), kpi(d, "kpi-commit-debt"), kpi(d, "kpi-commit-subscription")}
		if want := []string{"900000", "800000", "100000", "0", "0"}; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s KPIs = %v", path, got)
		}
		if y := text(d, "[data-testid=kpi-commit-yearly]"); y != "₹1,08,000 a year" {
			t.Errorf("%s yearly = %q", path, y)
		}
	}

	// T-59.3: USD 100 on a USD account at 84 -> ₹8,400; a USD account with no check-in is left out
	us := e.addAccount("US Brokerage", "brokerage", e.priya.ID, "", "USD")
	f := url.Values{"profile": {string(e.priya.ID)}, "date": {"2027-03-31"}, "acc." + string(e.acc["SBI Savings"]): {"1,00,000"}, "acc." + string(us): {"1,000"}, "fx.USD": {"84"}}
	if resp, _ := e.post("/checkins", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("check-in = %d", resp.StatusCode)
	}
	pf := func(name string, acc models.ID) url.Values {
		f := commitForm(e, name, "subscription", "100", string(acc), nil)
		f.Set("owner", string(e.priya.ID))
		return f
	}
	if resp, body := e.post("/commitments", pf("US tool", us)); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save usd = %d %s", resp.StatusCode, body)
	}
	// T-59.6: Priya alone sees only her own
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ := e.page("/commitments")
	if kpi(d, "kpi-commit-monthly") != "840000" || kpi(d, "kpi-commit-subscription") != "840000" || kpi(d, "kpi-commit-sip") != "0" {
		t.Errorf("priya KPIs = %q", d.Find(".kpis").Text())
	}
	e.get("/scope?to=household")
	d, _ = e.page("/commitments")
	if kpi(d, "kpi-commit-monthly") != "1740000" {
		t.Errorf("household monthly = %s", kpi(d, "kpi-commit-monthly"))
	}
	// an EUR account with no check-in: left out with a note
	sav := e.addAccount("EU Cash", "brokerage", e.priya.ID, "", "EUR")
	e.post("/commitments", pf("EU tool", sav))
	d, _ = e.page("/commitments")
	if kpi(d, "kpi-commit-monthly") != "1740000" || !strings.Contains(d.Find(".kpis").Text(), "1 left out: no rate yet") {
		t.Errorf("left out = %q", d.Find(".kpis").Text())
	}
}
