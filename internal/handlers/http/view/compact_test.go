package view

import "testing"

func TestCompact(t *testing.T) {
	for paise, want := range map[int64]string{15000: "150", 480000: "4.8k", 2000000: "20k", 4800000: "48k", 15000000: "1.5L", 150000000: "15L", 1200000000: "1.2Cr"} {
		if got := compact(paise); got != want {
			t.Errorf("compact(%d) = %q, want %q", paise, got, want)
		}
	}
}
