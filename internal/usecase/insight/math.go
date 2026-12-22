package insight

import "math"

// CAGR is the yearly growth rate that takes first to last over the given months.
// ok is false when first or last is not above zero or there is under a month between the points.
func CAGR(first, last int64, months int) (rate float64, ok bool) {
	if first <= 0 || last <= 0 || months < 1 {
		return 0, false
	}
	return math.Pow(float64(last)/float64(first), 12/float64(months)) - 1, true
}
