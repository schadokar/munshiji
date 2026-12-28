package fixtures

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

// Stand-in for the check-in usecase: the same formulas (D-032/D-033/D-035/D-047/D-057), kept
// small so the preview can show a live panel. Step 13 swaps this for the real code.

type ciAcct struct {
	id, name, kind, class, side, parent, note, currency string
	prev, val, emi                                      int64 // rupees (or the account's currency)
	isNew, baseline                                     bool
}
type ciLine struct {
	name, acc string
	prev, val int64
}
type ciExp struct {
	acc, cat, note string
	val            int64
}
type ciWd struct {
	from, to, note string
	val            int64
}
type ciDef struct {
	slug, name, id   string
	date, prevDate   time.Time
	accts            []ciAcct
	income, contribs []ciLine
	expenses         []ciExp
	withdrawals      []ciWd
	fxPrev, fxVal    map[string]float64
}

// Self follows design/ui-02-checkin.html; Spouse has a USD account, a new account and a new loan.
var ciDefs = []ciDef{
	{slug: "self", name: "Self", id: "ci-self-nov", date: d(2026, 11, 30), prevDate: d(2026, 10, 31),
		accts: []ciAcct{
			{id: "hdfc", name: "HDFC Savings", kind: "Savings", class: "cash", side: "asset", prev: 154400, val: 184200},
			{id: "zc", name: "Zerodha Coin", kind: "Brokerage", class: "cash", side: "asset", note: "unused funds", prev: 500, val: 2000},
			{id: "axis", name: "Axis Bluechip Fund – Direct Growth", kind: "Mutual fund", class: "investment", side: "asset", parent: "zc", prev: 562000, val: 610000},
			{id: "zer", name: "Stocks · Zerodha", kind: "Stocks", class: "investment", side: "asset", parent: "zc", prev: 465000, val: 480000},
			{id: "ppf", name: "PPF", kind: "PPF", class: "investment", side: "asset", prev: 307500, val: 320000},
			{id: "epf", name: "EPF", kind: "EPF", class: "investment", side: "asset", prev: 935000, val: 950000},
			{id: "ram", name: "Lent to Ramesh", kind: "Money lent", class: "receivable", side: "asset", note: "still owed to you", prev: 50000, val: 50000},
			{id: "icici", name: "ICICI Amazon Card", kind: "Credit card", class: "cash", side: "liab", prev: 28000, val: 32400},
			{id: "home", name: "Home loan · HDFC", kind: "Home loan", class: "loan", side: "liab", prev: 2507139, val: 2482798, emi: 42100},
		},
		income:   []ciLine{{"Salary", "", 210000, 210000}, {"Interest", "", 2900, 3200}},
		contribs: []ciLine{{"SIP · Axis Bluechip Fund", "axis", 40000, 40000}, {"PPF deposit", "ppf", 12500, 12500}, {"EMI · Home loan", "home", 42100, 42100}},
		expenses: []ciExp{{"hdfc", "Rent", "Nov rent", 35000}, {"icici", "Groceries", "BigBasket + local", 14500},
			{"hdfc", "Utilities", "Electricity, broadband", 3200}, {"icici", "Dining out", "", 6800}},
	},
	{slug: "spouse", name: "Spouse", id: "ci-spouse-nov", date: d(2026, 11, 28), prevDate: d(2026, 10, 30),
		accts: []ciAcct{
			{id: "kotak", name: "Kotak Savings", kind: "Savings", class: "cash", side: "asset", prev: 76100, val: 96500},
			{id: "groww", name: "Groww", kind: "Brokerage", class: "cash", side: "asset", note: "unused funds", prev: 500, val: 1000},
			{id: "ppfas", name: "Parag Parikh Flexi Cap – Direct Growth", kind: "Mutual fund", class: "investment", side: "asset", parent: "groww", prev: 140000, val: 150000},
			{id: "usb", name: "US Brokerage", kind: "Brokerage", class: "cash", side: "asset", currency: "USD", note: "unused funds", isNew: true},
			{id: "mill", name: "HDFC Millennia", kind: "Credit card", class: "cash", side: "liab", prev: 14200, val: 11800},
			{id: "car", name: "Car loan · SBI", kind: "Car loan", class: "loan", side: "liab", val: 641326, emi: 13414, isNew: true, baseline: true},
		},
		income:   []ciLine{{"Salary", "", 90000, 90000}, {"Side income", "", 21200, 21200}, {"Interest & dividends", "", 6800, 6800}},
		contribs: []ciLine{{"SIP · Parag Parikh Flexi Cap", "ppfas", 35000, 35000}},
		expenses: []ciExp{{"kotak", "Groceries", "", 4000}, {"kotak", "Utilities", "Electricity", 5800}, {"mill", "Shopping", "Winter clothes", 6200}, {"kotak", "Family transfer", "To Mom", 10000}},
		fxPrev:   map[string]float64{"USD": 83.5}, fxVal: map[string]float64{"USD": 83.5},
	},
	{slug: "mom", name: "Mom", id: "ci-mom-oct", date: d(2026, 10, 31), prevDate: d(2026, 9, 30),
		accts: []ciAcct{
			{id: "sbis", name: "SBI Savings", kind: "Savings", class: "cash", side: "asset", prev: 42000, val: 45000},
			{id: "sbifd", name: "SBI FD 2027", kind: "Fixed deposit", class: "investment", side: "asset", prev: 195000, val: 200000},
		},
		income:   []ciLine{{"Pension", "", 20000, 20000}, {"Interest & dividends", "", 9000, 9000}},
		contribs: []ciLine{{"FD deposit", "sbifd", 5000, 5000}},
		expenses: []ciExp{{"sbis", "Groceries", "", 9000}, {"sbis", "Health", "Medicines", 3400}},
	},
}

// ciFor returns a copy of the profile's check-in. A new check-in prefills from the saved one
// (values become the "last" values); an edit shows the saved values against their own predecessors.
func ciFor(slug string, edit bool) (ciDef, bool) {
	for _, c := range ciDefs {
		if c.slug != slug {
			continue
		}
		c.accts = append([]ciAcct(nil), c.accts...)
		c.income, c.contribs = append([]ciLine(nil), c.income...), append([]ciLine(nil), c.contribs...)
		if !edit {
			for i, a := range c.accts {
				if !a.isNew {
					c.accts[i].prev = a.val
				} else {
					c.accts[i].val = 0
				}
			}
			for i := range c.income {
				c.income[i].prev = c.income[i].val
			}
			for i := range c.contribs {
				c.contribs[i].prev = c.contribs[i].val
			}
			c.prevDate, c.expenses, c.withdrawals = c.date, nil, nil
		}
		return c, true
	}
	return ciDef{}, false
}

// CheckinProfile finds the profile whose saved check-in has this id.
func CheckinProfile(id string) (string, bool) {
	for key, m := range figures {
		t, _ := time.Parse("2006-01", key)
		for slug := range m {
			if checkinID(slug, t) == id {
				return slug, true
			}
		}
	}
	return "", false
}

// LastCheckin returns the id and date of a profile's latest saved check-in.
func LastCheckin(slug string) (id string, date time.Time, ok bool) {
	c, ok := ciFor(slug, true)
	return c.id, c.date, ok
}

var amountRE = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

// ParseAmount reads "1,84,200", "184200" or "1 84 200" as paise. Letters and negatives fail; empty is 0.
func ParseAmount(s string) (int64, bool) {
	s = strings.NewReplacer(",", "", " ", "").Replace(s)
	if s == "" {
		return 0, true
	}
	if !amountRE.MatchString(s) {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt((frac + "00")[:2], 10, 64)
	return w*100 + f, true
}

func amountText(paise int64) string { return strings.TrimPrefix(models.FormatINR(paise), "₹") }

func opts(accts []ciAcct, keep func(ciAcct) bool) (out []view.Opt) {
	for _, a := range accts {
		if keep(a) {
			cur := a.currency
			if cur == "" {
				cur = "INR"
			}
			out = append(out, view.Opt{ID: a.id, Name: a.name, Cur: cur})
		}
	}
	return
}

// isCashAsset: bank, cash in hand, wallets. Cards and money lent are not cash (D-139).
func isCashAsset(a ciAcct) bool { return a.class == "cash" && a.side == "asset" }

// Checkin builds the form. date is the check-in date for a new one.
func Checkin(slug string, edit bool, date time.Time) (view.CheckinForm, bool) {
	c, ok := ciFor(slug, edit)
	if !ok {
		return view.CheckinForm{}, false
	}
	f := view.CheckinForm{Profile: c.name, Slug: slug, Edit: edit, Date: date.Format("2 Jan 2006"), DateISO: date.Format("2006-01-02"),
		PrefilledFrom: c.date.Format("2 Jan 2006"), Categories: ActiveCategories("expense")}
	if edit {
		f.ID, f.Date, f.DateISO = c.id, c.date.Format("2 Jan 2006"), c.date.Format("2006-01-02")
	}
	row := func(a ciAcct) view.CheckinRow {
		tag := map[string]string{"cash": "cash", "investment": "inv", "loan": "loan", "receivable": "lent"}[a.class]
		if a.side == "liab" && a.class == "cash" {
			tag = "card"
		}
		note := a.note
		if note == "" {
			note = map[bool]string{false: "balance", true: "outstanding"}[a.side == "liab"]
		}
		val := a.val
		return view.CheckinRow{ID: a.id, Name: a.name, Kind: a.kind, Tag: tag, Note: note, Value: amountText(paise(val)),
			Currency: a.currency, Prev: paise(a.prev), Child: a.parent != "", New: a.isNew, Baseline: a.baseline, EMI: paise(a.emi)}
	}
	group := func(title string, keep func(ciAcct) bool, order ...ciAcct) view.CheckinGroup {
		g := view.CheckinGroup{Title: title}
		for _, a := range order {
			if keep(a) {
				g.Rows = append(g.Rows, row(a))
			}
		}
		return g
	}
	// brokerages first with their holdings underneath (D-055), then the rest
	var brokerage []ciAcct
	for _, a := range c.accts {
		if a.kind == "Brokerage" {
			brokerage = append(brokerage, a)
			for _, h := range c.accts {
				if h.parent == a.id {
					brokerage = append(brokerage, h)
				}
			}
		}
	}
	plain := func(a ciAcct) bool { return a.parent == "" && a.kind != "Brokerage" }
	investments := group("Investments", func(ciAcct) bool { return true }, brokerage...)
	investments.HasBrokerage = len(investments.Rows) > 0
	investments.Rows = append(investments.Rows, group("", func(a ciAcct) bool { return a.class == "investment" && plain(a) }, c.accts...).Rows...)
	groups := []view.CheckinGroup{
		group("Cash & bank", func(a ciAcct) bool { return a.side == "asset" && a.class == "cash" && plain(a) }, c.accts...),
		investments,
		group("Money lent", func(a ciAcct) bool { return a.class == "receivable" }, c.accts...),
	}
	for _, g := range groups {
		if len(g.Rows) > 0 {
			f.Assets = append(f.Assets, g)
		}
	}
	for _, g := range []view.CheckinGroup{
		group("Credit cards", func(a ciAcct) bool { return a.side == "liab" && a.class == "cash" }, c.accts...),
		group("Loans", func(a ciAcct) bool { return a.class == "loan" }, c.accts...),
	} {
		if len(g.Rows) > 0 {
			f.Liabilities = append(f.Liabilities, g)
		}
	}
	for i, l := range c.income {
		f.Income = append(f.Income, view.LineRow{Key: strconv.Itoa(i), Name: l.name, Value: amountText(paise(l.val)), Prev: paise(l.prev)})
	}
	for _, l := range c.contribs {
		f.Contributions = append(f.Contributions, view.ConAccount{Name: l.name, Acc: l.acc, Prev: paise(l.prev), Sum: paise(l.val),
			Entries: []view.ConEntry{{Key: "0", Value: amountText(paise(l.val)), On: f.DateISO}}})
	}
	for i, e := range c.expenses {
		f.Expenses = append(f.Expenses, view.ExpenseRow{Key: strconv.Itoa(i), Acc: e.acc, Cat: e.cat, Note: e.note, Value: amountText(paise(e.val))})
	}
	for i, w := range c.withdrawals {
		f.Withdrawals = append(f.Withdrawals, view.WithdrawalRow{Key: strconv.Itoa(i), From: w.from, To: w.to, Note: w.note, Value: amountText(paise(w.val))})
	}
	// paid-from: this profile's cash accounts and cards, never brokerages (D-040)
	f.PaidFrom = opts(c.accts, func(a ciAcct) bool { return a.class == "cash" && a.kind != "Brokerage" })
	f.WithdrawFrom = opts(c.accts, func(a ciAcct) bool { return a.class == "investment" || a.class == "loan" })
	// money from an investment lands in any own cash account, a brokerage included
	f.WithdrawTo = opts(c.accts, func(a ciAcct) bool { return a.class == "cash" && a.side == "asset" })
	for cur, v := range c.fxVal {
		f.FX = append(f.FX, view.FXRow{Currency: cur, Value: strconv.FormatFloat(v, 'f', -1, 64)})
	}
	for _, a := range c.accts {
		if a.currency != "" && len(f.FX) == 0 {
			f.FX = append(f.FX, view.FXRow{Currency: a.currency})
		}
	}
	f.Panel = calc(c, Inputs{})
	return f, true
}

// Inputs are posted form values in paise. Map keys that are missing fall back to the form's
// own values, so an unparsable field is simply left out (the panel ignores it). With Posted
// set the lists are taken as posted, even when empty (rows removed).
type Inputs struct {
	Balances, Contribs            map[string]int64
	Income, Expenses, Withdrawals []int64
	Rates                         map[string]float64
	Posted                        bool
	Invalid                       int
}

// LivePanel computes the panel for posted values; edit picks which predecessors to compare with.
func LivePanel(slug string, edit bool, in Inputs) (view.LivePanel, bool) {
	c, ok := ciFor(slug, edit)
	if !ok {
		return view.LivePanel{}, false
	}
	return calc(c, in), true
}
