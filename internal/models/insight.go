package models

// Assumptions are the household's editable insight targets (D-130).
type Assumptions struct {
	EmergencyMonthsMin   int64
	EmergencyMonthsIdeal int64
	EMIIncomeMaxBP       int64
	SavingsRateMinBP     int64
	DebtAssetsMaxBP      int64
	InflationPPM         int64
	ExpectedReturnPPM    int64
}

// Ratio is one discipline ratio against its target. Value and Target are basis points of income or assets,
// except emergency cover, which is tenths of a month. Empty means there was nothing to divide by; Reason says why.
type Ratio struct {
	Value  int64
	Target int64
	OK     bool
	Ideal  bool // emergency cover only: at or above the ideal months
	Empty  bool
	Reason string
	// Part ÷ Whole is what the value was worked out from, in minor units (savings and EMI: Whole is income; cover: Whole is monthly essentials).
	Part, Whole int64
	Count       int // emergency cover only: picked accounts
}

// Change is a move between two net worth points. BP is 0 when the earlier point is not above zero.
type Change struct {
	Minor int64
	BP    int64
	OK    bool // false: no earlier point to compare with
}

// Growth is read from the net worth series. CAGR is a fraction (0.5 = 50%) and only meaningful when HasCAGR (history of 12 months or more).
type Growth struct {
	MoM, YoY       Change
	CAGR           float64
	HasCAGR        bool
	AvgMonthlyGain int64 // over the last 12 months, or the whole history when shorter; rounded to the rupee
}

// Insights is the Scope's ratios and growth. Essentials (monthly) and AvgIncome are kept for the future-needs step.
type Insights struct {
	Essentials, AvgIncome, AvgSaved                    int64
	EmergencyCover, EMIIncome, SavingsRate, DebtAssets Ratio
	Growth                                             Growth
	Projection                                         Projection
	Future                                             []FutureNeed
}

// Projection bases.
const (
	BasisCAGR    = "cagr"
	BasisSavings = "savings"
)

// Point is net worth (minor units) in a month "2006-01".
type Point struct {
	Month string
	Minor int64
}

// Marker is a net worth target. Reached: already passed. Otherwise Months is the ETA (0 when none) and Month the month it lands in.
type Marker struct {
	Target  int64
	Reached bool
	Months  int
	Month   string
}

// Projection is the actual net worth followed by the path (D-130, D-132). Basis is BasisCAGR, or BasisSavings under 12 months of history. NoETA: no unreached marker gets an ETA.
type Projection struct {
	Basis         string
	History, Path []Point
	Markers       []Marker
	NoETA         bool
}

// FutureNeed is today's essentials (Years 0) or their inflated cost, with the emergency fund they call for.
type FutureNeed struct {
	Years                                    int
	Essentials, EmergencyMin, EmergencyIdeal int64
}
