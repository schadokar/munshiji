package fixtures

import (
	"errors"
	"strconv"
	"strings"
	"sync"
)

// The household settings the preview can edit: profiles, tags and categories. They are shared by
// every page (the Scope switcher, the check-in category list), so they live here, not in one handler.
// ResetSettings puts the seed back; the preview calls it when it starts an app.

type Tag struct {
	Name     string
	Archived bool
}

type Category struct {
	Name, Type string // Type is expense or income
	Archived   bool
	Uses       int
}

// AccountKind is a row of Settings > Account kinds; Uses > 0 locks nature, class and asset class.
type AccountKind struct {
	Label, Nature, Class, AssetClass string
	Builtin, Archived                bool
	Uses                             int
}

var (
	kinds      []AccountKind
	setMu      sync.RWMutex
	profiles   []Profile
	tags       []Tag
	categories []Category
)

func init() { ResetSettings() }

func ResetSettings() {
	setMu.Lock()
	defer setMu.Unlock()
	profiles = []Profile{{Name: "Self", ID: "self"}, {Name: "Spouse", ID: "spouse"}, {Name: "Mom", ID: "mom"},
		{Name: "Dad", ID: "dad", Archived: true, ArchivedOn: "Mar 2026"}}
	tags = []Tag{{Name: "salary account"}, {Name: "travel"}, {Name: "retirement"}, {Name: "emergency"}}
	kinds = []AccountKind{
		{Label: "Savings account", Nature: "asset", Class: "cash", Builtin: true}, {Label: "Credit card", Nature: "liability", Class: "cash", Builtin: true},
		{Label: "Mutual fund", Nature: "asset", Class: "investment", Builtin: true}, {Label: "Home loan", Nature: "liability", Class: "loan", Builtin: true},
		{Label: "Money lent", Nature: "asset", Class: "receivable", Builtin: true},
		{Label: "Crypto wallet", Nature: "asset", Class: "investment", AssetClass: "equity", Uses: 1}, {Label: "Bullion", Nature: "asset", Class: "investment", AssetClass: "gold"},
	}
	categories = nil
	for _, c := range []struct {
		name string
		uses int
	}{{"Rent", 12}, {"Groceries", 18}, {"Utilities", 11}, {"Dining out", 9}, {"Transport", 6}, {"Health", 4}, {"Shopping", 5}, {"Family transfer", 3}, {"Other", 2}} {
		categories = append(categories, Category{Name: c.name, Type: "expense", Uses: c.uses})
	}
	categories = append(categories, Category{Name: "Gym", Type: "expense", Archived: true})
	for _, n := range []string{"Salary", "Side income", "Interest", "Dividends", "Rent received", "Other income"} {
		categories = append(categories, Category{Name: n, Type: "income"})
	}
}

var errName = errors.New("Name is required.")

// ---- profiles

// AllProfiles lists every profile, archived ones too, in creation order.
func AllProfiles() []Profile {
	setMu.RLock()
	defer setMu.RUnlock()
	return append([]Profile(nil), profiles...)
}

// ActiveProfiles are the profiles that appear in the Scope switcher.
func ActiveProfiles() []Profile {
	var out []Profile
	for _, p := range AllProfiles() {
		if !p.Archived {
			out = append(out, p)
		}
	}
	return out
}

func profileNameTaken(name, exceptID string) bool {
	for _, p := range profiles { // archived names stay reserved
		if p.ID != exceptID && strings.EqualFold(p.Name, name) {
			return true
		}
	}
	return false
}

func AddProfile(name string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	switch {
	case name == "":
		return errName
	case profileNameTaken(name, ""):
		return errors.New("A profile with this name already exists.")
	}
	id := uniqueID(slugOf(name), func(id string) bool {
		for _, p := range profiles {
			if p.ID == id {
				return true
			}
		}
		return false
	})
	profiles = append(profiles, Profile{Name: name, ID: id})
	return nil
}

func RenameProfile(id, name string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	switch {
	case name == "":
		return errName
	case profileNameTaken(name, id):
		return errors.New("A profile with this name already exists.")
	}
	for i := range profiles {
		if profiles[i].ID == id {
			profiles[i].Name = name
			return nil
		}
	}
	return errors.New("Unknown profile.")
}

func SetProfileArchived(id string, archived bool, on string) error {
	setMu.Lock()
	defer setMu.Unlock()
	for i := range profiles {
		if profiles[i].ID == id {
			profiles[i].Archived, profiles[i].ArchivedOn = archived, ""
			if archived {
				profiles[i].ArchivedOn = on
			}
			return nil
		}
	}
	return errors.New("Unknown profile.")
}

// ---- tags

func AllTags() []Tag {
	setMu.RLock()
	defer setMu.RUnlock()
	return append([]Tag(nil), tags...)
}

// ActiveTags are the tags an account can pick.
func ActiveTags() []string {
	var out []string
	for _, t := range AllTags() {
		if !t.Archived {
			out = append(out, t.Name)
		}
	}
	return out
}

func tagTaken(name string) bool {
	for _, t := range tags {
		if strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

func AddTag(name string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	switch {
	case name == "":
		return errName
	case tagTaken(name):
		return errors.New("This tag already exists.")
	}
	tags = append(tags, Tag{Name: name})
	return nil
}

func RenameTag(old, name string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	if name == "" {
		return errName
	}
	if !strings.EqualFold(old, name) && tagTaken(name) {
		return errors.New("This tag already exists.")
	}
	for i := range tags {
		if tags[i].Name == old {
			tags[i].Name = name
			return nil
		}
	}
	return errors.New("Unknown tag.")
}

func SetTagArchived(name string, archived bool) error {
	setMu.Lock()
	defer setMu.Unlock()
	for i := range tags {
		if tags[i].Name == name {
			tags[i].Archived = archived
			return nil
		}
	}
	return errors.New("Unknown tag.")
}

// ---- categories

// AllCategories lists one type's categories (expense or income), archived ones too.
func AllCategories(typ string) []Category {
	setMu.RLock()
	defer setMu.RUnlock()
	var out []Category
	for _, c := range categories {
		if c.Type == typ {
			out = append(out, c)
		}
	}
	return out
}

// ActiveCategories are the names offered for new entries; archived ones stay on old expenses.
func ActiveCategories(typ string) []string {
	var out []string
	for _, c := range AllCategories(typ) {
		if !c.Archived {
			out = append(out, c.Name)
		}
	}
	return out
}

func catTaken(name, typ string) bool {
	for _, c := range categories {
		if c.Type == typ && strings.EqualFold(c.Name, name) {
			return true
		}
	}
	return false
}

func AddCategory(name, typ string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	switch {
	case name == "":
		return errName
	case typ != "expense" && typ != "income":
		return errors.New("Choose expense or income.")
	case catTaken(name, typ):
		return errors.New("This category already exists.")
	}
	categories = append(categories, Category{Name: name, Type: typ})
	return nil
}

func RenameCategory(old, typ, name string) error {
	name = strings.TrimSpace(name)
	setMu.Lock()
	defer setMu.Unlock()
	if name == "" {
		return errName
	}
	if !strings.EqualFold(old, name) && catTaken(name, typ) {
		return errors.New("This category already exists.")
	}
	for i := range categories {
		if categories[i].Name == old && categories[i].Type == typ {
			categories[i].Name = name
			return nil
		}
	}
	return errors.New("Unknown category.")
}

func SetCategoryArchived(name, typ string, archived bool) error {
	setMu.Lock()
	defer setMu.Unlock()
	for i := range categories {
		if categories[i].Name == name && categories[i].Type == typ {
			categories[i].Archived = archived
			return nil
		}
	}
	return errors.New("Unknown category.")
}

func slugOf(s string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func uniqueID(base string, taken func(string) bool) string {
	if base == "" {
		base = "profile"
	}
	id := base
	for n := 2; taken(id); n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	return id
}

// ---- account kinds

func AllKinds() []AccountKind {
	setMu.RLock()
	defer setMu.RUnlock()
	return append([]AccountKind(nil), kinds...)
}

func kindIndex(label string) int {
	for i, k := range kinds {
		if k.Label == label {
			return i
		}
	}
	return -1
}

// checkKind applies the add and edit rules; old is the label being edited ("" when adding).
func checkKind(old string, k AccountKind) error {
	switch {
	case k.Label == "":
		return errors.New("Label is required.")
	case k.Nature == "liability" && k.Class != "cash" && k.Class != "loan":
		return errors.New("a liability must be cash or loan")
	case k.Class == "receivable" && k.Nature != "asset":
		return errors.New("receivable must be an asset")
	}
	for _, o := range kinds {
		if !o.Archived && o.Label != old && strings.EqualFold(o.Label, k.Label) {
			return errors.New("This kind already exists.")
		}
	}
	return nil
}

func AddKind(k AccountKind) error {
	k.Label = strings.TrimSpace(k.Label)
	setMu.Lock()
	defer setMu.Unlock()
	if err := checkKind("", k); err != nil {
		return err
	}
	kinds = append(kinds, k)
	return nil
}

// EditKind changes the label always, and the rest only while no account uses the kind.
func EditKind(old string, k AccountKind) error {
	k.Label = strings.TrimSpace(k.Label)
	setMu.Lock()
	defer setMu.Unlock()
	i := kindIndex(old)
	if i < 0 || kinds[i].Builtin {
		return errors.New("Unknown kind.")
	}
	if err := checkKind(old, k); err != nil {
		return err
	}
	if kinds[i].Uses > 0 && (k.Nature != kinds[i].Nature || k.Class != kinds[i].Class || k.AssetClass != kinds[i].AssetClass) {
		return errors.New("accounts use this kind, so its nature, class and asset class are locked")
	}
	kinds[i].Label, kinds[i].Nature, kinds[i].Class, kinds[i].AssetClass = k.Label, k.Nature, k.Class, k.AssetClass
	return nil
}

func SetKindArchived(label string, archived bool) error {
	setMu.Lock()
	defer setMu.Unlock()
	if i := kindIndex(label); i >= 0 && !kinds[i].Builtin {
		kinds[i].Archived = archived
		return nil
	}
	return errors.New("Unknown kind.")
}

func DeleteKind(label string) error {
	setMu.Lock()
	defer setMu.Unlock()
	i := kindIndex(label)
	switch {
	case i < 0 || kinds[i].Builtin:
		return errors.New("Unknown kind.")
	case kinds[i].Uses > 0:
		return errors.New("accounts use this kind; archive it instead")
	}
	kinds = append(kinds[:i], kinds[i+1:]...)
	return nil
}
