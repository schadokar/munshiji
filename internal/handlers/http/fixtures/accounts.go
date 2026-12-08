package fixtures

import (
	"strings"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

// Acct is an account the preview can add to, edit and archive. Kind is a pack kind id,
// Owner a profile slug, Parent a brokerage account id, Link "l" (catalogue), "u" (typed by hand) or "".
type Acct struct {
	ID, Name, Kind, Owner, Tag, Parent, Link, Currency string
	Value, Prev                                        int64 // paise
	HasPrev, Archived                                  bool
	Loan                                               *LoanTerms
}

type LoanTerms struct {
	Principal, EMI int64 // paise
	Rate           float64
	Tenure         int
	Start          string
}

func rs(r int64) int64 { return r * 100 }

// SeedAccounts are the accounts of design/ui-03-accounts.html, plus two archived and Dad's.
func SeedAccounts() []Acct {
	a := func(id, name, kind, owner, tag, parent, link string, v, prev int64) Acct {
		return Acct{ID: id, Name: name, Kind: kind, Owner: owner, Tag: tag, Parent: parent, Link: link,
			Currency: "INR", Value: rs(v), Prev: rs(prev), HasPrev: true}
	}
	car := a("car-loan", "Car loan · SBI", "car_loan", "spouse", "", "", "", 641326, 0)
	car.HasPrev = false
	car.Loan = &LoanTerms{rs(650000), rs(13414), 8.75, 60, "2026-10-05"}
	home := a("home-loan", "Home loan · HDFC", "home_loan", "self", "", "", "", 2482798, 2507139)
	home.Loan = &LoanTerms{rs(4850000), rs(42100), 8.5, 240, "2021-01-05"}
	oldAxis := a("old-axis", "Old Axis Savings", "savings", "self", "", "", "l", 0, 0)
	paytm := a("paytm", "Paytm Wallet", "cash_in_hand", "spouse", "", "", "", 0, 0)
	oldAxis.Archived, paytm.Archived = true, true
	return []Acct{
		a("hdfc-savings", "HDFC Savings", "savings", "self", "salary account", "", "l", 184200, 150000),
		a("kotak-savings", "Kotak Savings", "savings", "spouse", "salary account", "", "l", 96500, 88000),
		a("sbi-savings", "SBI Savings", "savings", "mom", "", "", "u", 45000, 40000),
		a("zerodha-coin", "Zerodha Coin", "brokerage", "self", "", "", "l", 2000, 500),
		a("axis-bluechip", "Axis Bluechip Fund – Direct Growth", "mutual_fund", "self", "travel", "zerodha-coin", "l", 610000, 562000),
		a("stocks-zerodha", "Stocks · Zerodha", "stock", "self", "", "zerodha-coin", "u", 480000, 465000),
		a("groww", "Groww", "brokerage", "spouse", "", "", "l", 1000, 500),
		a("ppfas-flexi", "Parag Parikh Flexi Cap Fund – Direct Growth", "mutual_fund", "spouse", "", "groww", "l", 150000, 140000),
		a("ppf", "PPF", "ppf", "self", "retirement", "", "", 320000, 307500),
		a("epf-self", "EPF", "epf", "self", "retirement", "", "", 950000, 935000),
		a("epf-spouse", "EPF", "epf", "spouse", "retirement", "", "", 620000, 600000),
		a("sbi-fd", "SBI FD 2027", "fixed_deposit", "mom", "emergency", "", "", 200000, 200000),
		a("lent-ramesh", "Lent to Ramesh", "money_lent", "self", "", "", "", 50000, 50000),
		a("icici-amazon", "ICICI Amazon", "credit_card", "self", "", "", "l", 32400, 28000),
		a("hdfc-millennia", "HDFC Millennia", "credit_card", "spouse", "", "", "l", 11800, 14200),
		home, car, oldAxis, paytm,
		a("dad-ppf", "Dad PPF", "ppf", "dad", "", "", "", 150000, 150000), // archived profile: never shown
	}
}

var goalsUsing = map[string][]string{
	"axis-bluechip": {"Home down payment", "Europe trip"}, "hdfc-savings": {"Europe trip"},
	"stocks-zerodha": {"Home down payment"}, "kotak-savings": {"Home down payment"},
	"ppfas-flexi": {"Home down payment"}, "sbi-fd": {"Emergency fund"}, "sbi-savings": {"Emergency fund"},
}

// GoalsUsing names the goals an account funds (D-034).
func GoalsUsing(id string) string { return strings.Join(goalsUsing[id], ", ") }

func groupOf(a Acct, k models.Kind) string {
	switch {
	case a.Parent != "" || k.ID == "brokerage":
		return "Brokerages"
	case k.Class == "loan":
		return "Loans"
	case k.Nature == "liability":
		return "Credit cards"
	case k.Class == "receivable":
		return "Money lent"
	case k.Class == "investment":
		return "Investments"
	}
	return "Cash & bank"
}

func initials(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
		if b.Len() == 2 {
			break
		}
	}
	return strings.ToUpper(b.String())
}

// AccountsPage builds the balance sheet for a scope from the given accounts.
func AccountsPage(accts []Acct, kinds map[string]models.Kind, scope string, showArchived bool) view.AccountsPage {
	var pg view.AccountsPage
	byID := map[string]Acct{}
	for _, a := range accts {
		byID[a.ID] = a
	}
	row := func(a Acct) view.AcctRow {
		k := kinds[a.Kind]
		r := view.AcctRow{ID: a.ID, Name: a.Name, Kind: k.Label, Tag: a.Tag, Initials: initials(a.Name), Value: a.Value,
			New: !a.HasPrev, Unlinked: a.Link == "u", Child: a.Parent != ""}
		if p, ok := ProfileBySlug(a.Owner); ok {
			r.Owner = p.Name
		}
		if a.HasPrev {
			r.Delta = a.Value - a.Prev
			r.Good = (k.Nature == "asset") == (r.Delta > 0)
		}
		return r
	}
	var assets, liabs = view.AcctSheet{Title: "Assets"}, view.AcctSheet{Title: "Liabilities"}
	groups := map[string]*view.AcctGroup{}
	for _, t := range []string{"Cash & bank", "Brokerages", "Investments", "Money lent", "Credit cards", "Loans"} {
		groups[t] = &view.AcctGroup{Title: t}
	}
	add := func(a Acct) {
		g := groups[groupOf(a, kinds[a.Kind])]
		g.Rows = append(g.Rows, row(a))
		g.Total += a.Value
	}
	for _, a := range accts {
		if p, ok := ProfileBySlug(a.Owner); !ok || (scope != "household" && p.Slug() != scope) {
			continue
		}
		switch {
		case a.Archived:
			pg.Archived = append(pg.Archived, row(a))
		case a.Parent == "":
			add(a)
			for _, c := range accts { // holdings sit right under their brokerage (D-055)
				if c.Parent == a.ID && !c.Archived {
					add(c)
				}
			}
		}
	}
	for _, t := range []string{"Cash & bank", "Brokerages", "Investments", "Money lent"} {
		if g := groups[t]; len(g.Rows) > 0 {
			assets.Groups, assets.Total = append(assets.Groups, *g), assets.Total+g.Total
		}
	}
	for _, t := range []string{"Credit cards", "Loans"} {
		if g := groups[t]; len(g.Rows) > 0 {
			liabs.Groups, liabs.Total = append(liabs.Groups, *g), liabs.Total+g.Total
		}
	}
	pg.Sheets = []view.AcctSheet{assets, liabs}
	pg.Assets, pg.Liabilities, pg.NetWorth = assets.Total, liabs.Total, assets.Total-liabs.Total
	pg.ShowArchived, pg.ArchivedCount = showArchived, len(pg.Archived)
	var asOf []string
	for _, p := range ActiveProfiles() {
		if scope == "household" || scope == p.Slug() {
			if _, d, ok := LastCheckin(p.Slug()); ok {
				asOf = append(asOf, p.Name+" "+d.Format("2 Jan"))
			}
		}
	}
	pg.AsOf = strings.Join(asOf, " · ")
	return pg
}
