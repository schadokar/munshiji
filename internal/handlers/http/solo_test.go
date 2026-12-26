package handlers

import (
	"github.com/PuerkitoBio/goquery"
	"net/url"
	"strings"
	"testing"
)

// Sir: in a single-profile Scope no page shows an owner; in Household they do.
func TestSoloScope_HidesOwners(t *testing.T) {
	e := newSeeded(t)
	sel := map[string]string{ // page -> where an owner name would appear
		"/accounts?archived=1":  ".arow .owner",
		"/loans":                ".litem .s",
		"/accounts?tab=history": ".cilist th:contains(Profile), .cilist td",
		"/transactions":         ".who",
		"/":                     `[data-testid=funnel-note]`,
	}
	count := func(path, s string) (n int) {
		d, _ := e.page(path)
		d.Find(s).Each(func(_ int, el *goquery.Selection) {
			if strings.Contains(el.Text(), "Shubham") || el.Text() == "Profile" {
				n++
			}
		})
		return
	}
	e.get("/scope?to=household")
	for p, s := range sel {
		if count(p, s) == 0 {
			t.Errorf("household %s: owner missing", p)
		}
	}
	e.get("/scope?to=" + string(e.sir.ID))
	for p, s := range sel {
		if n := count(p, s); n != 0 {
			t.Errorf("solo %s: owner shown %d times", p, n)
		}
	}
	if d, _ := e.page("/accounts"); d.Find(".arow.h").First().Text() == "" || strings.Contains(d.Find(".arow.h").First().Text(), "Owner") {
		t.Error("solo accounts header still has Owner")
	}
}

func TestSoloScope_DrawerKeepsOwnerHidden(t *testing.T) {
	e := newSeeded(t)
	e.get("/scope?to=" + string(e.sir.ID))
	sir := string(e.sir.ID)
	d, _ := e.page("/accounts/drawer")
	if d.Find("select[name=owner]").Length() != 0 || d.Find(`input[type=hidden][name=owner]`).AttrOr("value", "") != sir {
		t.Fatal("drawer: want hidden owner = Shubham and no select")
	}
	if resp, body := e.post("/accounts", url.Values{"current": {"5,000"}, "name": {"Axis Salary"}, "kind": {"savings"}, "owner": {sir}, "currency": {"INR"}}); resp.StatusCode >= 400 {
		t.Fatalf("save = %d %s", resp.StatusCode, body)
	}
	if d, _ := e.page("/accounts"); !strings.Contains(d.Text(), "Axis Salary") {
		t.Error("saved account not listed")
	}
	e.get("/scope?to=household")
	if d, _ := e.page("/accounts/drawer"); d.Find("select[name=owner]").Length() != 1 {
		t.Error("household drawer lost the owner select")
	}
}
