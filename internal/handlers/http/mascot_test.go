package handlers

import (
	"strings"
	"testing"

	"github.com/schadokar/munshiji/web"
)

// T-50.1: the images are served without a session and stay small.
func TestMascot_T50_01_Assets(t *testing.T) {
	anon := newAnon(newSeeded(t))
	total := 0
	for path, ct := range map[string]string{
		"/static/img/mascot.webp":          "image/webp",
		"/static/img/favicon.png":          "image/png",
		"/static/img/apple-touch-icon.png": "image/png",
	} {
		resp, _ := anon.get(path)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != ct {
			t.Errorf("%s: %d %q", path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		b, err := web.FS.ReadFile(strings.TrimPrefix(path, "/"))
		if err != nil {
			t.Fatal(err)
		}
		total += len(b)
	}
	if total >= 40*1024 {
		t.Errorf("images total %d bytes, want under 40 KB", total)
	}
}

// T-50.2: pages built on base link the favicon and the touch icon.
func TestMascot_T50_02_HeadLinks(t *testing.T) {
	e, fresh := newSeeded(t), newEnv(t) // setup is only open before the first owner exists
	for d, env := range map[string]*env{"/login": newAnon(e), "/setup": fresh, "/": e} {
		doc, _ := env.page(d)
		if h, _ := doc.Find(`head link[rel=icon]`).Attr("href"); h != "/static/img/favicon.png" {
			t.Errorf("%s icon = %q", d, h)
		}
		if h, _ := doc.Find(`head link[rel=apple-touch-icon]`).Attr("href"); h != "/static/img/apple-touch-icon.png" {
			t.Errorf("%s touch icon = %q", d, h)
		}
	}
}

// T-50.3: login and setup show the mascot; the sidebar brand keeps the tile.
func TestMascot_T50_03_AuthPages(t *testing.T) {
	e, fresh := newSeeded(t), newEnv(t)
	for p, env := range map[string]*env{"/login": newAnon(e), "/setup": fresh} {
		d, _ := env.page(p)
		if alt, ok := d.Find(`.screen img.mascot[aria-hidden=true]`).Attr("alt"); !ok || alt != "" {
			t.Errorf("%s: mascot missing or alt = %q", p, alt)
		}
	}
	d, _ := e.page("/")
	if d.Find(`[data-testid=logo]`).Length() != 1 || d.Find(`aside img.mascot, nav img.mascot, [data-testid=logo] img`).Length() != 0 {
		t.Error("sidebar brand changed")
	}
}

// T-50.4: only the dashboard and Reports empty states carry the mascot.
func TestMascot_T50_04_EmptyStates(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/?month=2026-06")
	if d.Find(`[data-testid=dash-empty] img.mascot`).Length() != 1 {
		t.Error("empty dashboard has no mascot")
	}
	d, _ = e.page("/?month=2027-02")
	if d.Find(`img.mascot`).Length() != 0 {
		t.Error("dashboard with a check-in shows the mascot")
	}
	d, _ = e.page("/reports?tab=timeline&account=" + string(e.acc["SBI Savings"]))
	if d.Find(`[data-testid=no-checkins] img.mascot`).Length() != 1 {
		t.Error("reports empty state has no mascot")
	}
	for _, p := range []string{"/goals", "/loans", "/checkins"} {
		if d, _ = e.page(p); d.Find(`img.mascot`).Length() != 0 {
			t.Errorf("%s shows the mascot", p)
		}
	}
}
