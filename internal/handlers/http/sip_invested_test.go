package handlers

import (
	"net/url"
	"testing"
)

// Step 47 (D-082): fixed SIPs prefill Invested on a new check-in; the "Add SIPs" switch carries both values.
func TestSIPInvested_T47(t *testing.T) {
	e := newSeeded(t)
	ppfas, fd, loan := string(e.acc["PPFAS Flexi Cap"]), string(e.acc["FD1"]), string(e.acc["Home loan"])
	e.editFeb(map[string]string{"acc." + ppfas: "60,000", inv(e, "PPFAS Flexi Cap"): "50,000", inv(e, "FD1"): ""})
	e.post("/commitments", commitForm(e, "PPFAS SIP", "sip", "5,000", ppfas, nil))
	e.post("/commitments", commitForm(e, "PPFAS SIP 2", "sip", "2,000", ppfas, nil)) // two on one account add up
	e.post("/commitments", commitForm(e, "FD SIP", "sip", "3,000", fd, nil))         // last invested blank
	e.post("/commitments", commitForm(e, "Home EMI", "debt", "30,000", loan, nil))
	e.post("/commitments", commitForm(e, "Once", "sip", "9,000", ppfas, url.Values{"payment": {"one-time"}, "due_on": {"2027-03"}}))
	e.post("/commitments", commitForm(e, "Off", "sip", "9,000", ppfas, url.Values{"active": nil}))

	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	box := d.Find(`input[name="` + inv(e, "PPFAS Flexi Cap") + `"]`)
	if box.AttrOr("value", "") != "57,000" || box.AttrOr("data-sip-sum", "") != "7,000" {
		t.Errorf("PPFAS invested = %q sip sum %q", box.AttrOr("value", ""), box.AttrOr("data-sip-sum", ""))
	}
	if cur := d.Find(`input[name="acc.`+ppfas+`"]`).AttrOr("value", ""); cur != "60,000" { // Current stays last value
		t.Errorf("current = %q", cur)
	}
	if b := d.Find(`input[name="` + inv(e, "FD1") + `"]`); b.AttrOr("value", "x") != "" || b.Is("[data-sip-sum]") { // T-47.2
		t.Error("blank invested was prefilled")
	}
	if got := d.Find(`[data-testid="con-` + ppfas + `"] .conentry[data-sip]`).Length(); got != 2 {
		t.Errorf("sip entries = %d, want 2 (one-time and inactive never prefill)", got)
	}
	if got := d.Find(`[data-testid="con-` + fd + `"] .conentry[data-sip]`).Length(); got != 1 { // T-47.2: entry still there
		t.Errorf("fd entries = %d", got)
	}
	if d.Find(`[data-testid="con-`+loan+`"] .conentry`).Length() != 1 || d.Find(`[data-testid="con-`+loan+`"] .conentry[data-sip]`).Length() != 0 { // T-47.4
		t.Error("debt entry missing or marked as a SIP")
	}
	if d.Find("#addSips[checked]").Length() != 1 {
		t.Error("switch missing or off on a new check-in")
	}

	// a refused save re-renders from what was posted: no SIP data, so no switch
	bad := e.febForm()
	bad.Set("date", "2027-04-30")
	bad.Set("acc."+fd, "lots")
	if _, body := e.post("/checkins", bad); doc(t, body).Find("#addSips").Length() != 0 {
		t.Error("switch on a re-rendered form")
	}

	// T-47.6: an edit shows stored values and no switch
	d, _ = e.page("/checkins/" + string(e.feb.ID))
	if d.Find("#addSips").Length() != 0 || d.Find("[data-sip-sum], .conentry[data-sip]").Length() != 0 {
		t.Error("edit form has SIP data")
	}
	if d.Find(`input[name="`+inv(e, "PPFAS Flexi Cap")+`"]`).AttrOr("value", "") != "50,000" {
		t.Error("edit invested is not the stored value")
	}
}
