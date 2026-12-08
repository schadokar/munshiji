package handlers

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/schadokar/munshiji/internal/models"
)

var scaledRE = regexp.MustCompile(`^\d+(\.\d+)?$`)

// parseScaled reads a decimal text ("1,84,200", "8.675") as an integer with `scale` decimal places
// (2 = paise, 4 = percent to parts per million, 6 = FX micros) without floating point. Empty is 0.
// Letters, negatives and more decimals than `scale` fail.
func parseScaled(s string, scale int) (int64, bool) {
	s = strings.NewReplacer(",", "", " ", "").Replace(s)
	if s == "" {
		return 0, true
	}
	if !scaledRE.MatchString(s) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > scale {
		return 0, false
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", scale-len(frac)), 10, 64)
	return n, err == nil
}

// parseAmount reads rupees as paise.
func parseAmount(s string) (int64, bool) { return parseScaled(s, 2) }

// amountText formats paise for an input: "1,84,200" (no ₹, Indian grouping).
func amountText(paise int64) string { return strings.Replace(models.FormatINR(paise), "₹", "", 1) }

// bpText shows basis points as a percent: 5000 -> "50", 1250 -> "12.5".
func bpText(bp int64) string { return strconv.FormatFloat(float64(bp)/100, 'f', -1, 64) }

// ppmPercent shows a rate in parts per million as a percent value: 85000 -> 8.5.
func ppmPercent(ppm int64) float64 { return float64(ppm) / 10000 }

// ppmText is the percent as it would be typed: 85000 -> "8.5".
func ppmText(ppm int64) string { return strconv.FormatFloat(ppmPercent(ppm), 'f', -1, 64) }
