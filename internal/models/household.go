package models

import "time"

// Profile is whose money it is (D-007). Archived profiles are out of the Household Scope (D-042).
type Profile struct {
	ID          ID
	Name        string
	Archived    bool
	ArchivedAt  time.Time // zero while active
	InHousehold bool      // false: left out of the Household Scope (D-141)
}

// Tag is a user-managed label for accounts (D-029).
type Tag struct {
	ID       ID
	Name     string
	Archived bool
}
