package view

import "html/template"

type GoalAlloc struct {
	Name, Owner, Pct string
	Amount           int64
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
	Bar            []BarSeg
	Pace           string
	Left, PerMonth int64
	Months         int
	Chips          []GoalChip
	Allocs         []GoalAlloc
}

type GoalsPage struct {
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

type GoalSummary struct {
	Funded, Target int64
	Pct            int
	OverText       string // account names over 100%, empty when fine
}

type GoalDrawer struct {
	ID, Title, Name, Target, Date, Prev, DroppedText string
	Members                                          []MemberOpt
	Rows                                             []AllocRow
	Summary                                          GoalSummary
	Errors                                           map[string]string
	Archived                                         bool
}
