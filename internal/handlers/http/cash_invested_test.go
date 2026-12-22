package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Step 63 (D-123): Invested exists only for investments.

func TestCashInvested_T63_01_to_03_Accounts(t *testing.T) {
	e := newSeeded(t)
	e.editFeb(map[string]string{"acc." + string(e.acc["PPFAS Flexi Cap"]): "10,000", inv(e, "PPFAS Flexi Cap"): "8,000", inv(e, "FD1"): "50,000"})
	// stored before the rule: the usecase would refuse it now
	if _, err := e.db.Exec(`UPDATE checkin_balances SET invested = 4000000 WHERE account_id = ? AND checkin_id = ?`, e.acc["HDFC Salary"], e.feb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`UPDATE checkin_balances SET invested = 4000000 WHERE account_id = ?`, e.acc["Lent to Ramesh"]); err != nil {
		t.Fatal(err)
	}
	d, _ := e.page("/accounts")
	if r := rowOf(d, "Lent to Ramesh"); strings.TrimSpace(r.Find(".basis").Text()) != "" { // T-63.7
		t.Errorf("money lent shows invested: %q", r.Text())
	}
	if r := rowOf(d, "HDFC Salary"); strings.TrimSpace(r.Find(".basis").Text()) != "" || strings.Contains(r.Find(".metric").Text(), "₹") { // T-63.1
		t.Errorf("savings shows invested or gain: %q", r.Text())
	}
	grp := func(title string) *goquery.Selection {
		return d.Find(".arow.grp").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), title) })
	}
	if c := grp("Cash & bank"); c.Find(`[data-testid=grp-basis]`).Text() != "" || c.Find(`[data-testid=grp-metric]`).Text() != "" {
		t.Errorf("cash group has basis or gain: %q", c.Text())
	}
	det := d.Find(`details[data-testid=brk]`).First() // T-63.2
	if cash := det.Find(`[data-testid=acct-row]`).First(); cash.Find("b").Text() != "Unused funds" || strings.TrimSpace(cash.Find(".basis").Text()) != "" {
		t.Errorf("unused funds shows invested: %q", cash.Text())
	}
	if p := rowOf(d, "PPFAS"); !strings.Contains(p.Text(), "₹8,000") || !strings.Contains(p.Text(), "+₹2,000 (25%)") {
		t.Errorf("holding lost invested or gain: %q", p.Text())
	}
	if got := grp("Investments").Find(`[data-testid=grp-basis]`).Text(); got != "₹58,000" {
		t.Errorf("investments basis (brokerage 8,000 + FD1 50,000) = %q", got)
	}
	if fd := rowOf(d, "FD1"); fd.Find(".basis").Text() != "₹50,000" { // T-63.3
		t.Errorf("FD1 basis = %q", fd.Find(".basis").Text())
	}
	e.editFeb(map[string]string{inv(e, "FD1"): ""})
	d, _ = e.page("/accounts")
	if fd := rowOf(d, "FD1"); fd.Find(".basis").Text() != "—" {
		t.Errorf("FD1 without invested = %q", fd.Find(".basis").Text())
	}
}

func TestCashInvested_T63_04_Form(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	for _, n := range []string{"HDFC Salary", "Zerodha Coin", "Lent to Ramesh"} { // T-63.7
		if d.Find(`input[name="`+inv(e, n)+`"]`).Length() != 0 {
			t.Errorf("%s has an invested box", n)
		}
	}
	for _, n := range []string{"PPFAS Flexi Cap", "FD1"} {
		in := d.Find(`input[name="` + inv(e, n) + `"]`)
		if in.Length() != 1 || !in.Next().Is(`input[name="acc.`+string(e.acc[n])+`"]`) { // Invested, then Current
			t.Errorf("%s: invested box missing or not before Current", n)
		}
	}
}

func TestCashInvested_T63_05_Usecase(t *testing.T) {
	e := newSeeded(t)
	f := e.febForm()
	f.Set("edit", string(e.feb.ID))
	f.Set(inv(e, "HDFC Salary"), "10,000")
	if resp, _ := e.post("/checkins", f); resp.StatusCode == http.StatusSeeOther {
		t.Error("invested on savings was saved")
	}
	f.Set(inv(e, "HDFC Salary"), "")
	f.Set(inv(e, "Lent to Ramesh"), "10,000") // T-63.7
	if resp, _ := e.post("/checkins", f); resp.StatusCode == http.StatusSeeOther {
		t.Error("invested on money lent was saved")
	}
	e.editFeb(map[string]string{inv(e, "PPFAS Flexi Cap"): "8,000"}) // fatals unless saved
}

// T-63.6: the SIP prefill still reaches the Invested box of a holding.
func TestCashInvested_T63_06_SIP(t *testing.T) {
	e := newSeeded(t)
	ppfas := string(e.acc["PPFAS Flexi Cap"])
	e.editFeb(map[string]string{"acc." + ppfas: "10,000", inv(e, "PPFAS Flexi Cap"): "8,000"})
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "2,000", ppfas, url.Values{}))
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if b := d.Find(`input[name="` + inv(e, "PPFAS Flexi Cap") + `"]`); b.AttrOr("value", "") != "10,000" || b.AttrOr("data-sip-sum", "") != "2,000" {
		t.Errorf("invested = %q, sip %q", b.AttrOr("value", ""), b.AttrOr("data-sip-sum", ""))
	}
}
