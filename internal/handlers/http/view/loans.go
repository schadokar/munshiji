package view

import "time"

type LoanItem struct {
	ID, Name, Owner, Icon string
	Outstanding           int64
	Sanctioned            int64
	Pct                   int
	Selected              bool
}

// LoanRow is one check-in of a loan. Interest = EMI paid − drop in outstanding (D-033).
type LoanRow struct {
	Date                                   time.Time
	Paid, Interest, Principal, Outstanding int64
	InterestPct                            int
	Rate                                   float64
	Prepaid                                int64 // the part of Paid above the EMI
	Baseline                               bool
}

type RateRow struct {
	Pct     float64
	From    time.Time
	Current bool
}

// LoanDetail is the right-hand side of the Loans page (D-050). Money is in paise.
type LoanDetail struct {
	ID, Name, Owner              string
	Outstanding, EMI             int64
	Rate                         float64
	Payoff                       string
	EMIsLeft                     int
	InterestLeft                 int64
	ProjectionError              string // set instead of the payoff figures
	Expected, Gap                int64
	OnSchedule                   bool
	Prepaid                      int64 // total prepayments, with the month of the first
	PrepaidMonth                 string
	GapRest                      int64 // |gap| beyond the prepayments: less interest and drift
	Rows                         []LoanRow
	Rates                        []RateRow
	Principal                    int64
	Tenure                       int
	Start                        time.Time
	AssetPrice, DownPayment, Fee int64 // optional records (D-127); 0 = none
	DownDate                     time.Time
}

// LoansTotal is what the Scope still owes and pays a month, in base currency (D-140).
type LoansTotal struct {
	Outstanding, EMI int64
	LeftOut          int // loans with no rate to base yet
}

type LoansPage struct {
	Total *LoansTotal // nil without loans
	Items []LoanItem
	Sel   *LoanDetail // nil when the Scope has no loans
}

// RateDrawer is the "Change rate" drawer.
type RateDrawer struct {
	LoanID, LoanName, Rate, Date string
	Errors                       map[string]string
}
