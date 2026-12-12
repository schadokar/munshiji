package models

import "time"

// Login is who signs in (D-021). Exactly one login is the owner.
type Login struct {
	ID           ID
	Username     string // lowercase
	PasswordHash string // argon2id PHC string
	IsOwner      bool
	CreatedAt    time.Time
}

// Session is a signed-in browser. Only the sha256 of its token is stored.
type Session struct {
	TokenHash  string
	LoginID    ID
	LastSeenAt time.Time
	CreatedAt  time.Time
}
