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
type TxRow struct {
	Category, Colour, Icon, Account, Note string
	Paise                                 int64
}

// TxBlock is one check-in; the totals cover the whole check-in, not just the filtered rows.
type TxBlock struct {
	ID, Profile                           string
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
