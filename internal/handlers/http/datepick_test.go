package handlers

import (
	"github.com/PuerkitoBio/goquery"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// T-28.1: every date and month field is a text field the picker script can take over.
func TestDatepick_T28_01_FieldsAreTextWithAPicker(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	pages := map[string]struct{ date, month int }{
		"/checkins/new?profile=" + sir + "&date=2027-03-31": {4, 0}, // the date, plus one entry for each of 3 contribution accounts
		"/loans/" + string(e.acc["Home loan"]) + "/rate":    {1, 0},
		"/accounts/" + string(e.acc["Home loan"]) + "/edit": {2, 0}, // start date, down payment date
		"/goals/drawer":    {0, 1},
		"/transactions":    {0, 2},
		"/reports":         {0, 2},
		"/settings/backup": {0, 2},
	}
	for p, want := range pages {
		d, _ := e.page(p)
		if d.Find(`input[type=date], input[type=month]`).Length() != 0 {
			t.Errorf("%s still has a native date or month input", p)
		}
		for kind, n := range map[string]int{"date": want.date, "month": want.month} {
			f := d.Find(`input[data-pick=` + kind + `]`)
			if f.Length() != n {
				t.Errorf("%s: %d %s pickers, want %d", p, f.Length(), kind, n)
			}
			f.Each(func(_ int, s *goquery.Selection) {
				if s.AttrOr("type", "") != "text" || s.AttrOr("pattern", "") == "" || s.AttrOr("placeholder", "") == "" {
					t.Errorf("%s: picker field lacks type=text, pattern or placeholder", p)
				}
			})
		}
	}
	_, body := e.get("/goals")
	if !strings.Contains(body, `/static/js/datepick.js`) {
		t.Error("the shell does not load datepick.js")
	}
}

// T-28.2: typed values reach the same server checks as before.
func TestDatepick_T28_02_TypedValuesAreStillChecked(t *testing.T) {
	e := newSeeded(t)
	id := string(e.acc["Home loan"])
	if resp, _ := e.post("/loans/"+id+"/rate", url.Values{"rate": {"9"}, "date": {"2027-9-1"}}); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("bad typed rate date = %d", resp.StatusCode)
	}
	resp, body := e.post("/goals", url.Values{"name": {"Trip"}, "target": {"50,000"}, "date": {"Dec 2027"}, "member": {string(e.sir.ID)}})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "Enter a month, like 2027-12") {
		t.Errorf("bad typed goal month = %d", resp.StatusCode)
	}
	sir := string(e.sir.ID)
	resp, body = e.post("/accounts", url.Values{"current": {"5,000"}, "name": {"Car"}, "kind": {"car_loan"}, "owner": {sir}, "principal": {"6,50,000"}, "rate": {"8.75"},
		"tenure": {"60"}, "start": {"05/03/2027"}, "emi": {"13,414"}})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "Enter the start date.") {
		t.Errorf("bad typed loan start = %d", resp.StatusCode)
	}
	if resp, _ := e.post("/loans/"+id+"/rate", url.Values{"rate": {"9.25"}, "date": {"2027-04-05"}}); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("good typed date = %d", resp.StatusCode)
	}
}
