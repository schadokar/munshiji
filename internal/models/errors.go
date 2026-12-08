package models

import "errors"

// Domain errors. Callers wrap them (fmt.Errorf("...: %w", ErrInvalid)) and test with errors.Is.
var (
	ErrNotFound  = errors.New("not found")
	ErrInvalid   = errors.New("invalid")
	ErrConflict  = errors.New("conflict")
	ErrForbidden = errors.New("forbidden")
)
