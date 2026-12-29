package view

import (
	"net/url"

	"github.com/schadokar/munshiji/internal/models"
)

// AcctRow is one account line on the Accounts page.
type AcctRow struct {
	ID, Name, Kind, Icon, Owner, Tag, Initials string
	Value, Delta                               int64
	New, Good, Unlinked, Child                 bool
	// Basis is Invested (assets) or Sanctioned/Limit (liabilities), when known (D-064).
	// Metric is the gain "+₹36,000 (30%)" or "20% repaid" / "9% used".
	Basis      int64
	HasBasis   bool
	NoBasis    bool // Invested does not apply (cash class): blank, not "—" (D-123)
	Metric     string
	MetricGood bool
	// Kids is set on a brokerage with holdings: its Cash line, then each holding (D-065).
	Kids     []AcctRow
	Holdings string // "2 holdings", with Kids
}

type AcctGroup struct {
	Title, Icon string
	NewKind     string // kind the group's "+ New" opens the drawer with
	Total       int64
	Rows        []AcctRow
	// Subtotals cover only the rows that have a Basis, so gain and % compare like with like.
	Basis, BasisValue int64
	HasBasis          bool
	Metric            string
	MetricGood        bool
}

type AcctSheet struct {
	Solo   bool   // single-profile Scope: no Owner column
	Change string // header of the Change column, naming the month the changes compare with
	Liab   bool   // liabilities: Sanctioned/Limit, Outstanding, % instead of Invested, Current, Gain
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
	Past                          CheckinsPage // past snapshots (D-122)
	History                       bool         // the History tab (D-124)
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

// AssetClasses are the classes a drawer can set, in display order (D-143).
var AssetClasses = []Opt{{ID: "equity", Name: "Equity"}, {ID: "intl_equity", Name: "International equity"}, {ID: "debt", Name: "Debt"}, {ID: "gold", Name: "Gold"}, {ID: "cash", Name: "Cash"}}

// ClassLabel names a class; anything else reads as Unclassified.
func ClassLabel(c string) string {
	for _, o := range AssetClasses {
		if o.ID == c {
			return o.Name
		}
	}
	return "Unclassified"
}

// AccountDrawer is the add/edit drawer (D-046). Blocks show according to the kind.
type AccountDrawer struct {
	Edit                                        bool
	EditID, Title, NameLabel                    string
	Next                                        string // "/loans" when opened from the Loans page: a saved loan returns there
	Name, Kind, KindLabel, Owner, Currency      string
	Tag, Parent                                 string
	KindGroups                                  []KindGroup
	Owners                                      []Opt
	Solo                                        bool // single-profile Scope: owner is fixed, no select
	Currencies, Tags                            []string
	Brokerages                                  []Opt
	ShowBrokerage, ShowCatalogue, ShowName      bool
	CatType, CatLabel, CatalogueID, Q, LinkNote string
	LoanTerms, CreditCard                       bool
	Limit                                       string // credit limit text, credit cards only (D-064)
	Current, Invested                           string // this month's snapshot values (D-134)
	ShowInvested, Owed                          bool   // Invested box for investment kinds; "Amount owed" for liabilities
	Principal, Rate, Tenure, Start, EMI         string
	EMIHint                                     string
	EMITouched                                  bool
	Errors                                      map[string]string
	GoalsText, HistoryHref                      string
	AssetPrice, DownPayment, DownDate, Fee      string   // loan records (D-127)
	ExtraCount                                  int      // records saved, for the "· N records" header
	ExtraOpen                                   bool     // the loan fields hold an error
	Classes                                     []Opt    // the Class select's options
	ShowClass                                   bool     // Class select for funds, stocks and NPS (D-143)
	AssetClass, AutoLabel                       string   // the override ("" = Auto) and the Auto option's text
	Records                                     *Records // buys and sells; edit of gold, funds and stocks only
}

// EntryRow is one saved buy or sell. Qty is text like "10"; Amount and Price are minor units.
type EntryRow struct {
	ID, Date, Type, Qty string
	Amount, Price       int64
}

// Records is the "Additional details" block of a holding, swapped in place after each add or delete.
type Records struct {
	AccountID, QtyLabel, PriceLabel string
	Types                           []string
	Rows                            []EntryRow
	V                               url.Values // the add form as typed
	Errors                          map[string]string
	Open                            bool // open after an add or delete
}
