package view

type Pair struct{ K, V string }

type SetMenu struct {
	Key, Label, Icon string
	OwnerOnly        bool
	Divider          bool // a rule before this entry
}

// SetRow is one line of the Profiles, Tags and Categories lists. EditHref opens the edit drawer;
// the archive button posts Hidden to ArchiveAction.
type SetRow struct {
	Name, Icon, Meta, EditHref, ArchiveAction string
	Archived                                  bool
	Hidden                                    []Pair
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

type MarketInfo struct{ Market, Currency, Pack, Catalogue, App, Overlay string }

// SettingsPage is the Settings shell plus one section's content.
type SettingsPage struct {
	Section, Heading, AddLabel, AddHref, Note, CatType string
	Owner, Explicit                                    bool // Explicit: the URL named the section
	Menu                                               []SetMenu
	Rows                                               []SetRow
	Logins                                             []LoginRow
	My                                                 MyLogin
	Backup                                             BackupInfo
	Market                                             MarketInfo
}

// SettingsDrawer is the add/edit drawer shared by Profiles, Tags, Categories and Logins.
type SettingsDrawer struct {
	Title, Action, NameLabel, Name, Type, Username, PasswordLabel, Note, Submit string
	Hidden                                                                      []Pair
	ShowName, ShowType, ShowUsername, ShowPassword                              bool
	Errors                                                                      map[string]string
}

// PickRow is one profile on the "Whose snapshot?" page.
type PickRow struct {
	Slug, Name, Initials, Last string
	Due                        bool
}
