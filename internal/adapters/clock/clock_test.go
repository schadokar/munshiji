package clock

import (
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

var (
	_ models.Clock = System{}
	_ models.Clock = (*Fake)(nil)
)

func TestFake_T1_09(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f := NewFake(start)
	if !f.Now().Equal(start) {
		t.Fatalf("now = %v", f.Now())
	}
	f.Advance(time.Minute)
	if !f.Now().Equal(start.Add(time.Minute)) {
		t.Fatalf("after advance = %v", f.Now())
	}
}
