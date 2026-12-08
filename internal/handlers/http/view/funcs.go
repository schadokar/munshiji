// Package view holds template funcs and the layout renderer for the UI.
package view

import (
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"
)

// Funcs are the template funcs available to every page.
var Funcs = template.FuncMap{"inr": inr, "inrShort": inrShort, "pct": pct, "date": date}

// group applies Indian digit grouping: 1234567 -> 12,34,567.
func group(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(parts, ",") + "," + tail
}

// inr formats paise as ₹12,34,567; paise appear only when non-zero.
func inr(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	out := sign + "₹" + group(paise/100)
	if p := paise % 100; p != 0 {
		out += fmt.Sprintf(".%02d", p)
	}
	return out
}

// inrShort uses lakh/crore (one decimal) from ₹1 lakh up.
func inrShort(paise int64) string {
	abs, sign := paise, ""
	if paise < 0 {
		abs, sign = -paise, "-"
	}
	rupees := float64(abs) / 100
	switch {
	case rupees >= 1e7:
		return sign + "₹" + trim(rupees/1e7) + " Cr"
	case rupees >= 1e5:
		return sign + "₹" + trim(rupees/1e5) + " L"
	}
	return inr(paise)
}

func trim(f float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0")
}

// pct formats a percentage value: 8.5 -> "8.5%".
func pct(p float64) string { return trim(p) + "%" }

func date(t time.Time) string { return t.Format("2 Jan 2006") }

// Render executes layout "base" with the named page template merged in.
func Render(w io.Writer, fsys fs.FS, page string, data any) error {
	t, err := template.New("").Funcs(Funcs).ParseFS(fsys, "templates/base.html", "templates/"+page)
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, "base", data)
}
