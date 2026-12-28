package main

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

// T-82.1: the demo's Household Insights page has every card filled.
func TestDemo_T82_1_InsightsFilled(t *testing.T) {
	a := demoApp(t, "2027-03-15")
	c, base := signedIn(t, a, true)
	code, body := get(t, c, base+"/insights")
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	txt := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(body, " ")
	txt = strings.Join(strings.Fields(txt), " ")
	if !regexp.MustCompile(`CAGR.* — needs 12 months of check-ins`).MatchString(txt) { // T-83.4
		t.Error("CAGR card should read a dash with the 12-month note")
	}
	if strings.Count(txt, "—") != 1 {
		t.Error("a ratio shows a dash")
	}
	for _, want := range []string{"Emergency cover", "EMI ÷ income", "Savings rate", "Debt ÷ assets", "CAGR", "₹1 Cr"} {
		if !strings.Contains(txt, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if !regexp.MustCompile(`₹1 Cr \w+ \d{4} [\d.]+ yrs`).MatchString(txt) {
		t.Error("no Cr marker with an ETA")
	}
}

// T-98.6: the demo has money in every asset class and some Unclassified, all round ₹100 multiples.
func TestDemo_T98_6_AssetMix(t *testing.T) {
	a := demoApp(t, "2027-03-15")
	d, err := a.web.AssetMix.Distribution(context.Background(), mustScope(t, "p-1-meera", "p-2-arjun"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Slices) != 6 {
		t.Fatalf("slices = %d", len(d.Slices))
	}
	for _, s := range d.Slices {
		if s.Total <= 0 || s.Total%10_000 != 0 {
			t.Errorf("%s = %d paise, want a positive multiple of ₹100", s.Class, s.Total)
		}
		for _, h := range s.Accounts {
			if h.Value%10_000 != 0 {
				t.Errorf("%s %s = %d", s.Class, h.Name, h.Value)
			}
		}
	}
}
