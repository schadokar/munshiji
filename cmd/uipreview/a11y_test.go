package main

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// every signed-in page and drawer the preview serves, as the owner sees it
var allRoutes = []string{
	"/", "/?month=2026-03", "/checkins/new", "/checkins/new?profile=self", "/checkins/new?profile=spouse", "/checkins/ci-self-nov", "/checkins/ci-spouse-nov",
	"/checkins/rows/expense?profile=self&k=1", "/checkins/rows/withdrawal?profile=self&k=1", "/checkins/rows/income?profile=self&k=1",
	"/accounts", "/accounts?archived=1", "/accounts/drawer", "/accounts/drawer?kind=mutual_fund", "/accounts/drawer?kind=home_loan", "/accounts/home-loan/edit", "/accounts/axis-bluechip/edit",
	"/transactions", "/transactions?kind=withdrawals", "/loans", "/loans?loan=car-loan", "/loans/home-loan/rate",
	"/goals", "/goals?archived=1", "/goals/drawer", "/goals/drawer?id=home-dp",
	"/reports", "/reports?tab=timeline", "/reports?tab=timeline&account=home-loan", "/insights",
	"/settings", "/settings/mylogin", "/settings/profiles", "/settings/tags", "/settings/categories", "/settings/logins", "/settings/backup", "/settings/market",
	"/settings/drawer?kind=profile", "/settings/drawer?kind=category", "/settings/drawer?kind=login", "/settings/drawer?kind=reset&username=priya",
}

func TestEveryRouteRenders(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for _, p := range allRoutes {
		if res := e.do("GET", p, nil, c); res.StatusCode != 200 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func body(res *http.Response) string {
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestNoExternalURL(t *testing.T) { // UT-11.2: nothing is loaded from, or points to, another host
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	ext := regexp.MustCompile(`(?i)(https?:)?//[a-z0-9-]+\.[a-z]`)
	check := func(name, html string) {
		for _, m := range ext.FindAllString(html, -1) {
			t.Errorf("%s: external reference %q", name, m)
		}
	}
	for _, p := range allRoutes {
		check(p, body(e.do("GET", p, nil, c)))
	}
	check("/login", body(e.do("GET", "/login", nil)))
	check("/static/css/app.css", body(e.do("GET", "/static/css/app.css", nil)))
	fresh := newEnv(t, false)
	check("/setup", body(fresh.do("GET", "/setup", nil)))
	check("/setup?step=2", body(fresh.do("GET", "/setup?step=2", nil)))
}

func labelled(s *goquery.Selection) bool {
	if s.AttrOr("aria-label", "") != "" || s.AttrOr("aria-labelledby", "") != "" {
		return true
	}
	if s.ParentsFiltered("label").Length() > 0 {
		return true
	}
	if id := s.AttrOr("id", ""); id != "" && s.Closest("html").Find(`label[for="`+id+`"]`).Length() > 0 {
		return true
	}
	return false
}

func TestEveryInputHasALabel(t *testing.T) { // UT-11.1
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for _, p := range allRoutes {
		d := doc(t, e.do("GET", p, nil, c))
		d.Find("input, select, textarea").Each(func(_ int, s *goquery.Selection) {
			if typ := s.AttrOr("type", ""); typ == "hidden" || typ == "submit" || typ == "button" {
				return
			}
			if !labelled(s) {
				t.Errorf("%s: <%s name=%q> has no label or aria-label", p, goquery.NodeName(s), s.AttrOr("name", ""))
			}
		})
	}
	for _, p := range []string{"/login"} {
		doc(t, newEnv(t, true).do("GET", p, nil)).Find("input").Each(func(_ int, s *goquery.Selection) {
			if s.AttrOr("type", "") != "hidden" && !labelled(s) {
				t.Errorf("%s: input %q unlabelled", p, s.AttrOr("name", ""))
			}
		})
	}
	for _, step := range []string{"/setup", "/setup?step=2"} {
		doc(t, newEnv(t, false).do("GET", step, nil)).Find("input, select").Each(func(_ int, s *goquery.Selection) {
			if s.AttrOr("type", "") != "hidden" && !labelled(s) {
				t.Errorf("%s: %q unlabelled", step, s.AttrOr("name", ""))
			}
		})
	}
}

func TestDrawersAreDialogs(t *testing.T) { // the drawer shell traps focus (accounts.js); the markup says it is a modal dialog
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	for _, p := range []string{"/accounts", "/loans", "/goals", "/settings/profiles"} {
		d := doc(t, e.do("GET", p, nil, c))
		dr := d.Find("aside.drawer")
		if dr.Length() != 1 || dr.AttrOr("role", "") != "dialog" || dr.AttrOr("aria-modal", "") != "true" || dr.AttrOr("aria-label", "") == "" {
			t.Errorf("%s: drawer is not a labelled modal dialog", p)
		}
		if d.Find(`.drawer [data-close], #scrim`).Length() == 0 && d.Find("#scrim").Length() == 0 {
			t.Errorf("%s: no scrim to click out", p)
		}
	}
}

func TestFocusStyles(t *testing.T) {
	res := newEnv(t, true).do("GET", "/static/css/app.css", nil)
	css := body(res)
	for _, sel := range []string{"a:focus-visible", "button:focus-visible", "input:focus-visible", "summary:focus-visible"} {
		if !strings.Contains(css, sel) {
			t.Errorf("no visible focus style for %s", sel)
		}
	}
}
