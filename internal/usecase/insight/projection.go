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
// Under 12 months of history the path adds avgSaved each month and compounds at returnPPM; otherwise it follows the CAGR.
func project(pts []report.NetWorthPoint, g models.Growth, avgSaved, returnPPM int64) models.Projection {
	p := models.Projection{Basis: models.BasisCAGR}
	for _, pt := range pts {
		p.History = append(p.History, models.Point{Month: pt.Month, Minor: pt.Assets - pt.Liabilities})
	}
	last := p.History[len(p.History)-1]

	if len(pts) < 13 {
		p.Basis = models.BasisSavings
		return savingsPath(p, last, avgSaved, returnPPM)
	}
	monthAfter := func(n int) string { return monthAfter(last.Month, n) }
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

func monthAfter(month string, n int) string {
	start, _ := time.Parse("2006-01", month)
	return start.AddDate(0, n, 0).Format("2006-01")
}

// savingsPath steps v(k+1) = v(k)·(1+r) + avgSaved from the latest net worth, r the monthly rate of returnPPM a year (D-132).
func savingsPath(p models.Projection, last models.Point, avgSaved, returnPPM int64) models.Projection {
	growth := math.Pow(1+float64(returnPPM)/1e6, 1.0/12)
	for _, t := range targets {
		p.Markers = append(p.Markers, models.Marker{Target: t, Reached: last.Minor >= t})
	}
	v, found := float64(last.Minor), false
	for k := 0; k <= maxMonths; k++ {
		month := monthAfter(last.Month, k)
		p.Path = append(p.Path, models.Point{Month: month, Minor: int64(math.Round(v))})
		for i := range p.Markers {
			if m := &p.Markers[i]; !m.Reached && m.Month == "" && v >= float64(m.Target) {
				m.Months, m.Month, found = k, month, true
			}
		}
		if v >= finalGoal {
			break
		}
		v = v*growth + float64(avgSaved)
	}
	if !found && !p.Markers[len(p.Markers)-1].Reached { // nothing ever reached: no path to draw
		p.Path, p.NoETA = nil, true
	}
	return p
}
