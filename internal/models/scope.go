package models

import "fmt"

// Scope is the set of profiles a read covers (D-023). It is never empty.
type Scope struct{ ids []ID }

// NewScope rejects an empty set or a blank ID and drops duplicates, keeping order.
func NewScope(ids ...ID) (Scope, error) {
	seen := map[ID]bool{}
	var out []ID
	for _, id := range ids {
		if id == "" {
			return Scope{}, fmt.Errorf("scope: blank profile id: %w", ErrInvalid)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return Scope{}, fmt.Errorf("scope: no profiles: %w", ErrInvalid)
	}
	return Scope{ids: out}, nil
}

// IDs returns a copy of the profile IDs.
func (s Scope) IDs() []ID { return append([]ID(nil), s.ids...) }
