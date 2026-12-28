package view

// CheckinListRow is one check-in on the Check-ins page. MoneyOut is in paise.
type CheckinListRow struct {
	ID, Month, Profile, Date, EditHref string
	MoneyOut                           int64
	UntrackedPct                       int
	Warning                            bool // spending or untracked came out negative (D-035); shown only with transactions
	OutWarning                         bool // money out came out negative (D-139)
}

// CheckinsPage lists a Scope's check-ins, newest first, and who still owes this month's.
type CheckinsPage struct {
	Due  []DueChip
	Rows []CheckinListRow
}
