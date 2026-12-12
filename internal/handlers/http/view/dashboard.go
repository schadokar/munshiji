package view

import (
	"fmt"
	"math"
)

// Line is a named amount in paise.
type Line struct {
	Name  string
	Paise int64
}

// FlowLine is a right-hand Sankey node. Kind picks the colour:
// spending, untracked, loans, invested or cash.
type FlowLine struct {
	Name  string
	Paise int64
	Kind  string
}

// Flow colours (D-039); the same values live in app.css as variables.
var kindColour = map[string]string{
	"income": "#3f8f4e", "spending": "#d0683a", "untracked": "#a69d91",
	"loans": "#e3ae3c", "invested": "#2f86ce", "cash": "#2a9d8f", "total": "#1d1b18",
}

type SankeyNode struct {
	Name   string `json:"name"`
	Colour string `json:"colour"`
	Label  string `json:"label"`
	Side   string `json:"side"` // left, middle, right
}

type SankeyLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Value  int64  `json:"value"` // paise
}

type SankeyData struct {
	Nodes []SankeyNode `json:"nodes"`
	Links []SankeyLink `json:"links"`
}

// WithdrawalsSource is the name of the source line for money that came back from investments (D-035).
const WithdrawalsSource = "Withdrawals"

// BuildSankey draws sources -> Income -> sinks. When a Withdrawals source is present the centre node
// reads "Income + withdrawals", and every share is a share of that whole. It returns a warning instead of data when a
// stream is negative (D-035) or the outflows do not add up to the inflows.
func BuildSankey(sources []Line, sinks []FlowLine) (*SankeyData, string) {
	var in, out int64
	for _, s := range sources {
		in += s.Paise
		if s.Paise < 0 {
			return nil, "An income line is negative, so the funnel cannot be drawn."
		}
	}
	for _, s := range sinks {
		out += s.Paise
		if s.Paise < 0 {
			return nil, "Spending is negative this month (unrecorded withdrawal or income?), so the funnel cannot be drawn."
		}
	}
	if in != out {
		return nil, fmt.Sprintf("Outflows (%s) and inflows (%s) do not add up, so the funnel cannot be drawn.", inr(out), inr(in))
	}
	centre := "Income "
	for _, s := range sources {
		if s.Name == WithdrawalsSource && s.Paise > 0 {
			centre = "Income + withdrawals "
		}
	}
	d := &SankeyData{Nodes: []SankeyNode{{"Income", kindColour["total"], centre + inrShort(in), "middle"}}}
	for _, s := range sources {
		d.Nodes = append(d.Nodes, SankeyNode{s.Name, kindColour["income"], s.Name + "  " + inrShort(s.Paise), "left"})
		d.Links = append(d.Links, SankeyLink{s.Name, "Income", s.Paise})
	}
	for _, s := range sinks {
		label := fmt.Sprintf("%s  %s · %d%%", s.Name, inrShort(s.Paise), int(math.Round(float64(s.Paise)*100/float64(in))))
		d.Nodes = append(d.Nodes, SankeyNode{s.Name, kindColour[s.Kind], label, "right"})
		d.Links = append(d.Links, SankeyLink{"Income", s.Name, s.Paise})
	}
	return d, ""
}

// Delta is the change vs the previous month, e.g. "▼ 2.3% vs Oct", with class good or bad.
// It is empty when there is nothing to compare with.
func Delta(cur, prev int64, higherIsGood bool, vs string) (text, class string) {
	if prev <= 0 {
		return "", ""
	}
	arrow := "▲"
	if cur < prev {
		arrow = "▼"
	}
	class = "bad"
	if (cur >= prev) == higherIsGood {
		class = "good"
	}
	pct := math.Abs(float64(cur-prev)) * 100 / float64(prev)
	return fmt.Sprintf("%s %.1f%% vs %s", arrow, pct, vs), class
}

type KPI struct {
	Label, Colour     string
	Paise             int64
	Delta, DeltaClass string
}

type DueChip struct{ Name, Href string }

type GoalRow struct {
	Name, Date, Members string
	Pct                 int
	Current, Target     int64
	Done                bool
}

// NetWorthSeries is the 12-month line, values in paise.
type NetWorthSeries struct {
	Labels []string `json:"labels"`
	Values []int64  `json:"values"`
}

// DashboardPage is everything the dashboard template shows.
type DashboardPage struct {
	Month, PrevHref, NextHref string // NextHref empty on the latest month
	Due                       []DueChip
	HasData                   bool
	Welcome                   bool // a brand-new install: no check-in at all (D-10)
	FunnelNote                string
	KPIs                      []KPI // income, spent, invested
	SavingsRate               int
	Sankey                    *SankeyData // nil when there is a warning
	Warning, WarningHref      string
	NetWorth, NWDelta         int64
	Assets, Liabilities       int64
	NWNote                    string
	NWSeries                  NetWorthSeries
	Goals                     []GoalRow
}
