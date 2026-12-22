package fixtures

import (
	"html/template"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

// Goal funds a target from % of members' accounts (D-034). Alloc is in basis points: 5000 = 50%.
type Goal struct {
	ID, Name, Date string // Date is "2027-12" or empty
	Target         int64  // rupees
	Members        []string
	Alloc          map[string]int
	Archived       bool
}

// SeedGoals are the goals of design/ui-06-goals.html, plus one archived.
func SeedGoals() []Goal {
	return []Goal{
		{ID: "home-dp", Name: "Home down payment", Date: "2027-12", Target: 3000000, Members: []string{"self", "spouse"},
			Alloc: map[string]int{"stocks-zerodha": 10000, "axis-bluechip": 5000, "ppfas-flexi": 10000, "kotak-savings": 4000}},
		{ID: "europe", Name: "Europe trip", Date: "2027-06", Target: 500000, Members: []string{"self"},
			Alloc: map[string]int{"axis-bluechip": 2000, "hdfc-savings": 1000}},
		{ID: "emergency", Name: "Emergency fund", Target: 240000, Members: []string{"mom"},
			Alloc: map[string]int{"sbi-fd": 10000, "sbi-savings": 10000}},
		{ID: "wedding-gift", Name: "Wedding gift", Date: "2026-03", Target: 100000, Members: []string{"spouse"},
			Alloc: map[string]int{"kotak-savings": 2000}, Archived: true},
	}
}

var memberColour = map[string]template.CSS{"self": view.OwnerColour(0, 3), "spouse": view.OwnerColour(1, 3), "mom": view.OwnerColour(2, 3)}

// BPText shows basis points as a percent: 5000 -> "50", 1250 -> "12.5".
func BPText(bp int) string { return strconv.FormatFloat(float64(bp)/100, 'f', -1, 64) }

// ParsePct reads "50" or "12.5" (at most 2 decimals, 0-100) as basis points. Empty is 0.
func ParsePct(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	p, ok := ParseAmount(s) // same digits-only rule; paise here means hundredths of a percent
	if !ok || p > 10000 {
		return 0, false
	}
	return int(p), true
}

// Eligible lists the accounts that can fund a goal: members' own cash and investment assets.
// Loans, cards and money lent never appear (D-034, D-047).
func Eligible(accts []Acct, kinds map[string]models.Kind, members map[string]bool) []Acct {
	var out []Acct
	for _, a := range accts {
		k := kinds[a.Kind]
		if members[a.Owner] && !a.Archived && k.Nature == "asset" && (k.Class == "cash" || k.Class == "investment") && k.ID != "brokerage" {
			out = append(out, a)
		}
	}
	return out
}

// OthersBP is the share of an account already used by other active goals.
func OthersBP(goals []Goal, goalID, acctID string) (t int) {
	for _, g := range goals {
		if g.ID != goalID && !g.Archived {
			t += g.Alloc[acctID]
		}
	}
	return
}

func goalInScope(g Goal, scope string) bool {
	for _, m := range g.Members {
		if p, ok := ProfileBySlug(m); ok && (scope == "household" || scope == p.Slug()) {
			return true
		}
	}
	return false
}

func share(v int64, bp int) int64 { return v * int64(bp) / 10000 }

// GoalsPage builds the cards for a scope. today fixes the "months to target" arithmetic.
func GoalsPage(goals []Goal, accts []Acct, kinds map[string]models.Kind, scope string, today time.Time, showArchived bool) view.GoalsPage {
	var pg view.GoalsPage
	for _, g := range goals {
		if !goalInScope(g, scope) {
			continue
		}
		c := goalCard(g, accts, today)
		if g.Archived {
			pg.Archived = append(pg.Archived, c)
		} else {
			pg.Cards = append(pg.Cards, c)
		}
	}
	pg.ArchivedCount, pg.ShowArchived = len(pg.Archived), showArchived
	if len(pg.Cards) > 0 {
		sum := summaryCard(pg.Cards, goals, accts, kinds, scope, today)
		pg.Summary = &sum
	}
	return pg
}

// summaryCard mirrors goal.Summary (D-129); cards are the active goals in scope, in order.
func summaryCard(cards []view.GoalCard, goals []Goal, accts []Acct, kinds map[string]models.Kind, scope string, today time.Time) view.GoalSummaryCard {
	c := view.GoalSummaryCard{Goals: len(cards)}
	var active []Goal
	for _, g := range goals {
		if !g.Archived && goalInScope(g, scope) {
			active = append(active, g)
		}
	}
	for i, k := range cards {
		c.Funded += min(k.Value, k.Target)
		c.Target += k.Target
		c.PerMonth += k.PerMonth
		if t, err := time.Parse("2006-01", active[i].Date); err != nil {
			c.NoDate++
		} else if monthKey(t) < monthKey(today) {
			c.Past++
		}
		if k.Shared {
			c.Shared++
		}
	}
	c.Pct = int(math.Round(float64(c.Funded) * 100 / float64(c.Target)))
	in := map[string]bool{}
	for _, p := range ActiveProfiles() {
		in[p.Slug()] = scope == "household" || scope == p.Slug()
	}
	for _, a := range Eligible(accts, kinds, in) {
		c.Unallocated += share(a.Value, 10000-OthersBP(goals, "", a.ID))
	}
	return c.Finish()
}

func goalCard(g Goal, accts []Acct, today time.Time) view.GoalCard {
	target := paise(g.Target)
	c := view.GoalCard{ID: g.ID, Name: g.Name, Target: target}
	if t, err := time.Parse("2006-01", g.Date); err == nil {
		c.Date = t.Format("Jan 2006")
	}
	byMember := map[string]int64{}
	for _, a := range accts { // account order keeps the card stable
		if bp, ok := g.Alloc[a.ID]; ok {
			amt := share(a.Value, bp)
			c.Value += amt
			byMember[a.Owner] += amt
			owner, _ := ProfileBySlug(a.Owner)
			c.Allocs = append(c.Allocs, view.GoalAlloc{Name: a.Name, Owner: owner.Name, Pct: BPText(bp), Amount: amt, Colour: memberColour[a.Owner]})
			c.AllocTotal += amt
		}
	}
	c.Pct = int(math.Min(100, math.Round(float64(c.Value)*100/float64(target))))
	c.Done = c.Value >= target
	for _, m := range g.Members {
		p, ok := ProfileBySlug(m)
		if !ok {
			continue
		}
		c.Chips = append(c.Chips, view.GoalChip{Name: p.Name, Colour: memberColour[m], Amount: byMember[m]})
	}
	c.Bar = []view.BarSeg{{Colour: view.BandColour(c.Pct, c.Done), Width: strconv.FormatFloat(math.Min(100, float64(c.Value)*100/float64(target)), 'f', 1, 64)}}
	c.Shared = len(c.Chips) > 1
	switch left := target - c.Value; {
	case c.Done:
	case c.Date == "":
		c.Pace, c.Left = "nodate", left
	default:
		t, _ := time.Parse("2006-01", g.Date)
		c.Months = monthKey(t) - monthKey(today)
		c.Left = left
		if c.Months <= 0 {
			c.Pace = "passed"
		} else {
			c.Pace, c.PerMonth = "ok", left/int64(c.Months)
		}
	}
	return c
}

// GoalValues turns a goal into form values, the way the drawer would have posted them.
func GoalValues(g Goal) url.Values {
	v := url.Values{"id": {g.ID}, "name": {g.Name}, "target": {amountText(paise(g.Target))}, "date": {g.Date}, "member": g.Members,
		"prev": {strings.Join(g.Members, ",")}}
	for id, bp := range g.Alloc {
		v.Set("pct."+id, BPText(bp))
	}
	return v
}

// GoalDrawer builds the drawer from form values. A row is "over" when this goal's % plus what
// other active goals use passes 100.
func GoalDrawer(goals []Goal, accts []Acct, kinds map[string]models.Kind, v url.Values, errs map[string]string, household bool) view.GoalDrawer {
	d := view.GoalDrawer{ID: v.Get("id"), Title: "New goal", Name: v.Get("name"), Target: v.Get("target"), Date: v.Get("date"), Errors: errs}
	on := map[string]bool{}
	for _, m := range v["member"] {
		on[m] = true
	}
	var cur []string
	for _, p := range ActiveProfiles() {
		d.Members = append(d.Members, view.MemberOpt{Slug: p.Slug(), Name: p.Name, Colour: memberColour[p.Slug()], On: on[p.Slug()]})
		if on[p.Slug()] {
			cur = append(cur, p.Slug())
		}
	}
	d.Prev = strings.Join(cur, ",")
	if d.ID != "" {
		d.Title = "Edit goal"
		for _, g := range goals {
			if g.ID == d.ID {
				d.Archived = g.Archived
			}
		}
	}
	var funded int64
	var over []string
	for _, a := range Eligible(accts, kinds, on) {
		owner, _ := ProfileBySlug(a.Owner)
		mine, _ := ParsePct(v.Get("pct." + a.ID))
		others := OthersBP(goals, d.ID, a.ID)
		if !v.Has("pct." + a.ID) { // not in the goal yet: offered in the dropdown
			who := ""
			if household {
				who = owner.Name
			}
			opt := view.NewAddOpt(a.ID, a.Name, who, BPText(others), a.Value)
			if others >= 10000 {
				d.Full = append(d.Full, opt)
			} else {
				d.Add = append(d.Add, opt)
			}
			continue
		}
		r := view.AllocRow{ID: a.ID, Name: a.Name, Owner: owner.Name, Value: a.Value, Mine: v.Get("pct." + a.ID), Others: BPText(others),
			Free: BPText(max(0, 10000-others)), OthersPct: min(100, others/100), MinePct: min(100-min(100, others/100), mine/100)}
		if r.Over = others+mine > 10000; r.Over {
			r.OverBy = BPText(others + mine - 10000)
			over = append(over, a.Name)
		}
		funded += share(a.Value, mine)
		d.Rows = append(d.Rows, r)
	}
	// dropped allocations: someone was just unticked while their accounts had a %
	if prev := v.Get("prev"); prev != "" {
		var names []string
		count := 0
		for _, m := range strings.Split(prev, ",") {
			if on[m] {
				continue
			}
			n := 0
			for _, a := range accts {
				if bp, _ := ParsePct(v.Get("pct." + a.ID)); a.Owner == m && bp > 0 {
					n++
				}
			}
			if p, ok := ProfileBySlug(m); ok && n > 0 {
				names, count = append(names, p.Name), count+n
			}
		}
		if count > 0 {
			d.DroppedText = strings.Join(names, ", ") + ": " + strconv.Itoa(count) + " funding share(s) will be removed when you save."
		}
	}
	t, _ := ParseAmount(v.Get("target"))
	d.Summary = view.GoalSummary{Funded: funded, Target: t, OverText: strings.Join(over, ", ")}
	if t > 0 {
		d.Summary.Pct = int(math.Round(float64(funded) * 100 / float64(t)))
	}
	return d
}
