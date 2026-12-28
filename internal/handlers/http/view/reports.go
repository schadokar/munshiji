package view

// SummaryRow is one month of the monthly summary, in paise (D-139): Money in = Money out + Invested + Cash left.
// Money out = EMI + Other. Percentages are of Money in; NoPct is set when there is none.
// A month with no check-in in the Scope, or only baselines, has HasData false.
type SummaryRow struct {
	Month, MissingText, Baseline               string // Baseline: badge text; the month is not counted when every check-in is a baseline
	HasData, NoPct, Warning                    bool   // Warning: some money out is negative
	MoneyIn, Withdrawals, MoneyOut, EMI, Other int64
	Invested, CashLeft, Card                   int64
	OutPct, InvPct, CashPct                    int64
}

type ChartSeries struct {
	Name   string  `json:"name"`
	Colour string  `json:"colour"`
	Data   []int64 `json:"data"`
}

// ChartBars is the bar chart's JSON. Max and Interval are round lakh ticks, in paise.
type ChartBars struct {
	Labels   []string      `json:"labels"`
	Series   []ChartSeries `json:"series"`
	Min      int64         `json:"min"` // below zero when a month's cash left is negative
	Max      int64         `json:"max"`
	Interval int64         `json:"interval"`
}

type ChartLine struct {
	Labels []string `json:"labels"`
	Values []int64  `json:"values"`
}

// Preset is a range link: 3M, 6M, 1Y or FY, ending at the Scope's latest check-in month (D-140). On marks the one matching the range shown.
type Preset struct {
	ID, Label, From, To string
	On                  bool
}

type SummaryPage struct {
	From, To   string // YYYY-MM
	Presets    []Preset
	Rows       []SummaryRow // newest first
	Total      SummaryRow
	Avg        *SummaryRow // monthly average of the counted months; nil under two months
	TotalLabel string
	Chart      ChartBars
	Mix        *MixChart // asset mix over the same months as the rows; nil when nothing is counted
}

type PickOpt struct {
	ID, Name string
	Selected bool
}

type PickGroup struct {
	Title string
	Opts  []PickOpt
}

// TLRow is one check-in of an account. Loans use Paid, Interest, Principal and Rate.
type TLRow struct {
	Date                           string
	Value, Change                  int64
	HasChange, Good, Baseline      bool
	Contrib, Expenses, WdIn, WdOut int64
	Paid, Interest, Principal      int64
	Rate                           float64
}

type TimelineAcct struct {
	ID, Name, Kind, Owner string
	Liab, Loan            bool
	Rows                  []TLRow // newest first
	Chart                 ChartLine
}

type TimelinePage struct {
	Picker  []PickGroup
	Sel     *TimelineAcct
	Missing string // why nothing is shown for ?account=
}

// FlowColour is the fixed colour of a money flow (D-039).
func FlowColour(kind string) string { return kindColour[kind] }
