package view

import "time"

// TxQuery is the Transactions filter. From/To are months (inclusive).
type TxQuery struct {
	From, To    time.Time
	Category    string
	Account     string
	Withdrawals bool
}

// TxRow is one expense or withdrawal. For a withdrawal Account reads "FROM → TO".
// ID is empty in the preview. On is the date as text; Pending marks a row after the profile's latest check-in (D-083).
type TxRow struct {
	ID, Category, Colour, Icon, Account, Note, On string
	Paise                                         int64
	Pending                                       bool
}

// TxBlock is one check-in; the totals cover the whole check-in, not just the filtered rows.
type TxBlock struct {
	ID, Profile                           string
	Pending                               bool // the profile's transactions after its latest check-in: no check-in, no figures
	Date                                  time.Time
	Rows                                  []TxRow
	Spent, Tracked, Interest, Untracked   int64
	UntrackedPct                          int // of spent − loan interest (D-058)
	TrackedBar, InterestBar, UntrackedBar int // widths of the bar, % of spent
}

// TransactionsPage is everything the Transactions template shows.
type TransactionsPage struct {
	From, To                        string // YYYY-MM, for the month inputs
	Category, Account               string
	Withdrawals                     bool
	CategoryOptions, AccountOptions []string
	Blocks                          []TxBlock
}

// TxDrawer is the add/edit form of a transaction (D-083). Kind is "expense" or "withdrawal".
type TxDrawer struct {
	ID, Title, Owner, Kind, On, From, To, Amount, ToVal, Category, Note, Next string
	Solo                                                                      bool
	Owners, FromOpts, ToOpts                                                  []Opt
	Cats                                                                      []string
	Errors                                                                    map[string]string
}
