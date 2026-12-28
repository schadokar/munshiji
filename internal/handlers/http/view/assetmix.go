package view

// ClassColour is the colour of each asset class on the Dashboard and Reports (D-143); defined once, used by both.
var ClassColour = map[string]string{
	"equity": "#4f46e5", "intl_equity": "#38bdf8", "debt": "#a78bfa", "gold": "#fbbf24", "cash": "#2dd4bf", "unclassified": "#a1a1aa",
}

// MixHolding is one account inside a slice. SetClass offers the "Set class" link (Unclassified accounts that can take a class).
type MixHolding struct {
	ID, Name string
	Value    int64
	SetClass bool
}

// MixSlice is one asset class on the Dashboard; Pct is of the counted total.
type MixSlice struct {
	Class, Name, Colour string
	Total, Pct          int64
	Holdings            []MixHolding
}

// MixPoint is a donut slice's JSON.
type MixPoint struct {
	Name   string `json:"name"`
	Value  int64  `json:"value"`
	Colour string `json:"colour"`
	Class  string `json:"class"`
}

// AssetMixCard is the Dashboard card: only the non-zero slices, in fixed order. Nil when nothing is counted.
type AssetMixCard struct {
	Slices  []MixSlice
	Donut   []MixPoint
	LeftOut int
}

// MixChart is the Reports stacked chart: one series per class, one point per month of the range.
type MixChart struct {
	Labels []string      `json:"labels"`
	Series []ChartSeries `json:"series"`
}
