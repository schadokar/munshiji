// Package view holds template funcs and the layout renderer for the UI.
package view

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// Funcs are the template funcs available to every page.
var Funcs = template.FuncMap{"inr": inr, "inrShort": inrShort, "compact": compact, "inrWhole": inrWhole, "pct": pct, "date": date, "abs": abs, "sub100": func(n int) int { return 100 - n }, "lower": strings.ToLower, "base": filepath.Base,
	"add": func(a, b int64) int64 { return a + b }, "hx": hx, "hasprefix": strings.HasPrefix, "has": has, "dict": dict, "icon": icon, "demo": func() bool { return false }, "txOn": func() bool { return false }}

// inr formats paise as ₹12,34,567 (models.FormatINR) with a typographic minus.
func inr(paise int64) string { return minus(models.FormatINR(paise)) }

// inrWhole is inr rounded to whole rupees (no paise).
func inrWhole(paise int64) string { return inr((paise + 50) / 100 * 100) }

// inrShort is the card form, ₹12.3 L / ₹1.2 Cr (models.FormatINRShort).
func inrShort(paise int64) string { return minus(models.FormatINRShort(paise)) }

// compact is a bare amount for tight tables: 150, 4.8k, 48k, 1.5L, 1.2Cr (one decimal, ".0" dropped).
func compact(paise int64) string {
	r := paise / 100
	for _, u := range []struct {
		n int64
		s string
	}{{10_000_000, "Cr"}, {100_000, "L"}, {1_000, "k"}} {
		if r >= u.n {
			t := (r*10 + u.n/2) / u.n
			if t%10 == 0 {
				return fmt.Sprintf("%d%s", t/10, u.s)
			}
			return fmt.Sprintf("%d.%d%s", t/10, t%10, u.s)
		}
	}
	return fmt.Sprint(r)
}

// hx is the attribute set that makes an input refresh the Live panel (300 ms after typing stops).
func hx() template.HTMLAttr {
	return `hx-post="/checkins/preview" hx-trigger="input changed delay:300ms" hx-target="#live" hx-include="#checkin"`
}

// icon draws a sprite symbol (D-075); the id is code, never user input.
func icon(id string) template.HTML {
	if id == "" {
		return ""
	}
	return template.HTML(`<svg class="ic" aria-hidden="true"><use href="/static/icons.svg#i-` + id + `"/></svg>`)
}

// dict builds a map so one template can hand several values to another.
func dict(kv ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// has reports whether a list of names contains s.
func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func minus(s string) string { return strings.Replace(s, "-", "−", 1) }

func trim(f float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0")
}

// pct formats a percentage value: 8.5 -> "8.5%".
func pct(p float64) string { return trim(p) + "%" }

func date(t time.Time) string { return t.Format("2 Jan 2006") }

// Render executes layout "base" with the named page merged in. shell.html defines the default
// "body" (sidebar + top bar around "content"); auth pages override "body". demo turns on the
// demo banner and sign-in hint (the "demo" template func); tx shows the transactions UI (D-121, the "txOn" func).
func Render(w io.Writer, fsys fs.FS, page string, data any, demo, tx bool) error {
	t, err := template.New("").Funcs(Funcs).Funcs(template.FuncMap{"demo": func() bool { return demo }, "txOn": func() bool { return tx }}).ParseFS(fsys, "templates/base.html", "templates/shell.html", "templates/partials/*.html", "templates/"+page)
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, "base", data)
}

// RenderBlock executes one named block from templates/partials (htmx fragments).
func RenderBlock(w io.Writer, fsys fs.FS, block string, data any, tx bool) error {
	t, err := template.New("").Funcs(Funcs).Funcs(template.FuncMap{"txOn": func() bool { return tx }}).ParseFS(fsys, "templates/partials/*.html")
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, block, data)
}
