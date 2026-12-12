package view

import "github.com/schadokar/munshiji/internal/models"

// AcctRow is one account line on the Accounts page.
type AcctRow struct {
	ID, Name, Kind, Owner, Tag, Initials string
	Value, Delta                         int64
	New, Good, Unlinked, Child           bool
}

type AcctGroup struct {
	Title string
	Total int64
	Rows  []AcctRow
}

type AcctSheet struct {
	Solo   bool // single-profile Scope: no Owner column
	Title  string
	Total  int64
	Groups []AcctGroup
}

// AccountsPage is the grouped balance sheet (D-045).
type AccountsPage struct {
	NetWorth, Assets, Liabilities int64
	AsOf                          string
	Sheets                        []AcctSheet // Assets, then Liabilities
	Archived                      []AcctRow
	ShowArchived                  bool
	ArchivedCount                 int
}

type KindGroup struct {
	Title string
	Kinds []models.Kind
}

// KindGroups groups the pack's kinds for the drawer's select, in the order of the design.
func KindGroups(kinds []models.Kind) []KindGroup {
	order := []string{"Cash & bank", "Brokerage", "Money lent", "Credit cards", "Investments", "Loans"}
	by := map[string][]models.Kind{}
	for _, k := range kinds {
		t := ""
		switch {
		case k.ID == "brokerage":
			t = "Brokerage"
		case k.Class == "receivable":
			t = "Money lent"
		case k.Class == "cash" && k.Nature == "liability":
			t = "Credit cards"
		case k.Class == "cash":
			t = "Cash & bank"
		case k.Class == "investment":
			t = "Investments"
		case k.Class == "loan":
			t = "Loans"
		}
		by[t] = append(by[t], k)
	}
	var out []KindGroup
	for _, t := range order {
		if len(by[t]) > 0 {
			out = append(out, KindGroup{t, by[t]})
		}
	}
	return out
}

// AccountDrawer is the add/edit drawer (D-046). Blocks show according to the kind.
type AccountDrawer struct {
	Edit                                     bool
	EditID, Title, NameLabel                 string
	Name, Kind, KindLabel, Owner, Currency   string
	Tag, Parent                              string
	KindGroups                               []KindGroup
	Owners                                   []Opt
	Solo                                     bool // single-profile Scope: owner is fixed, no select
	Currencies, Tags                         []string
	Brokerages                               []Opt
	ShowBrokerage, ShowCatalogue             bool
	CatType, CatLabel, CatalogueID, LinkNote string
	LoanTerms                                bool
	Principal, Rate, Tenure, Start, EMI      string
	EMIHint                                  string
	EMITouched                               bool
	Errors                                   map[string]string
	GoalsText, HistoryHref                   string
}
