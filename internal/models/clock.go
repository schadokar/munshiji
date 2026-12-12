package models

import "time"

// Clock is the time port (D-024); a fake is used in tests.
type Clock interface {
	Now() time.Time
}
