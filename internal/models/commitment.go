package models

// Commitment is a planned recurring or one-off outflow (D-068): what you intend to pay, not what a check-in recorded.
type Commitment struct {
	ID        ID
	ProfileID ID
	Name      string
	Amount    int64  // minor units of the linked account's currency
	AccountID ID     // "" = none (subscription, bills)
	DueDay    int    // 1-31
	Payment   string // fixed | one-time
	Frequency string // monthly | yearly
	DueMonth  int    // 1-12, yearly only
	DueOn     string // YYYY-MM, one-time only
	Autopay   bool
	Type      string // debt | sip | subscription | bills
	Active    bool
}
