package models

// Profile is whose money it is (D-007). Archived profiles are out of the Household Scope (D-042).
type Profile struct {
	ID       ID
	Name     string
	Archived bool
}

// Tag is a user-managed label for accounts (D-029).
type Tag struct {
	ID       ID
	Name     string
	Archived bool
}
