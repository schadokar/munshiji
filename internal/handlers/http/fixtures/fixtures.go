// Package fixtures holds the dummy household used by the preview and the handler tests.
// Numbers match design/ui-*.html; pages add to this as they are built.
package fixtures

type Profile struct {
	Name       string
	Archived   bool
	ID         string // stays when the profile is renamed; it is the URL and cookie slug
	ArchivedOn string // "Mar 2026", for the Settings list
}

type Login struct {
	Username string
	Owner    bool
}

// Password is the one fake password every fixture login accepts.
const Password = "correct-horse-1"

var Logins = []Login{{"shubham", true}, {"priya", false}}

// Slug is the id used in URLs and the scope cookie.
func (p Profile) Slug() string { return p.ID }

// ProfileBySlug finds an active profile.
func ProfileBySlug(slug string) (Profile, bool) {
	for _, p := range ActiveProfiles() {
		if p.Slug() == slug {
			return p, true
		}
	}
	return Profile{}, false
}
