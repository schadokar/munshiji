package fixtures

import (
	"math"

	"github.com/schadokar/munshiji/internal/models"
)

// Insights is the household's Insights page on dummy data: 25 months of net worth growing 18% a year, a projection
// at that pace to ₹10 Cr, and the four ratios (emergency cover short, EMI and savings OK, debt short).
func Insights() (models.Insights, models.Assumptions) {
	const cagr, crore = 0.18, int64(10_000_000_000)
	monthly := math.Pow(1+cagr, 1.0/12)
	start := LatestMonth.AddDate(0, -24, 0)
	var in models.Insights
	nw := float64(paise(4_100_000)) / math.Pow(monthly, 24)
	for i := 0; i <= 24; i++ {
		in.Projection.History = append(in.Projection.History, models.Point{Month: start.AddDate(0, i, 0).Format("2006-01"), Minor: int64(nw * math.Pow(monthly, float64(i)))})
	}
	last := in.Projection.History[24]
	markers := map[int64]*models.Marker{}
	for _, t := range []int64{crore / 10, crore / 5, crore / 2, crore} {
		in.Projection.Markers = append(in.Projection.Markers, models.Marker{Target: t})
		markers[t] = &in.Projection.Markers[len(in.Projection.Markers)-1]
	}
	for i := 0; ; i++ {
		v := int64(float64(last.Minor) * math.Pow(monthly, float64(i)))
		month := LatestMonth.AddDate(0, i, 0).Format("2006-01")
		in.Projection.Path = append(in.Projection.Path, models.Point{Month: month, Minor: v})
		for _, m := range markers {
			if m.Month == "" && v >= m.Target {
				m.Months, m.Month = i, month
			}
		}
		if v >= crore {
			break
		}
	}
	in.Projection.Basis = models.BasisCAGR
	in.Essentials, in.AvgIncome = paise(52_000), paise(200_000)
	in.EmergencyCover = models.Ratio{Value: 42, Target: 60}
	in.EMIIncome = models.Ratio{Value: 2400, Target: 3000, OK: true}
	in.SavingsRate = models.Ratio{Value: 3800, Target: 2000, OK: true}
	in.DebtAssets = models.Ratio{Value: 5400, Target: 4000}
	in.Growth = models.Growth{MoM: models.Change{Minor: paise(110_000), BP: 230, OK: true}, YoY: models.Change{Minor: paise(790_000), BP: 1900, OK: true},
		CAGR: cagr, HasCAGR: true, AvgMonthlyGain: paise(65_800)}
	a := models.Assumptions{EmergencyMonthsMin: 6, EmergencyMonthsIdeal: 12, EMIIncomeMaxBP: 3000, SavingsRateMinBP: 2000, DebtAssetsMaxBP: 4000, InflationPPM: 60000, ExpectedReturnPPM: 120000}
	for _, y := range []int{0, 5, 10, 20} {
		e := int64(float64(in.Essentials) * math.Pow(1.06, float64(y)))
		in.Future = append(in.Future, models.FutureNeed{Years: y, Essentials: e, EmergencyMin: e * 6, EmergencyIdeal: e * 12})
	}
	return in, a
}
