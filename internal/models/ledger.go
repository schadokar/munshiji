package models

import "time"

// Account is anything holding a balance (D-029). Nature and Class are copied from the pack kind at creation.
type Account struct {
	ID              ID
	ProfileID       ID
	Name            string
	Kind            string
	Nature          string // asset | liability
	Class           string // cash | investment | loan | receivable
	Currency        Currency
	TagID           ID     // "" = none
	CreditLimit     int64  // credit cards only, account currency; 0 = not set (D-064)
	ParentID        ID     // brokerage for holdings (D-055); "" = none
	CatalogueItemID string // "" = typed by hand, unlinked
	Archived        bool
	CreatedAt       time.Time
	ArchivedAt      time.Time // zero while active
}

// AccountRow is the list read model: the account plus what the UI needs to draw it.
type AccountRow struct {
	Account
	KindLabel string
	TagName   string
	Unlinked  bool // the kind has a catalogue but the account is not linked to an item
	ChildIDs  []ID // accounts in the same list whose parent is this one
}

// LoanTerms are the first-time loan details (D-046). Amounts are minor units; the rate is in ppm (8.675% = 86750).
type LoanTerms struct {
	Principal     int64
	AnnualRatePPM int64
	TenureMonths  int
	StartOn       string // YYYY-MM-DD
	EMI           int64
}

// AssetShare is part of an account's value in one asset class (D-143); an account's shares add up to 10000.
type AssetShare struct {
	AssetClass string // equity | intl_equity | debt | gold | cash
	ShareBP    int64
}
