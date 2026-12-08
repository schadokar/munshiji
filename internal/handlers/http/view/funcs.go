// Package view holds template funcs and the layout renderer for the UI.
package view

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// Funcs are the template funcs available to every page.
var Funcs = template.FuncMap{"inr": inr, "inrShort": inrShort, "pct": pct, "date": date, "abs": abs, "lower": strings.ToLower}

// inr formats paise as ₹12,34,567 (models.FormatINR) with a typographic minus.
func inr(paise int64) string { return minus(models.FormatINR(paise)) }

// inrShort is the card form, ₹12.3 L / ₹1.2 Cr (models.FormatINRShort).
func inrShort(paise int64) string { return minus(models.FormatINRShort(paise)) }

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
// "body" (sidebar + top bar around "content"); auth pages override "body".
func Render(w io.Writer, fsys fs.FS, page string, data any) error {
	t, err := template.New("").Funcs(Funcs).ParseFS(fsys, "templates/base.html", "templates/shell.html", "templates/"+page)
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, "base", data)
}
