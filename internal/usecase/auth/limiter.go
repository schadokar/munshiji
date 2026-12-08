package auth

import (
	"sync"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

const (
	maxFailures = 5
	window      = time.Minute
	sweepAbove  = 1000 // map size that triggers a sweep of expired entries
)

// limiter counts failed logins per username in memory (C-3, D-028). A restart resets it.
type limiter struct {
	clock models.Clock
	mu    sync.Mutex
	fails map[string][]time.Time
}

func newLimiter(c models.Clock) *limiter { return &limiter{clock: c, fails: map[string][]time.Time{}} }

// recent drops failures older than the window and returns the rest. Caller holds mu.
func (l *limiter) recent(user string) []time.Time {
	cut := l.clock.Now().Add(-window)
	var keep []time.Time
	for _, t := range l.fails[user] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.fails, user)
	} else {
		l.fails[user] = keep
	}
	return keep
}

// reserve checks the limit and records the attempt in one locked step, so parallel
// requests cannot all pass before the slow password check finishes. A blocked attempt
// is not recorded. Call reset on success.
func (l *limiter) reserve(user string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.fails) > sweepAbove { // junk usernames must not grow the map forever
		for u := range l.fails {
			l.recent(u)
		}
	}
	r := l.recent(user)
	if len(r) >= maxFailures {
		return false
	}
	l.fails[user] = append(r, l.clock.Now())
	return true
}

func (l *limiter) reset(user string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, user)
}
