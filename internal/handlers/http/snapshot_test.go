package handlers

import (
	"net/http"
	"strings"
	"testing"
)

// T-62.1 to T-62.6: the Snapshot tab replaces Accounts and Check-ins (D-122).
func TestSnapshot_T62(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/accounts") // Transactions is on in tests (D-121)
	var labels []string
	for _, a := range d.Find("nav.nav a").EachIter() {
		labels = append(labels, strings.TrimSpace(a.Text()))
		if a.AttrOr("href", "") == "/checkins" {
			t.Error("nav still links /checkins")
		}
	}
	if got := strings.Join(labels, ","); got != "Dashboard,Snapshot,Transactions,Loans,Goals,Commitments,Reports,Settings" {
		t.Errorf("T-62.1 nav = %s", got)
	}
	if d.Find(`nav.nav a[href="/accounts"]`).HasClass("on") == false && d.Find(`nav.nav a[href="/accounts"][aria-current]`).Length() == 0 {
		t.Error("T-62.1 Snapshot not active on /accounts")
	}

	if h := text(d, "h1"); h != "Snapshot" {
		t.Errorf("T-62.2 heading = %q", h)
	}
	if b := d.Find(`[data-testid=snapshot-btn]`); strings.TrimSpace(b.Text()) != "This month's snapshot" || b.AttrOr("href", "") != "/checkins/new" || d.Find("#add").Length() != 1 {
		t.Errorf("T-62.2 buttons: %q %q", b.Text(), b.AttrOr("href", ""))
	}
	if d.Find("#past").Length() != 1 || d.Find(`[data-testid=ci-row]`).Length() != 2 {
		t.Error("T-62.4 past snapshots missing")
	}

	// T-62.3: Household with two profiles asks who; one profile or a solo Scope goes to the form
	_, body := e.get("/checkins/new")
	if !strings.Contains(body, "pick-profile") {
		t.Error("T-62.3 no chooser for two profiles")
	}
	e.get("/scope?to=" + string(e.priya.ID))
	if _, body = e.get("/checkins/new?profile=" + string(e.priya.ID)); strings.Contains(body, "pick-profile") {
		t.Error("T-62.3 solo Scope shows the chooser")
	}
	if dd, _ := e.page("/"); !strings.Contains(dd.Find(`[data-testid=checkin-btn]`).AttrOr("href", ""), "profile="+string(e.priya.ID)) || text(dd, `[data-testid=checkin-btn]`) != "This month's snapshot" {
		t.Error("T-62.6 dashboard button")
	}
	e.get("/scope?to=household")
	if resp, body := e.get("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-02-10"); resp.StatusCode != http.StatusConflict || !strings.Contains(body, "/checkins/"+string(e.feb.ID)) {
		t.Errorf("T-62.3 existing month: %d", resp.StatusCode)
	}

	// T-62.5
	if resp, _ := e.get("/checkins"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/accounts#past" {
		t.Errorf("T-62.5 /checkins = %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// T-62.6 form title and save button
	dd, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if !strings.Contains(text(dd, "h1"), "Snapshot") || !strings.Contains(text(dd, `.actions button`), "Save snapshot") {
		t.Errorf("T-62.6 form: %q / %q", text(dd, "h1"), text(dd, `.actions button`))
	}
}
