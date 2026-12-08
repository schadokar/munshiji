// Package fixtures holds the dummy household used by the preview and the handler tests.
// Numbers match design/ui-*.html; pages add to this as they are built.
package fixtures

import "strings"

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

// ActiveProfiles are the profiles that appear in the Scope switcher (Dad is archived).
func ActiveProfiles() []Profile {
	var out []Profile
	for _, p := range Profiles {
		if !p.Archived {
			out = append(out, p)
		}
	}
	return out
}

// Slug is the lowercase name used in URLs and the scope cookie.
func (p Profile) Slug() string { return strings.ToLower(p.Name) }

// ProfileBySlug finds an active profile.
func ProfileBySlug(slug string) (Profile, bool) {
	for _, p := range ActiveProfiles() {
		if p.Slug() == slug {
			return p, true
		}
	}
	return Profile{}, false
}

// AccountsIn returns the accounts in a scope: one active profile's, or all active profiles' for "household".
func AccountsIn(scope string) []Account {
	var out []Account
	for _, a := range Accounts {
		p, ok := ProfileBySlug(strings.ToLower(a.Owner))
		if ok && (scope == "household" || p.Slug() == scope) {
			out = append(out, a)
		}
	}
	return out
}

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
	{"Kotak Savings", "Savings", "cash", "Spouse", 9650000},
	{"SBI FD 2027", "Fixed deposit", "investment", "Mom", 20000000},
	{"Dad PPF", "PPF", "investment", "Dad", 15000000},
}
