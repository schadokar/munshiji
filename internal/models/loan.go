package models

// LoanRate is one row of the rate history (D-044). Rows are never edited.
type LoanRate struct {
	EffectiveFrom string // YYYY-MM-DD
	AnnualRatePPM int64  // 8.675% = 86750
}

// Loan is a loan account with its terms and rate history (oldest rate first).
type Loan struct {
	Account      Account
	Principal    int64 // sanctioned amount, account currency
	TenureMonths int
	StartOn      string // first EMI date
	EMI          int64  // the bank's figure
	Rates        []LoanRate
}
