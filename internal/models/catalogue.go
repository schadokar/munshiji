package models

// CatalogueItem is one row of the market catalogue (D-055). ID is "<market>:<type>:<code>".
type CatalogueItem struct {
	ID     string
	Market string
	Type   string // bank | brokerage | mf
	Code   string
	ISIN   string
	Name   string
	Extra  string // AMC for mutual funds
	// Mutual funds only (D-143): equity, debt, hybrid, solution or other, and the SEBI category. "" = unknown.
	SchemeType string
	Category   string
	Active     bool
}

// CatalogueSnapshot is one embedded catalogue release for a market.
type CatalogueSnapshot struct {
	Market  string
	Version string // YYYY.MM.DD, sorts as text
	Items   []CatalogueItem
}
