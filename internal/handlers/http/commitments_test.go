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
