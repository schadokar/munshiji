package view

import (
	"testing"
	"time"
)

func TestInr(t *testing.T) { // UT-0.1, X-03
	cases := map[int64]string{
		123456700: "₹12,34,567",
		0:         "₹0",
		123456750: "₹12,34,567.50",
		-5000000:  "−₹50,000",
		99999:     "₹999.99",
	}
	for in, want := range cases {
		if got := inr(in); got != want {
			t.Errorf("inr(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestInrWhole(t *testing.T) { // T-35.7: paise rounded away on the loan page
	if got := inrWhole(64132558); got != "₹6,41,326" {
		t.Errorf("inrWhole = %q", got)
	}
}

func TestInrShort(t *testing.T) { // UT-0.1
	cases := map[int64]string{
		123456700:   "₹12.3 L",
		1200000000:  "₹1.2 Cr",
		5000000:     "₹50,000",
		10000000:    "₹1.0 L",
		-1500000000: "−₹1.5 Cr",
		-123456700:  "−₹12.3 L",
	}
	for in, want := range cases {
		if got := inrShort(in); got != want {
			t.Errorf("inrShort(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestPctDate(t *testing.T) {
	if got := pct(16); got != "16%" {
		t.Errorf("pct(16) = %q", got)
	}
	if got := pct(8.5); got != "8.5%" {
		t.Errorf("pct(8.5) = %q", got)
	}
	d := time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC)
	if got := date(d); got != "28 Feb 2027" {
		t.Errorf("date = %q", got)
	}
}
