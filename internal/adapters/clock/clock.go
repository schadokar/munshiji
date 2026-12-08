// Package clock has the models.Clock implementations.
package clock

import "time"

// System is the real clock.
type System struct{}

func (System) Now() time.Time { return time.Now() }

// Fake is a settable clock for tests.
type Fake struct{ now time.Time }

func NewFake(t time.Time) *Fake { return &Fake{now: t} }

func (f *Fake) Now() time.Time          { return f.now }
func (f *Fake) Advance(d time.Duration) { f.now = f.now.Add(d) }
