package fixtures

import (
	"sort"
	"strings"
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

type checkin struct {
	id, profile string
	date        time.Time
	spent       int64
	exp         []expense
	wd          []withdrawal
}

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

// Sample check-ins from design/ui-04-transactions.html, plus Dad's (archived, never shown).
var checkins = []checkin{
	{"ci-self-nov", "Self", d(2026, 11, 30), 10505900, []expense{
		{"Rent", "HDFC Savings", "Nov rent", 3500000}, {"Groceries", "ICICI Amazon", "BigBasket + local", 1450000},
		{"Utilities", "HDFC Savings", "Electricity, broadband", 320000}, {"Dining out", "ICICI Amazon", "", 680000}}, nil},
	{"ci-spouse-nov", "Spouse", d(2026, 11, 28), 6210000, []expense{
		{"Shopping", "HDFC Millennia", "Winter clothes", 1180000}, {"Transport", "Kotak Savings", "Metro card + cabs", 420000},
		{"Family transfer", "Kotak Savings", "To Mom", 1000000}}, nil},
	{"ci-dad-nov", "Dad", d(2026, 11, 29), 2000000, []expense{{"Groceries", "SBI Savings", "", 500000}}, nil},
	{"ci-self-oct", "Self", d(2026, 10, 31), 9840000, []expense{
		{"Rent", "HDFC Savings", "Oct rent", 3500000}, {"Groceries", "ICICI Amazon", "", 1390000},
		{"Health", "HDFC Savings", "Dentist", 650000}, {"Dining out", "ICICI Amazon", "Diwali dinner", 520000}},
		[]withdrawal{{"SBI FD 2026", "HDFC Savings", "FD matured", 10000000}}},
	{"ci-mom-oct", "Mom", d(2026, 10, 31), 2100000, []expense{
		{"Groceries", "SBI Savings", "", 900000}, {"Health", "SBI Savings", "Medicines", 340000}}, nil},
	{"ci-self-sep", "Self", d(2026, 9, 30), 9100000, nil, nil},
}

// Loan interest in each check-in (the dashboard fixture has the same figures).
var loanInterest = map[string]int64{"ci-self-nov": 1775900, "ci-self-oct": 1793000, "ci-self-sep": 1810000}

var colours = map[string]string{"Rent": "#d0683a", "Groceries": "#e8834d", "Utilities": "#e3ae3c", "Dining out": "#d9577a",
	"Transport": "#7c63d0", "Health": "#2a9d8f", "Shopping": "#2f86ce", "Family transfer": "#a4824e", "Other": "#a69d91"}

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
		p, ok := ProfileBySlug(strings.ToLower(c.profile))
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
		b := view.TxBlock{ID: c.id, Profile: c.profile, Date: c.date, Spent: c.spent}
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
		b.Interest = loanInterest[c.id]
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
