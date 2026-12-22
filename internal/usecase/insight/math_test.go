package insight

import (
	"math"
	"testing"
)

func TestCAGR(t *testing.T) {
	for _, c := range []struct {
		name        string
		first, last int64
		months      int
		want        float64
		ok          bool
	}{
		{"one year", 2000000, 3000000, 12, 0.5, true},
		{"six months annualised", 2000000, 2500000, 6, 0.5625, true}, // odd: 1.25^2 - 1
		{"decline", 2000000, 1000000, 12, -0.5, true},
		{"first zero", 0, 100, 12, 0, false},
		{"first negative", -100, 100, 12, 0, false},
		{"last negative", 2000000, -100000, 12, 0, false},
		{"same month", 100, 200, 0, 0, false},
	} {
		got, ok := CAGR(c.first, c.last, c.months)
		if ok != c.ok || math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
