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

// MonthsToTarget is the whole months, rounded up, for current to compound at the yearly cagr up to target.
// ok is false when there is no growth to count on (cagr or current not above zero); 0 when already there.
func MonthsToTarget(current, target int64, cagr float64) (months int, ok bool) {
	if cagr <= 0 || current <= 0 {
		return 0, false
	}
	if current >= target {
		return 0, true
	}
	return int(math.Ceil(12 * math.Log(float64(target)/float64(current)) / math.Log(1+cagr))), true
}

// Inflate grows amount by ratePPM a year (parts per million) for the given years, rounded to the rupee.
func Inflate(amount, ratePPM int64, years int) int64 {
	grown := float64(amount) * math.Pow(1+float64(ratePPM)/1e6, float64(years))
	return int64(math.Round(grown/100)) * 100
}
