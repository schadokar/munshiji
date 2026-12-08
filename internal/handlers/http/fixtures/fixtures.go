// Package fixtures holds the dummy household used by the preview and the handler tests.
// Numbers match design/ui-*.html; pages add to this as they are built.
package fixtures

type Profile struct {
	Name     string
	Archived bool
}

type Login struct {
	Username string
	Owner    bool
}

// Password is the one fake password every fixture login accepts.
const Password = "correct-horse-1"

var Profiles = []Profile{{"Self", false}, {"Spouse", false}, {"Mom", false}, {"Dad", true}}

var Logins = []Login{{"shubham", true}, {"priya", false}}

// Account is a sample account: kind, class and the latest value in paise.
type Account struct {
	Name, Kind, Class, Owner string
	Paise                    int64
}

var Accounts = []Account{
	{"HDFC Savings", "Savings", "cash", "Self", 18420000},
	{"Axis Bluechip", "Mutual fund", "investment", "Self", 61000000},
	{"ICICI Amazon Card", "Credit card", "cash", "Self", -3240000},
	{"Home loan · HDFC", "Home loan", "loan", "Self", -248000000},
}
