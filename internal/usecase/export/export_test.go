package export

import "testing"

func TestAmount(t *testing.T) {
	cases := map[int64]string{0: "0.00", 5: "0.05", -5: "-0.05", 123456: "1234.56", -5_000_000: "-50000.00", 100: "1.00",
		-9223372036854775808: "-92233720368547758.08"}
	for in, want := range cases {
		if got := amount(in); got != want {
			t.Errorf("amount(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestText_FormulaGuard(t *testing.T) {
	cases := map[string]string{"=1+1": "'=1+1", "+x": "'+x", "-neg": "'-neg", "@evil": "'@evil", "\tx": "'\tx",
		"plain": "plain", "": "", "a=b": "a=b", "'already": "'already"}
	for in, want := range cases {
		if got := text(in); got != want {
			t.Errorf("text(%q) = %q, want %q", in, got, want)
		}
	}
}
