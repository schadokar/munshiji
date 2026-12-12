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
	Transactions  []Transaction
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

// Contribution is money put into an investment account or paid to a loan (EMI), in that account's currency.
type Contribution struct {
	AccountID ID
	Amount    int64
}

// FXRate: 1 unit of Currency = RateMicros / 1e6 base units.
type FXRate struct {
	Currency   Currency
	RateMicros int64
}

// Transaction is an expense (To empty, with a category) or a withdrawal (investment/loan -> own cash account).
// Each amount is in its own account's currency; an empty account means the outside world.
type Transaction struct {
	ID            ID
	FromAccountID ID
	ToAccountID   ID
	FromAmount    int64
	ToAmount      int64
	CategoryID    ID
	Note          string
}
