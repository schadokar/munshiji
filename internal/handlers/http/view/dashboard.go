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
	"income": "#34d399", "spending": "#fb7185", "untracked": "#e2e8f0",
	"loans": "#fbbf24", "invested": "#818cf8", "cash": "#2dd4bf", "total": "#18181b",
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

// KPIIcons are the D-077 icons of the KPI cards, by label (Savings rate is fixed in the template).
var KPIIcons = map[string]string{"Net worth": "scale", "Assets": "wallet", "Liabilities": "trending-down", "Income": "arrow-down-to-line", "Spent": "arrow-up-from-line"}

type KPI struct {
	Label, Colour, Icon string
	Tone                string // "pos"/"neg": tints the Net worth card
	Paise               int64
	Delta, DeltaClass   string
	ID, DeltaID, Note   string // test ids of the value and the delta; Note sits under the delta
}

type DueChip struct{ Name, Href string }

type GoalRow struct {
	Name, Date, Members string
	Pct                 int
	Current, Target     int64
	Done                bool
}

// NetWorthSeries is the 12-month trend, values in paise; Values is assets minus liabilities.
type NetWorthSeries struct {
	Labels      []string `json:"labels"`
	Assets      []int64  `json:"assets"`
	Liabilities []int64  `json:"liabilities"`
	Values      []int64  `json:"values"`
}

// BalanceDelta is the absolute change vs last month, e.g. "▲ ₹1.1 L this month", with class good or bad.
// Percentages mean nothing on a negative base, so balances use amounts.
func BalanceDelta(cur, prev int64, higherIsGood bool) (text, class string) {
	if cur == prev {
		return "No change this month", "muted"
	}
	arrow, d := "▲", cur-prev
	if d < 0 {
		arrow, d = "▼", -d
	}
	class = "bad"
	if (cur > prev) == higherIsGood {
		class = "good"
	}
	return arrow + " " + inrShort(d) + " this month", class
}

// BalanceKPIs are the Net worth, Assets and Liabilities cards: the latest month of the series
// against the one before it. A fall in liabilities is good.
func BalanceKPIs(s NetWorthSeries, note string) []KPI {
	n := len(s.Values)
	card := func(label, colour, id, deltaID string, series []int64, higherGood bool) KPI {
		k := KPI{Label: label, Colour: colour, Icon: KPIIcons[label], Paise: series[n-1], ID: id, DeltaID: deltaID}
		if n > 1 {
			k.Delta, k.DeltaClass = BalanceDelta(series[n-1], series[n-2], higherGood)
		}
		return k
	}
	nw := card("Net worth", "accent", "nw-value", "nw-delta", s.Values, true)
	nw.Note = note
	nw.Tone = map[bool]string{true: "pos", false: "neg"}[nw.Paise >= 0]
	as := card("Assets", "income", "nw-assets", "kpi-assets-delta", s.Assets, true)
	li := card("Liabilities", "spending", "nw-liabilities", "kpi-liabilities-delta", s.Liabilities, false)
	return []KPI{nw, as, li}
}

// DashboardPage is everything the dashboard template shows.
type DashboardPage struct {
	Month, PrevHref, NextHref string // NextHref empty on the latest month
	Due                       []DueChip
	HasData                   bool
	Welcome                   bool // a brand-new install: no check-in at all (D-10)
	FunnelNote                string
	BalanceKPIs               []KPI // net worth, assets, liabilities: always shown
	KPIs                      []KPI // income, spent
	SavingsRate               int
	Sankey                    *SankeyData // nil when there is a warning
	Warning, WarningHref      string
	NWSeries                  NetWorthSeries
	Goals                     []GoalRow
}
