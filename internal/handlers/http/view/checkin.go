package view

type Opt struct{ ID, Name, Cur string } // Cur is an account's currency, where it matters (withdrawals)

// CheckinRow is one account row: a balance (or amount owed) input.
type CheckinRow struct {
	ID, Name, Kind, Icon, Tag, Note, Value, Invested, SIP, Currency string
	Prev                                                            int64
	Child, New, Baseline, HasInvested                               bool // non-cash assets get an optional Invested box (D-064, D-123)
	EMI                                                             int64
}

type CheckinGroup struct {
	Title, Icon  string
	Rows         []CheckinRow
	HasBrokerage bool // the group lists a brokerage: show its cash/holdings hint
}

// ConEntry is one dated contribution entry (D-084); Key is unique within its account's entries.
type ConEntry struct {
	Key, Value, On string
	Sip            bool // from a sip commitment: the "Add SIPs" switch drops it
}

// ConAccount is an investment or loan account with its contribution entries and their sum.
type ConAccount struct {
	Name, Acc string
	Prev, Sum int64
	Entries   []ConEntry
}

// LineRow is an income line (Key is the form key).
type LineRow struct {
	Key, Name, Acc, Value string
	Prev                  int64
}

// ID and On are the stored transaction's ID and date; both empty for a row typed in the form (dated the check-in date).
type ExpenseRow struct{ Key, Acc, Cat, Note, Value, ID, On string }

// WithdrawalRow: ToVal is the amount received, used only when From and To are in different currencies.
type WithdrawalRow struct{ Key, From, To, Note, Value, ToVal, ID, On string }

type FXRow struct{ Currency, Value string }

// LivePanel is the sticky summary (D-041, D-057). Percent strings are of income.
type LivePanel struct {
	Assets, Liabilities, NetWorth, NWChange int64
	Since                                   string
	Income, Contributions                   int64
	Invested, Principal, ToCash             int64
	InvestedPct, PrincipalPct, ToCashPct    string
	Spent, Tracked, Untracked, LoanInterest int64
	UntrackedPct                            string
	Withdrawals                             int64
	Identity, Warning                       bool
	Notices                                 []string
}

// CheckinForm is everything the check-in page shows.
type CheckinForm struct {
	Profile, Slug, ID, Date, DateISO, PrefilledFrom string // ID empty for a new check-in
	Edit, HasSIP                                    bool   // HasSIP: a new form with SIP entries, so it shows the "Add SIPs" switch
	Error, ErrorHref                                string // save error shown at the top of the form
	Assets, Liabilities                             []CheckinGroup
	Income                                          []LineRow
	Contributions                                   []ConAccount
	Expenses                                        []ExpenseRow
	Withdrawals                                     []WithdrawalRow
	Shown                                           string // comma-joined IDs of the stored transactions the form lists
	PaidFrom, WithdrawFrom, WithdrawTo              []Opt
	Categories                                      []string
	FX                                              []FXRow
	Panel                                           LivePanel
}
