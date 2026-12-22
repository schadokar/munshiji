package insight

import (
	"math"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

const (
	crore     = 1_00_00_000 * 100 // minor units
	maxMonths = 600               // 50 years
	finalGoal = 10 * crore
)

var targets = []int64{1 * crore, 2 * crore, 5 * crore, 10 * crore}

// project builds the chart data from the trimmed series (at least one point).
func project(pts []report.NetWorthPoint, g models.Growth) models.Projection {
	var p models.Projection
	for _, pt := range pts {
		p.History = append(p.History, models.Point{Month: pt.Month, Minor: pt.Assets - pt.Liabilities})
	}
	last := p.History[len(p.History)-1]
	start, _ := time.Parse("2006-01", last.Month)
	monthAfter := func(n int) string { return start.AddDate(0, n, 0).Format("2006-01") }

	canGrow := g.HasCAGR && g.CAGR > 0
	for _, t := range targets {
		m := models.Marker{Target: t, Reached: last.Minor >= t}
		if !m.Reached && canGrow {
			m.Months, _ = MonthsToTarget(last.Minor, t, g.CAGR)
			m.Month = monthAfter(m.Months)
		}
		p.Markers = append(p.Markers, m)
		p.NoETA = p.NoETA || (!m.Reached && !canGrow)
	}
	if !canGrow {
		return p
	}
	monthly := math.Pow(1+g.CAGR, 1.0/12)
	for i := 0; i <= maxMonths; i++ {
		v := int64(math.Round(float64(last.Minor) * math.Pow(monthly, float64(i))))
		p.Path = append(p.Path, models.Point{Month: monthAfter(i), Minor: v})
		if v >= finalGoal {
			break
		}
	}
	return p
}
