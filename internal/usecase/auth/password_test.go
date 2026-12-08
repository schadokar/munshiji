package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/adapters/clock"
	"github.com/schadokar/munshiji/internal/models"
)

func TestHash_T3_04_PHCWithC7Params(t *testing.T) {
	h, err := hashPassword("correct-horse-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=4$") || strings.Contains(h, "correct-horse") {
		t.Fatalf("hash = %s", h)
	}
	if !verifyPassword(h, "correct-horse-1") || verifyPassword(h, "wrong-horse-1") {
		t.Fatal("verify")
	}
	h2, _ := hashPassword("correct-horse-1")
	if h == h2 {
		t.Fatal("salt not random")
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=x,t=3,p=4$AAAA$AAAA"} {
		if verifyPassword(bad, "x") {
			t.Fatalf("malformed hash %q verified", bad)
		}
	}
}

func TestValidate(t *testing.T) {
	if _, err := normalizeUsername("  Maya.K_1-x "); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"ab", strings.Repeat("a", 33), "has space", "ünï", ""} {
		if _, err := normalizeUsername(u); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("username %q: %v", u, err)
		}
	}
	for _, p := range []string{strings.Repeat("a", MinPasswordLen-1), strings.Repeat("a", 129)} {
		if err := checkPassword(p); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("password len %d: %v", len(p), err)
		}
	}
	if checkPassword(strings.Repeat("a", MinPasswordLen)) != nil || checkPassword(strings.Repeat("a", 128)) != nil {
		t.Error("valid length rejected")
	}
}

func TestLimiter_T3_06_T3_07(t *testing.T) {
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	l := newLimiter(clk)
	for i := 0; i < 5; i++ {
		if !l.reserve("maya") {
			t.Fatalf("blocked at %d", i)
		}
	}
	if l.reserve("maya") {
		t.Fatal("6th attempt allowed")
	}
	if !l.reserve("raj") {
		t.Fatal("other username blocked")
	}
	clk.Advance(59 * time.Second)
	if l.reserve("maya") {
		t.Fatal("allowed before the minute is up")
	}
	clk.Advance(time.Second)
	if !l.reserve("maya") {
		t.Fatal("still blocked after a minute")
	}
	l.reset("maya")
	for i := 0; i < 5; i++ {
		if !l.reserve("maya") {
			t.Fatal("success did not reset the count")
		}
	}
}

func TestLimiter_SweepsExpiredEntries(t *testing.T) {
	clk := clock.NewFake(time.Unix(1_000_000, 0))
	l := newLimiter(clk)
	for i := 0; i < 1500; i++ {
		l.reserve(fmt.Sprintf("junk%d", i))
	}
	clk.Advance(time.Minute)
	l.reserve("maya")
	if n := len(l.fails); n != 1 {
		t.Fatalf("map has %d keys after the sweep, want 1", n)
	}
}
