// Package fixtures holds dummy data from "Shubham's February" (test-cases.md).
package fixtures

type Profile struct{ ID, Name string }

type Account struct {
	Name, Kind, Class, Owner string
}

var Profiles = []Profile{{"shubham", "Shubham"}, {"priya", "Priya"}}

var Accounts = []Account{
	{"HDFC Salary", "savings", "cash", "Shubham"},
	{"ICICI Card", "credit card", "cash", "Shubham"},
	{"FD1", "fixed deposit", "investment", "Shubham"},
	{"Zerodha Coin", "brokerage", "cash", "Shubham"},
	{"PPFAS Flexi Cap – Direct Growth", "mutual fund", "investment", "Shubham"},
	{"Home loan", "home loan", "loan", "Shubham"},
	{"Lent to Ramesh", "money lent", "receivable", "Shubham"},
	{"SBI Savings", "savings", "cash", "Priya"},
	{"US Brokerage", "brokerage", "cash", "Priya"},
}
