package view

// CommitmentRow is one line of the Commitments page. Money is in paise.
type CommitmentRow struct {
	ID, Name, Owner, Type, Colour, Account, Due string
	Amount                                      int64
	Autopay, Active                             bool
}

type CommitmentsPage struct {
	Rows   []CommitmentRow
	Filter string // "" = all
	Types  []Opt  // ID is the type, Name its label
	KPIs   []KPI  // outflow tiles, ignoring Filter; none = no row
}

// CommitmentDrawer holds the form as typed, so a reload or an error keeps every value.
type CommitmentDrawer struct {
	ID, Title, Owner, Name, Amount, Type, Account, DueDay, Payment, Frequency, DueMonth, DueOn string
	Autopay, Active, Solo                                                                      bool
	Owners, Accounts, Types, Months                                                            []Opt
	Errors                                                                                     map[string]string
}
