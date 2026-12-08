package models

import (
	"fmt"
	"strings"
)

// group inserts Indian digit grouping: 1234567 -> 12,34,567.
func group(n uint64) string {
	s := fmt.Sprint(n)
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
	return strings.Join(append(parts, tail), ",")
}

func absU(p int64) (uint64, string) {
	if p < 0 {
		return -uint64(p), "-" // correct for MinInt64 too
	}
	return uint64(p), ""
}

func div(a, b uint64) uint64 { return (a + b/2) / b } // round half up on a magnitude

// FormatINR formats paise as rupees, e.g. ₹12,34,567. Paise show only when non-zero.
func FormatINR(paise int64) string {
	a, sign := absU(paise)
	s := sign + "₹" + group(a/100)
	if p := a % 100; p != 0 {
		s += fmt.Sprintf(".%02d", p)
	}
	return s
}

// FormatINRShort is the compact form: ₹12.3 L (lakh), ₹1.2 Cr (crore), one decimal.
// Below one lakh it is whole rupees, rounded.
func FormatINRShort(paise int64) string {
	const lakh, crore = 10_000_000, 1_000_000_000 // in paise
	a, sign := absU(paise)
	switch {
	case a >= crore || div(a, lakh/10) >= 1000: // 99.96 L rounds up to 1.0 Cr
		t := div(a, crore/10)
		return fmt.Sprintf("%s₹%d.%d Cr", sign, t/10, t%10)
	case a >= lakh:
		t := div(a, lakh/10)
		return fmt.Sprintf("%s₹%d.%d L", sign, t/10, t%10)
	}
	r := div(a, 100)
	if r == 0 {
		sign = ""
	}
	return sign + "₹" + group(r)
}
