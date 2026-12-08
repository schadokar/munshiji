package view

// SummaryRow is one month of the monthly summary, in paise. Untracked excludes loan interest
// (D-058), and spent includes it. A month with no check-in in the Scope has HasData false.
type SummaryRow struct {
	Month, MissingText                                       string
	HasData                                                  bool
	Income, Spent, Tracked, Untracked, Interest, Withdrawals int64
	Invested, Principal, Cash                                int64
	SpentPct, InvPct, PrinPct                                int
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
	Max      int64         `json:"max"`
	Interval int64         `json:"interval"`
}

type ChartLine struct {
	Labels []string `json:"labels"`
	Values []int64  `json:"values"`
}

type SummaryPage struct {
	From, To   string       // YYYY-MM
	Rows       []SummaryRow // newest first
	Total      SummaryRow
	TotalLabel string
	Chart      ChartBars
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
