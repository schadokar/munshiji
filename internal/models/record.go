package models

// Entry is one optional record on an account (D-127): a buy or sell, a down payment, a fee or the asset price.
// It never feeds totals. Zero Quantity or UnitPrice means not given.
type Entry struct {
	ID        ID
	AccountID ID
	OnDate    string // YYYY-MM-DD; "" for asset_price and fee
	Type      string // buy | sell | down_payment | fee | asset_price
	Amount    int64  // minor units
	Quantity  int64  // x1000: 10 g = 10000
	UnitPrice int64  // minor units
	Note      string
}
