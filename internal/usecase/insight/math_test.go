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

func TestMonthsToTarget(t *testing.T) {
	for _, c := range []struct {
		name        string
		cur, target int64
		cagr        float64
		months      int
		ok          bool
	}{
		{"doubling in a year", 100, 200, 1, 12, true},
		{"rounds up", 100, 1000, 1, 40, true}, // odd: 12*log2(10) = 39.86
		{"already there", 200, 100, 0.5, 0, true},
		{"no growth", 100, 200, 0, 0, false},
		{"shrinking", 100, 200, -0.1, 0, false},
		{"nothing to grow", 0, 200, 0.5, 0, false},
	} {
		m, ok := MonthsToTarget(c.cur, c.target, c.cagr)
		if m != c.months || ok != c.ok {
			t.Errorf("%s: got %d %v, want %d %v", c.name, m, ok, c.months, c.ok)
		}
	}
}

func TestInflate(t *testing.T) {
	// odd: compounding at 6% (50,000 x 1.06^5 = 66,911.28)
	for _, c := range []struct {
		years int
		rate  int64
		want  int64
	}{{0, 60000, 5000000}, {5, 60000, 6691100}, {10, 60000, 8954200}, {20, 60000, 16035700}, {20, 0, 5000000}} {
		if got := Inflate(5000000, c.rate, c.years); got != c.want {
			t.Errorf("%d y at %d: got %d, want %d", c.years, c.rate, got, c.want)
		}
	}
}
