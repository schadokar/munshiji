package models

// Goal claims a share of real accounts (D-034). It holds no money itself.
type Goal struct {
	ID           ID
	Name         string
	TargetAmount int64  // base currency, minor units
	TargetOn     string // YYYY-MM-DD, optional
	Milestone    int64  // base currency, minor units; 0 = none (D-069)
	Archived     bool
	Members      []ID // profiles; 1 = personal, 2+ = shared
	Allocations  []Allocation
}

// Allocation is a share of one account, in basis points (10000 = 100%).
type Allocation struct {
	AccountID ID
	ShareBP   int64
}
