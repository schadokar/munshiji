package main

import (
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
