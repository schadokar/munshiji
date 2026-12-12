package models

import "github.com/oklog/ulid/v2"

// ID is a ULID in text form (C-1).
type ID string

// NewID returns a new ULID. ulid.Make is monotonic and safe for concurrent use,
// so IDs made in order also sort in order.
func NewID() ID { return ID(ulid.Make().String()) }
