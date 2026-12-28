package fixtures

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

// The one set of per-profile monthly figures. The Dashboard, Transactions, Reports and the
// check-in pages all read from here, so a number is the same wherever it shows. Rupees.
//
// Household rows of design/ui-07-reports.html are the sum of the profiles present; Mom has no
// November check-in. Untracked excludes loan interest (D-058). inc is income, tr the tracked
// expenses, un untracked, li loan interest, pr loan principal repaid, inv invested, wd withdrawals
// from investments (D-035). Cash left is worked out from these (D-139), never stored; and the check-in forms' cash balances
// (checkin.go) are authored so their change in cash equals it (one fixture source).
type fig struct{ inc, tr, un, li, pr, inv, wd int64 }

// month key -> profile slug -> figures. 2026-05 is the "negative spending" case: an FD matured
// with no withdrawal recorded, so untracked comes out negative (D-035).
var figures = map[string]map[string]fig{
	"2026-05": {"self": {150000, 42000, -92000, 0, 0, 10000, 0}},
	"2026-06": {"self": {189000, 60600, 39400, 0, 0, 45000, 0}, "spouse": {100000, 25000, 30000, 0, 0, 22500, 0}, "mom": {29000, 12400, 8600, 0, 0, 5000, 0}},
	"2026-07": {"self": {192000, 67100, 16600, 19833, 22267, 45000, 0}, "spouse": {100000, 25000, 30000, 0, 0, 22500, 0}, "mom": {29000, 12400, 8600, 0, 0, 5000, 0}},
	"2026-08": {"self": {197000, 74600, 10300, 19676, 222424, 45000, 0}, "spouse": {100000, 25000, 30000, 0, 0, 22500, 0}, "mom": {29000, 12400, 8600, 0, 0, 5000, 0}},
	"2026-09": {"self": {193000, 74800, 7300, 18100, 24000, 45000, 0}, "spouse": {100000, 25000, 30000, 0, 0, 22500, 0}, "mom": {29000, 0, 21000, 0, 0, 5000, 0}},
	"2026-10": {"self": {210000, 60600, 19870, 17930, 24170, 45000, 150000}, "spouse": {100000, 48400, 35330, 0, 0, 22500, 0}, "mom": {29000, 12400, 8600, 0, 0, 5000, 0}},
	"2026-11": {"self": {213200, 59500, 27800, 17759, 24341, 52500, 0}, "spouse": {118000, 26000, 36100, 0, 0, 35000, 0}},
}

func (f fig) spent() int64 { return f.tr + f.un + f.li }

func figureOf(slug, key string) (fig, bool) {
	f, ok := figures[key][slug]
	return f, ok
}

// HasCheckins reports whether a profile has any check-in at all.
func hasAnyFigures(slug string) bool {
	for _, m := range figures {
		if _, ok := m[slug]; ok {
			return true
		}
	}
	return false
}

// checkinID is the id of a profile's check-in for a month, e.g. ci-self-nov.
func checkinID(slug string, month time.Time) string {
	return "ci-" + slug + "-" + strings.ToLower(month.Format("Jan"))
}

// checkinDate: Self checks in on the last day of the month, Spouse two days before, Mom on the last day.
func checkinDate(slug string, month time.Time) time.Time {
	last := time.Date(month.Year(), month.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	if slug == "spouse" {
		return last.AddDate(0, 0, -2)
	}
	return last
}

// CheckinDate finds a check-in by id (any month with figures).
func CheckinDate(id string) (time.Time, bool) {
	for key, m := range figures {
		t, _ := time.Parse("2006-01", key)
		for slug := range m {
			if checkinID(slug, t) == id {
				return checkinDate(slug, t), true
			}
		}
	}
	return time.Time{}, false
}

type expenseRow struct {
	cat, account, note string
	rupees             int64
}

// explicitRows are the expenses written out in the designs; every other month gets generated rows.
var explicitRows = map[string][]expenseRow{
	"self/2026-05":   {{"Rent", "HDFC Savings", "May rent", 35000}, {"Groceries", "ICICI Amazon", "", 7000}},
	"self/2026-10":   {{"Rent", "HDFC Savings", "Oct rent", 35000}, {"Groceries", "ICICI Amazon", "", 13900}, {"Health", "HDFC Savings", "Dentist", 6500}, {"Dining out", "ICICI Amazon", "Diwali dinner", 5200}},
	"mom/2026-10":    {{"Groceries", "SBI Savings", "", 9000}, {"Health", "SBI Savings", "Medicines", 3400}},
	"self/2026-11":   {{"Rent", "HDFC Savings", "Nov rent", 35000}, {"Groceries", "ICICI Amazon", "BigBasket + local", 14500}, {"Utilities", "HDFC Savings", "Electricity, broadband", 3200}, {"Dining out", "ICICI Amazon", "", 6800}},
	"spouse/2026-11": {{"Groceries", "Kotak Savings", "", 4000}, {"Utilities", "Kotak Savings", "Electricity", 5800}, {"Shopping", "HDFC Millennia", "Winter clothes", 6200}, {"Family transfer", "Kotak Savings", "To Mom", 10000}},
}

var paidFrom = map[string]string{"self": "HDFC Savings", "spouse": "Kotak Savings", "mom": "SBI Savings"}

// expenseRows are a check-in's expenses. They always add up to its tracked figure.
func expenseRows(slug, key string, tracked int64) []expenseRow {
	if rows, ok := explicitRows[slug+"/"+key]; ok {
		return rows
	}
	if tracked <= 0 {
		return nil
	}
	acct := paidFrom[slug]
	var rows []expenseRow
	rest := tracked
	if slug == "self" && rest >= 35000 {
		rows, rest = append(rows, expenseRow{"Rent", acct, "", 35000}), rest-35000
	}
	groceries, utilities := rest*40/100/100*100, rest*15/100/100*100
	rows = append(rows, expenseRow{"Groceries", acct, "", groceries}, expenseRow{"Utilities", acct, "", utilities})
	if other := rest - groceries - utilities; other > 0 {
		rows = append(rows, expenseRow{"Other", acct, "", other})
	}
	return rows
}

// bucket groups a category for the dashboard funnel: Rent, Groceries, Utilities, or Other tracked.
func bucket(cat string) string {
	switch cat {
	case "Rent", "Groceries", "Utilities":
		return cat
	}
	return "Other tracked"
}

// extras are the income lines besides Salary.
func extras(slug, key string) lines {
	switch {
	case slug == "self":
		return lines{"Interest & dividends": 3200}
	case slug == "spouse" && key == "2026-11":
		return lines{"Side income": 21200, "Interest & dividends": 6800}
	case slug == "spouse":
		return lines{"Side income": 10000}
	}
	return lines{"Interest & dividends": 9000}
}

// CheckinsList builds the Check-ins page: every check-in in the scope, newest first, and a "due"
// entry for each active profile with no check-in in today's month.
func CheckinsList(scope string, today time.Time) view.CheckinsPage {
	var pg view.CheckinsPage
	type item struct {
		date time.Time
		row  view.CheckinListRow
	}
	var items []item
	thisMonth := today.Format("2006-01")
	for _, p := range ActiveProfiles() {
		if scope != "household" && scope != p.Slug() {
			continue
		}
		if _, ok := figureOf(p.Slug(), thisMonth); !ok {
			pg.Due = append(pg.Due, view.DueChip{Name: p.Name, Href: "/checkins/new?profile=" + p.Slug()})
		}
		for key, m := range figures {
			f, ok := m[p.Slug()]
			if !ok {
				continue
			}
			month, _ := time.Parse("2006-01", key)
			date, id := checkinDate(p.Slug(), month), checkinID(p.Slug(), month)
			r := view.CheckinListRow{ID: id, Month: month.Format("Jan 2006"), Profile: p.Name, Date: date.Format("2 Jan"), EditHref: "/checkins/" + id,
				MoneyOut: paise(f.spent() + f.pr), Warning: f.spent() < 0 || f.un < 0, OutWarning: f.spent()+f.pr < 0}
			if base := f.spent() - f.li; base > 0 {
				r.UntrackedPct = int(math.Round(float64(f.un) * 100 / float64(base)))
			}
			items = append(items, item{date, r})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].date.After(items[j].date) }) // ties keep profile order
	for _, it := range items {
		pg.Rows = append(pg.Rows, it.row)
	}
	return pg
}
