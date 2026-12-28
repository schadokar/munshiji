package models

// Kind is an account kind from a market pack (D-008). Nature and Class are copied
// onto an account when it is created (D-032).
type Kind struct {
	ID             string
	Label          string
	Nature         string // asset | liability
	Class          string // cash | investment | loan | receivable
	Catalogue      string // optional: bank | brokerage | mf (D-055)
	RequiresParent string // optional: kind id of the parent account, e.g. brokerage
	AssetClass     string // optional (D-143): equity | intl_equity | debt | gold | cash; "" = none
}

// Category is an income or expense category (D-030). Pack seeds have no ID.
type Category struct {
	ID       ID
	Name     string
	Type     string // income | expense
	Archived bool
}

// Pack is a market pack: base currency, account kinds, seed categories and account tags (D-071).
type Pack struct {
	Market       string
	BaseCurrency Currency
	Kinds        []Kind
	Categories   []Category
	Tags         []string
	MFCategories map[string]string // catalogue category -> asset class (D-143)
}

// Overlay is the user's file layered over the pack (D-010): kinds to add or
// replace (same id) and kind ids to remove.
type Overlay struct {
	Kinds       []Kind
	RemoveKinds []string
}
