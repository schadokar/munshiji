package models

// Checkin is one monthly sitting for one profile (D-025, D-040). Balances are in each
// account's currency (liabilities as the positive amount owed); income lines are in base currency.
type Checkin struct {
	ID            ID
	ProfileID     ID
	CheckedOn     string // YYYY-MM-DD
	Note          string
	Balances      []CheckinBalance
	Income        []IncomeLine
	Contributions []Contribution
	FXRates       []FXRate
	// Transactions: stored, the profile's rows dated in this check-in's period (D-083). On save, the rows to
	// write (new, or existing by ID); nothing else is touched except RemovedTransactions.
	Transactions        []Transaction
	RemovedTransactions []ID // save only: rows the form listed and the user removed
}

type CheckinBalance struct {
	AccountID ID
	Amount    int64
	Invested  *int64 // cost basis for an asset, display only (D-064); nil = not tracked
}

type IncomeLine struct {
	CategoryID ID
	Amount     int64
}

// Contribution is one dated entry of money put into an investment account or paid to a loan (EMI), in that
// account's currency. An account can have several per check-in (D-084); figures use their sum.
type Contribution struct {
	ID        ID
	AccountID ID
	Amount    int64
	PaidOn    string // YYYY-MM-DD, not after the check-in date
	Sip       bool   // prefill only, never stored: the entry came from a sip commitment (D-082)
}

// FXRate: 1 unit of Currency = RateMicros / 1e6 base units.
type FXRate struct {
	Currency   Currency
	RateMicros int64
}

// Transaction is an expense (To empty, with a category) or a withdrawal (investment/loan -> own cash account).
// Each amount is in its own account's currency; an empty account means the outside world.
// A transaction has its own profile and date (D-083); the check-in whose period holds the date counts it.
type Transaction struct {
	ID            ID
	ProfileID     ID
	OccurredOn    string // YYYY-MM-DD
	FromAccountID ID
	ToAccountID   ID
	FromAmount    int64
	ToAmount      int64
	CategoryID    ID
	Note          string
}
