package view

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
)

// OwnerColour is profile i of n (household order) as one blue from dark to light, so a person keeps a shade on every page (D-080).
func OwnerColour(i, n int) template.CSS {
	l := 45
	if n > 1 {
		l = 30 + (40*i*2+(n-1))/(2*(n-1)) // 30 + 40*i/(n-1), rounded
	}
	return template.CSS(fmt.Sprintf("hsl(217 70%% %d%%)", l))
}

// BandColour colours a goal's bar by progress: under 34% orange, 34-66% yellow, 67% and achieved green.
func BandColour(pct int, done bool) template.CSS {
	switch {
	case pct < 34 && !done:
		return "var(--loans)"
	case pct < 67 && !done:
		return "var(--warn)"
	}
	return "var(--income)"
}

type GoalAlloc struct {
	Name, Owner, Pct string
	Amount           int64
	Colour           template.CSS // the owner's colour
}

type GoalChip struct {
	Name   string
	Colour template.CSS
	Amount int64
}

type BarSeg struct {
	Colour template.CSS
	Width  string
}

// GoalCard is one goal (D-051). Pace is "" (achieved), "nodate", "passed" or "ok". Money is in paise.
type GoalCard struct {
	ID, Name, Date string
	Value, Target  int64
	Pct            int
	Done, Shared   bool
	MilestonePct   string // marker position on the bar, "" without a milestone
	MilestoneHit   bool
	Bar            []BarSeg
	Pace           string
	Left, PerMonth int64
	AllocTotal     int64 // sum of the linked accounts' amounts
	Months         int
	Chips          []GoalChip
	Allocs         []GoalAlloc
}

// GoalSummaryCard is the card above the goal cards (D-129). Fill the numbers, then call Finish.
type GoalSummaryCard struct {
	Funded, Target, PerMonth, Unallocated int64
	Pct, NoDate, Past, Goals, Shared      int
	Colour                                template.CSS
	Width, Note                           string // bar width, and what the Needed / mo figure leaves out
}

func (c GoalSummaryCard) Finish() GoalSummaryCard {
	c.Colour = BandColour(c.Pct, c.Funded >= c.Target)
	c.Width = strconv.FormatFloat(math.Min(100, float64(c.Funded)*100/float64(max(c.Target, 1))), 'f', 1, 64)
	var parts []string
	if c.NoDate > 0 {
		parts = append(parts, fmt.Sprintf("%d %s without date", c.NoDate, plural(c.NoDate, "goal")))
	}
	if c.Past > 0 {
		parts = append(parts, fmt.Sprintf("%d past date", c.Past))
	}
	if len(parts) > 0 {
		c.Note = strings.Join(parts, ", ") + " not included"
	}
	return c
}

func plural(n int, w string) string {
	if n == 1 {
		return w
	}
	return w + "s"
}

type GoalsPage struct {
	Summary         *GoalSummaryCard // nil without active goals
	Cards, Archived []GoalCard
	ArchivedCount   int
	ShowArchived    bool
}

type MemberOpt struct {
	Slug, Name string
	Colour     template.CSS
	On         bool
}

// AllocRow is one eligible account in the drawer, with the share other active goals already use.
type AllocRow struct {
	ID, Name, Owner, Mine, Others, Free, OverBy string
	Value                                       int64
	OthersPct, MinePct                          int // for the bar, 0-100
	Over                                        bool
}

// AddOpt is one entry of the drawer's "Add account" dropdown.
type AddOpt struct{ ID, Text string }

// NewAddOpt words an option "Name · ₹value · x% used by others", plus the owner in the Household Scope (owner "" otherwise).
func NewAddOpt(id, name, owner, usedText string, value int64) AddOpt {
	t := name + " · " + inrShort(value) + " · " + usedText + "% used by others"
	if owner != "" {
		t += " · " + owner
	}
	return AddOpt{ID: id, Text: t}
}

type GoalSummary struct {
	Funded, Target int64
	Pct            int
	OverText       string // account names over 100%, empty when fine
}

type GoalDrawer struct {
	ID, Title, Name, Target, Milestone, Date, Prev, DroppedText string
	Members                                                     []MemberOpt
	Rows                                                        []AllocRow
	Add, Full                                                   []AddOpt // accounts not yet in the goal; Full are 100% used by other goals
	Summary                                                     GoalSummary
	Errors                                                      map[string]string
	Archived                                                    bool
}
