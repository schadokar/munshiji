package fixtures

import (
	"sort"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type expense struct {
	cat, account, note string
	paise              int64
}

type withdrawal struct {
	from, to, note string
	paise          int64
}

// checkin is one profile's month as the Transactions page shows it, built from figures.go.
type checkin struct {
	id, profile string // profile is the slug
	date        time.Time
	spent       int64 // paise
	interest    int64
	exp         []expense
	wd          []withdrawal
}

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

// checkins lists every check-in, oldest month first, Self then Spouse then Mom.
var checkins = buildCheckins()

func buildCheckins() []checkin {
	var keys []string
	for k := range figures {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []checkin
	for _, key := range keys {
		month, _ := time.Parse("2006-01", key)
		for _, slug := range []string{"self", "spouse", "mom"} {
			f, ok := figureOf(slug, key)
			if !ok {
				continue
			}
			c := checkin{id: checkinID(slug, month), profile: slug, date: checkinDate(slug, month), spent: paise(f.spent()), interest: paise(f.li)}
			for _, r := range expenseRows(slug, key, f.tr) {
				c.exp = append(c.exp, expense{r.cat, r.account, r.note, paise(r.rupees)})
			}
			if f.wd > 0 {
				c.wd = append(c.wd, withdrawal{"SBI FD 2026", "HDFC Savings", "FD matured", paise(f.wd)})
			}
			out = append(out, c)
		}
	}
	return out
}

var colours = map[string]string{"Rent": "#e11d48", "Groceries": "#e8834d", "Utilities": "#d97706", "Dining out": "#d9577a",
	"Transport": "#7c63d0", "Health": "#0d9488", "Shopping": "#2563eb", "Family transfer": "#a4824e", "Other": "#a1a1aa"}

func month(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC) }

// Transactions builds the page for a scope ("household" or a profile slug) and filter.
// Archived profiles' check-ins are skipped.
func Transactions(scope string, q view.TxQuery) view.TransactionsPage {
	pg := view.TransactionsPage{From: q.From.Format("2006-01"), To: q.To.Format("2006-01"),
		Category: q.Category, Account: q.Account, Withdrawals: q.Withdrawals}
	cats, accts := map[string]bool{}, map[string]bool{}
	filtering := q.Category != "" || q.Account != "" || q.Withdrawals

	list := append([]checkin(nil), checkins...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].date.After(list[j].date) })
	for _, c := range list {
		p, ok := ProfileBySlug(c.profile)
		if !ok || (scope != "household" && p.Slug() != scope) {
			continue
		}
		for _, e := range c.exp {
			cats[e.cat], accts[e.account] = true, true
		}
		for _, w := range c.wd {
			accts[w.from], accts[w.to] = true, true
		}
		if m := month(c.date); m.Before(q.From) || m.After(q.To) {
			continue
		}
		b := view.TxBlock{ID: c.id, Profile: p.Name, Date: c.date, Spent: c.spent}
		for _, e := range c.exp {
			b.Tracked += e.paise
			if !q.Withdrawals && (q.Category == "" || q.Category == e.cat) && (q.Account == "" || q.Account == e.account) {
				b.Rows = append(b.Rows, view.TxRow{Category: e.cat, Colour: colours[e.cat], Account: e.account, Note: e.note, Paise: e.paise})
			}
		}
		if q.Withdrawals {
			for _, w := range c.wd {
				if q.Account == "" || q.Account == w.from || q.Account == w.to {
					b.Rows = append(b.Rows, view.TxRow{Category: "↩ Withdrawal", Account: w.from + " → " + w.to, Note: w.note, Paise: w.paise})
				}
			}
		}
		if filtering && len(b.Rows) == 0 {
			continue // blocks with no match are hidden
		}
		b.Interest = c.interest
		b.Untracked = b.Spent - b.Interest - b.Tracked
		if base := b.Spent - b.Interest; base > 0 {
			b.UntrackedPct = int((b.Untracked*100 + base/2) / base)
		}
		if b.Spent > 0 {
			b.TrackedBar = int(b.Tracked * 100 / b.Spent)
			b.InterestBar = int(b.Interest * 100 / b.Spent)
			b.UntrackedBar = 100 - b.TrackedBar - b.InterestBar
		}
		pg.Blocks = append(pg.Blocks, b)
	}
	for k := range cats {
		pg.CategoryOptions = append(pg.CategoryOptions, k)
	}
	for k := range accts {
		pg.AccountOptions = append(pg.AccountOptions, k)
	}
	sort.Strings(pg.CategoryOptions)
	sort.Strings(pg.AccountOptions)
	return pg
}
