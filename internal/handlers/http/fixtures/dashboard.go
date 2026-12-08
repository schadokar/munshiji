package fixtures

import (
	"math"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

// LatestMonth is the newest month with check-ins; the dashboard's › stops here.
var LatestMonth = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// pm is one profile's check-in, in rupees. Added to cash is worked out, never stored,
// so the D-057 identity holds by construction.
type pm struct {
	day, id                                  string
	sources, tracked                         map[string]int64
	untracked, interest, invested, principal int64
}

type lines = map[string]int64

var sourceOrder = []string{"Salary", "Side income", "Interest & dividends"}
var trackedOrder = []string{"Rent", "Groceries", "Utilities", "Other tracked"}

// month key -> profile slug -> check-in. Mom has no November check-in; Aug is the
// "negative spending" case (an FD matured with no withdrawal recorded, D-035).
var months = map[string]map[string]pm{
	"2026-11": {
		"self": {"30 Nov", "ci-self-nov", lines{"Salary": 210000, "Interest & dividends": 3200},
			lines{"Rent": 35000, "Groceries": 14500, "Utilities": 3200, "Other tracked": 6800}, 27800, 17759, 52500, 24341},
		"spouse": {"28 Nov", "ci-spouse-nov", lines{"Salary": 90000, "Side income": 21200, "Interest & dividends": 6800},
			lines{"Groceries": 4000, "Utilities": 5800, "Other tracked": 15200}, 37100, 0, 35000, 0},
	},
	"2026-10": {
		"self": {"31 Oct", "ci-self-oct", lines{"Salary": 210000},
			lines{"Rent": 35000, "Groceries": 13900, "Other tracked": 11700}, 19900, 17900, 45000, 24200},
		"spouse": {"30 Oct", "ci-spouse-oct", lines{"Salary": 90000, "Side income": 10000},
			lines{"Groceries": 20000, "Utilities": 8000, "Other tracked": 30000}, 25700, 0, 22500, 0},
		"mom": {"31 Oct", "ci-mom-oct", lines{"Salary": 20000, "Interest & dividends": 9000},
			lines{"Groceries": 9000, "Other tracked": 3400}, 8600, 0, 5000, 0},
	},
	"2026-08": {
		"self": {"31 Aug", "ci-self-aug", lines{"Salary": 150000},
			lines{"Rent": 35000, "Groceries": 7000}, -92000, 0, 10000, 0},
	},
}

type netWorth struct {
	assets, liabilities int64     // rupees
	lakh                []float64 // 12 months, last point replaced by assets - liabilities
	note                string
}

var netWorths = map[string]netWorth{
	"household": {3708700, 3168324, []float64{7.4, 7.6, 7.7, 7.9, 8.2, 8.4, 8.6, 8.8, 9.0, 9.3, 9.9}, "incl. new Car loan ₹6.4L"},
	"self":      {3140000, 2512400, []float64{6.9, 7.0, 7.1, 7.2, 7.5, 7.6, 7.7, 7.8, 7.9, 8.1, 8.4}, ""},
	"spouse":    {568700, 655924, []float64{0.5, 0.6, 0.6, 0.7, 0.7, 0.8, 0.9, 1.0, 1.1, 1.2, 1.5}, "incl. new Car loan ₹6.4L"},
	"mom":       {245000, 0, []float64{2.2, 2.2, 2.25, 2.25, 2.3, 2.3, 2.35, 2.35, 2.4, 2.4, 2.4}, ""},
}

type goal struct {
	name, date string
	current    int64 // rupees
	target     int64
	members    []string
}

var goals = []goal{
	{"Home down payment", "Dec 2027", 970000, 3000000, []string{"Self", "Spouse"}},
	{"Europe trip", "Jun 2027", 140000, 500000, []string{"Self"}},
	{"Emergency fund", "", 250000, 240000, []string{"Mom"}},
}

func paise(rupees int64) int64 { return rupees * 100 }

func sum(m lines) (t int64) {
	for _, v := range m {
		t += v
	}
	return
}

// totals is one scope-month rolled up from the profiles' check-ins.
type totals struct {
	sources, tracked                         lines
	untracked, interest, invested, principal int64
	income, spent, toCash                    int64
	notes                                    []string
	missing                                  []Profile
	negativeID, firstID                      string
}

func rollup(scope string, month time.Time) (t totals, any bool) {
	t.sources, t.tracked = lines{}, lines{}
	for _, p := range ActiveProfiles() {
		if scope != "household" && scope != p.Slug() {
			continue
		}
		c, ok := months[month.Format("2006-01")][p.Slug()]
		if !ok {
			t.missing = append(t.missing, p)
			continue
		}
		any = true
		for k, v := range c.sources {
			t.sources[k] += v
		}
		for k, v := range c.tracked {
			t.tracked[k] += v
		}
		t.untracked += c.untracked
		t.interest += c.interest
		t.invested += c.invested
		t.principal += c.principal
		t.notes = append(t.notes, p.Name+" "+c.day)
		if t.firstID == "" {
			t.firstID = c.id
		}
		if sum(c.tracked)+c.untracked+c.interest < 0 && t.negativeID == "" {
			t.negativeID = c.id
		}
	}
	t.income = sum(t.sources)
	t.spent = sum(t.tracked) + t.untracked + t.interest
	t.toCash = t.income - t.spent - t.invested - t.principal
	return
}

// Dashboard builds the dashboard for a scope slug and month.
func Dashboard(scope string, month time.Time) view.DashboardPage {
	pg := view.DashboardPage{Month: month.Format("Jan 2006"),
		PrevHref: "/?month=" + month.AddDate(0, -1, 0).Format("2006-01")}
	if month.Before(LatestMonth) {
		pg.NextHref = "/?month=" + month.AddDate(0, 1, 0).Format("2006-01")
	}
	t, any := rollup(scope, month)
	for _, p := range t.missing {
		pg.Due = append(pg.Due, view.DueChip{Name: p.Name, Href: "/checkins/new?profile=" + p.Slug()})
		t.notes = append(t.notes, p.Name+": no check-in yet")
	}
	pg.HasData = any
	pg.FunnelNote = strings.Join(t.notes, " · ")
	if any {
		fillMonth(&pg, scope, month, t)
	}
	fillNetWorth(&pg, scope)
	fillGoals(&pg, scope)
	return pg
}

func fillMonth(pg *view.DashboardPage, scope string, month time.Time, t totals) {
	prev, hasPrev := rollup(scope, month.AddDate(0, -1, 0))
	vs := month.AddDate(0, -1, 0).Format("Jan")
	kpi := func(label, colour string, cur, before int64, higherGood bool) view.KPI {
		k := view.KPI{Label: label, Colour: colour, Paise: paise(cur)}
		if hasPrev {
			k.Delta, k.DeltaClass = view.Delta(paise(cur), paise(before), higherGood, vs)
		}
		return k
	}
	pg.KPIs = []view.KPI{
		kpi("Income", "income", t.income, prev.income, true),
		kpi("Spent", "spending", t.spent, prev.spent, false),
		kpi("Invested", "invested", t.invested, prev.invested, true),
	}
	if t.income > 0 {
		pg.SavingsRate = int(math.Round(float64(t.invested+t.principal+t.toCash) * 100 / float64(t.income)))
	}

	var src []view.Line
	for _, n := range sourceOrder {
		if t.sources[n] != 0 {
			src = append(src, view.Line{Name: n, Paise: paise(t.sources[n])})
		}
	}
	var sinks []view.FlowLine
	for _, n := range trackedOrder {
		if t.tracked[n] != 0 {
			sinks = append(sinks, view.FlowLine{Name: n, Paise: paise(t.tracked[n]), Kind: "spending"})
		}
	}
	for _, f := range []struct {
		name string
		v    int64
		kind string
	}{{"Untracked", t.untracked, "untracked"}, {"Loan interest", t.interest, "loans"},
		{"Invested", t.invested, "invested"}, {"Loan principal repaid", t.principal, "loans"}, {"Added to cash", t.toCash, "cash"}} {
		if f.v != 0 {
			sinks = append(sinks, view.FlowLine{Name: f.name, Paise: paise(f.v), Kind: f.kind})
		}
	}
	pg.Sankey, pg.Warning = view.BuildSankey(src, sinks)
	if pg.Warning != "" {
		id := t.negativeID
		if id == "" {
			id = t.firstID
		}
		pg.WarningHref = "/checkins/" + id
	}
}

func fillNetWorth(pg *view.DashboardPage, scope string) {
	nw := netWorths[scope]
	pg.Assets, pg.Liabilities, pg.NWNote = paise(nw.assets), paise(nw.liabilities), nw.note
	pg.NetWorth = pg.Assets - pg.Liabilities
	for i, v := range nw.lakh {
		pg.NWSeries.Values = append(pg.NWSeries.Values, int64(math.Round(v*10_000_000)))
		pg.NWSeries.Labels = append(pg.NWSeries.Labels, LatestMonth.AddDate(0, i-11, 0).Format("Jan 2006"))
	}
	pg.NWSeries.Values = append(pg.NWSeries.Values, pg.NetWorth)
	pg.NWSeries.Labels = append(pg.NWSeries.Labels, LatestMonth.Format("Jan 2006"))
	pg.NWDelta = pg.NetWorth - pg.NWSeries.Values[10]
}

func fillGoals(pg *view.DashboardPage, scope string) {
	for _, g := range goals {
		in := false
		for _, m := range g.members {
			p, ok := ProfileBySlug(strings.ToLower(m))
			in = in || (ok && (scope == "household" || scope == p.Slug()))
		}
		if !in {
			continue
		}
		pg.Goals = append(pg.Goals, view.GoalRow{Name: g.name, Date: g.date, Members: strings.Join(g.members, " + "),
			Pct: int(min(100, g.current*100/g.target)), Current: paise(g.current), Target: paise(g.target), Done: g.current >= g.target})
	}
}
