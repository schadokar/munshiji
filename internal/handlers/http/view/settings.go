package view

type Pair struct{ K, V string }

type SetMenu struct {
	Key, Label, Icon string
	OwnerOnly        bool
	Divider          bool // a rule before this entry
}

// SetRow is one line of the Profiles, Tags and Categories lists. EditHref opens the edit drawer;
// the archive button posts Hidden to ArchiveAction; HouseholdAction (profiles only, "" = none) does the same for Include/Exclude.
type SetRow struct {
	Name, Icon, Meta, EditHref, ArchiveAction, HouseholdAction, DeleteAction string
	Archived, Excluded, Builtin                                              bool // Builtin: a pack kind, no controls
	Hidden                                                                   []Pair
}

type LoginRow struct {
	Username, Last string
	Owner          bool
}

type MyLogin struct {
	Username, Role string
	Sessions       int
	Error, Notice  string
}

type BackupItem struct{ Name, At string }

type BackupInfo struct {
	Folder               string
	Keep                 int
	Recent               []BackupItem
	ExportFrom, ExportTo string
	Profiles             []Opt
	Error, RestoreError  string
	DataFolder           string // "" = no control (demo)
	FolderLocked         bool
}

type MarketInfo struct{ Market, Currency, Pack, Catalogue, App string }

// SettingsPage is the Settings shell plus one section's content.
type SettingsPage struct {
	Section, Heading, AddLabel, AddHref, Note, CatType, Error string
	Owner, Explicit                                           bool // Explicit: the URL named the section
	Menu                                                      []SetMenu
	Rows                                                      []SetRow
	Logins                                                    []LoginRow
	My                                                        MyLogin
	Backup                                                    BackupInfo
	Market                                                    MarketInfo
}

// SettingsDrawer is the add/edit drawer shared by Profiles, Tags, Categories and Logins.
type SettingsDrawer struct {
	Title, Action, NameLabel, Name, Type, Username, PasswordLabel, Note, Submit string
	Hidden                                                                      []Pair
	ShowName, ShowType, ShowUsername, ShowPassword                              bool
	Errors                                                                      map[string]string
	Folder                                                                      *FolderChoice // the data folder drawer (D-138)
	Kind                                                                        *KindForm     // the account kind drawer (D-147)
}

// KindForm is the selects of the account kind drawer; Locked disables them while accounts use the kind.
type KindForm struct {
	Locked  bool
	Selects []KindSelect
}

type KindSelect struct {
	Name, Label, Value string
	Opts               []Pair
}

// FolderChoice is the data folder shown as its name (full path on hover) plus the hidden field a pick fills.
// Go names the submit button to enable by out-of-band swap; Disabled keeps it off (the folder is unchanged).
// Without Pick the field is a plain text input.
type FolderChoice struct {
	Path, Go       string
	Pick, Disabled bool
}

// PickRow is one profile on the "Whose snapshot?" page.
type PickRow struct {
	Slug, Name, Initials, Last string
	Due                        bool
}
