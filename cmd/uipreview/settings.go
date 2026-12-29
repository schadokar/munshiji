package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/version"
)

const currentSchema = 1 // the schema version a backup manifest is checked against (D-020)

type settingsView struct {
	shellPage
	view.SettingsPage
}

var menu = []view.SetMenu{
	{Key: "mylogin", Label: "My login"}, {Key: "profiles", Label: "Profiles"}, {Key: "tags", Label: "Tags"}, {Key: "categories", Label: "Categories"},
	{Key: "kinds", Label: "Account kinds", OwnerOnly: true},
	{Key: "logins", Label: "Logins", OwnerOnly: true, Divider: true}, {Key: "backup", Label: "Backup & data", OwnerOnly: true},
	{Key: "market", Label: "Market", Divider: true},
}

var ownerOnly = map[string]bool{"kinds": true, "logins": true, "backup": true}

func (a *app) isOwner(user string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.users[user] != nil && a.users[user].owner
}

// settingsGuard is guarded, plus a 403 for members on owner-only routes (hidden in the menu, refused here).
func (a *app) settingsGuard(ownerRoute bool, h func(w http.ResponseWriter, r *http.Request, user string)) http.HandlerFunc {
	return a.guarded(func(w http.ResponseWriter, r *http.Request, user string) {
		if ownerRoute && !a.isOwner(user) {
			http.Error(w, "Only the owner can do this.", http.StatusForbidden)
			return
		}
		h(w, r, user)
	})
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + one + "s"
}

func (a *app) menuFor(owner bool) []view.SetMenu {
	var out []view.SetMenu
	for _, m := range menu {
		if !m.OwnerOnly || owner {
			out = append(out, m)
		}
	}
	return out
}

func (a *app) flashURL(section string) string { return "/settings/" + section }

// settingsPage shows one section; /settings is Profiles.
func (a *app) settingsPage(w http.ResponseWriter, r *http.Request, user string) {
	a.renderSettings(w, r, user, 200, r.PathValue("section"), nil)
}

func (a *app) renderSettings(w http.ResponseWriter, r *http.Request, user string, status int, section string, edit func(*view.SettingsPage)) {
	if section == "" {
		section = "profiles"
	}
	owner := a.isOwner(user)
	known := false
	for _, m := range menu {
		known = known || m.Key == section
	}
	if !known {
		http.NotFound(w, r)
		return
	}
	if ownerOnly[section] && !owner {
		http.Error(w, "Only the owner can open this.", http.StatusForbidden)
		return
	}
	pg := view.SettingsPage{Section: section, Owner: owner, Menu: a.menuFor(owner)}
	accts := a.accountsSnapshot()
	switch section {
	case "mylogin":
		pg.Heading = "My login"
		role := "member"
		if owner {
			role = "owner"
		}
		a.mu.Lock()
		n := 0
		for _, s := range a.sessions {
			if s.user == user {
				n++
			}
		}
		a.mu.Unlock()
		pg.My = view.MyLogin{Username: user, Role: role, Sessions: n}
		if r.URL.Query().Get("changed") == "1" {
			pg.My.Notice = "Password changed."
		}
		if r.URL.Query().Get("others") == "1" {
			pg.My.Notice = "Other sessions signed out."
		}
	case "profiles":
		pg.Heading, pg.AddLabel, pg.AddHref = "Profiles", "+ Add profile", "/settings/drawer?kind=profile"
		pg.Note = "Archived profiles keep their data but leave the Household view."
		for _, p := range fixtures.AllProfiles() {
			n := 0
			for _, x := range accts {
				if x.Owner == p.ID && !x.Archived {
					n++
				}
			}
			meta := plural(n, "account")
			switch _, d, ok := fixtures.LastCheckin(p.ID); {
			case p.Archived:
				meta += " · archived " + p.ArchivedOn
			case ok:
				meta += " · last check-in " + d.Format("2 Jan")
			default:
				meta += " · no check-in yet"
			}
			pg.Rows = append(pg.Rows, view.SetRow{Name: p.Name, Meta: meta, Archived: p.Archived, EditHref: "/settings/drawer?kind=profile&id=" + p.ID,
				ArchiveAction: "/settings/profiles/archive", Hidden: []view.Pair{{K: "id", V: p.ID}}})
		}
	case "tags":
		pg.Heading, pg.AddLabel, pg.AddHref = "Tags", "+ Add tag", "/settings/drawer?kind=tag"
		pg.Note = "One tag per account. Used to group accounts on Accounts and in Reports."
		for _, t := range fixtures.AllTags() {
			n := 0
			for _, x := range accts {
				if x.Tag == t.Name && !x.Archived {
					n++
				}
			}
			pg.Rows = append(pg.Rows, view.SetRow{Name: t.Name, Meta: plural(n, "account"), Archived: t.Archived,
				EditHref: "/settings/drawer?kind=tag&name=" + url.QueryEscape(t.Name), ArchiveAction: "/settings/tags/archive", Hidden: []view.Pair{{K: "name", V: t.Name}}})
		}
	case "categories":
		pg.CatType = "expense"
		if r.URL.Query().Get("type") == "income" {
			pg.CatType = "income"
		}
		pg.Heading, pg.AddLabel, pg.AddHref = "Categories", "+ Add category", "/settings/drawer?kind=category&type="+pg.CatType
		pg.Note = "Seeded from the India pack, then yours to edit. Archived categories stay on old expenses but are not offered for new ones."
		for _, c := range fixtures.AllCategories(pg.CatType) {
			meta := "no uses yet"
			if c.Uses > 0 {
				meta = plural(c.Uses, "use")
			}
			pg.Rows = append(pg.Rows, view.SetRow{Name: c.Name, Meta: meta, Archived: c.Archived,
				EditHref:      "/settings/drawer?kind=category&type=" + c.Type + "&name=" + url.QueryEscape(c.Name),
				ArchiveAction: "/settings/categories/archive", Hidden: []view.Pair{{K: "name", V: c.Name}, {K: "type", V: c.Type}}})
		}
	case "kinds":
		pg.Heading, pg.AddLabel, pg.AddHref = "Account kinds", "+ Add kind", "/settings/drawer?kind=kind"
		pg.Note = "Built-in kinds come with the India pack. Your own kinds can be renamed any time; nature, class and asset class lock once an account uses the kind. Archived kinds are not offered for new accounts."
		for _, k := range fixtures.AllKinds() {
			row := view.SetRow{Name: k.Label, Meta: strings.ToUpper(k.Nature[:1]) + k.Nature[1:] + " · " + k.Class, Archived: k.Archived, Builtin: k.Builtin}
			if !k.Builtin {
				row.Hidden = []view.Pair{{K: "label", V: k.Label}}
				row.EditHref, row.ArchiveAction = "/settings/drawer?kind=kind&label="+url.QueryEscape(k.Label), "/settings/kinds/archive"
				if k.Uses > 0 {
					row.Meta += " · in use"
				} else {
					row.DeleteAction = "/settings/kinds/delete"
				}
			}
			pg.Rows = append(pg.Rows, row)
		}
	case "logins":
		pg.Heading = "Logins"
		a.mu.Lock()
		for _, name := range sortedUsers(a.users) {
			u := a.users[name]
			pg.Logins = append(pg.Logins, view.LoginRow{Username: name, Owner: u.owner, Last: a.lastSignIn(u.last)})
		}
		a.mu.Unlock()
	case "backup":
		pg.Heading = "Backup & data"
		a.mu.Lock()
		pg.Backup = view.BackupInfo{Folder: a.autoDir, Keep: a.autoKeep, ExportFrom: "2026-04", ExportTo: "2026-11"}
		for _, b := range a.backups {
			pg.Backup.Recent = append(pg.Backup.Recent, view.BackupItem{Name: b.name, At: b.at.Format("02 Jan 2006 15:04")})
		}
		a.mu.Unlock()
		for _, p := range fixtures.ActiveProfiles() {
			pg.Backup.Profiles = append(pg.Backup.Profiles, view.Opt{ID: p.Slug(), Name: p.Name})
		}
	case "market":
		pg.Heading = "Market"
		pg.Market = view.MarketInfo{Market: "India", Currency: "INR (₹) · Indian digit grouping", Pack: "in.yaml · pack version 1",
			Catalogue: "version " + a.catVer + " · banks, brokerages, mutual funds (Direct + Growth)", App: versionLabel()}
	}
	if edit != nil {
		edit(&pg)
	}
	sp := newShell(r, user)
	sp.Title = "Settings"
	a.render(w, status, "settings.html", settingsView{sp, pg})
}

func sortedUsers(m map[string]*account) []string {
	var names []string
	for n, u := range m {
		if u.owner { // the owner first
			names = append([]string{n}, names...)
		} else {
			names = append(names, n)
		}
	}
	rest := names[1:]
	for i := range rest {
		for j := i + 1; j < len(rest); j++ {
			if rest[j] < rest[i] {
				rest[i], rest[j] = rest[j], rest[i]
			}
		}
	}
	return names
}

func (a *app) lastSignIn(t time.Time) string {
	switch now := a.now(); {
	case t.IsZero():
		return "never signed in"
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return "last sign-in today " + t.Format("15:04")
	}
	return "last sign-in " + t.Format("2 Jan")
}

// ---- My login

func (a *app) changePassword(w http.ResponseWriter, r *http.Request, user string) {
	r.ParseForm()
	fail := func(msg string) {
		a.renderSettings(w, r, user, http.StatusUnprocessableEntity, "mylogin", func(p *view.SettingsPage) { p.My.Error = msg })
	}
	a.mu.Lock()
	cur := a.users[user].pass
	a.mu.Unlock()
	switch {
	case r.PostFormValue("current") != cur:
		fail("The current password is wrong.")
		return
	case len(r.PostFormValue("new")) < minPassword:
		fail("The new password must be at least 8 characters.")
		return
	case r.PostFormValue("new") != r.PostFormValue("confirm"):
		fail("The new passwords do not match.")
		return
	}
	a.mu.Lock()
	a.users[user].pass = r.PostFormValue("new")
	a.mu.Unlock()
	if r.PostFormValue("signout_others") != "" {
		c, _ := r.Cookie("session")
		a.endSessions(user, c.Value)
	}
	http.Redirect(w, r, "/settings/mylogin?changed=1", http.StatusSeeOther)
}

func (a *app) signOutOthers(w http.ResponseWriter, r *http.Request, user string) {
	c, _ := r.Cookie("session")
	a.endSessions(user, c.Value)
	http.Redirect(w, r, "/settings/mylogin?others=1", http.StatusSeeOther)
}

// ---- drawers

func (a *app) settingsDrawer(w http.ResponseWriter, r *http.Request, user string) {
	q := r.URL.Query()
	d := view.SettingsDrawer{ShowName: true, NameLabel: "Name", Name: q.Get("name")}
	switch q.Get("kind") {
	case "profile":
		d.Title, d.Action = "Add profile", "/settings/profiles"
		if id := q.Get("id"); id != "" {
			d.Title, d.Hidden = "Edit profile", []view.Pair{{K: "id", V: id}}
			for _, p := range fixtures.AllProfiles() {
				if p.ID == id {
					d.Name = p.Name
				}
			}
		}
	case "tag":
		d.Title, d.Action = "Add tag", "/settings/tags"
		if q.Get("name") != "" {
			d.Title, d.Hidden = "Edit tag", []view.Pair{{K: "old", V: q.Get("name")}}
		}
	case "category":
		d.Title, d.Action, d.ShowType, d.Type = "Add category", "/settings/categories", true, q.Get("type")
		if d.Type != "income" {
			d.Type = "expense"
		}
		if q.Get("name") != "" {
			d.Title, d.Hidden = "Edit category", []view.Pair{{K: "old", V: q.Get("name")}}
		}
	case "kind":
		if !a.isOwner(user) {
			http.Error(w, "Only the owner can do this.", http.StatusForbidden)
			return
		}
		d.Title, d.Action, d.NameLabel = "Add account kind", "/settings/kinds", "Label"
		k := fixtures.AccountKind{Nature: "asset", Class: "cash"}
		for _, o := range fixtures.AllKinds() {
			if q.Get("label") != "" && o.Label == q.Get("label") && !o.Builtin {
				k = o
				d.Title, d.Hidden = "Edit account kind", []view.Pair{{K: "old", V: o.Label}}
			}
		}
		d.Name, d.Kind = k.Label, kindForm(k)
	case "login", "reset":
		if !a.isOwner(user) {
			http.Error(w, "Only the owner can do this.", http.StatusForbidden)
			return
		}
		d.ShowName, d.ShowPassword = false, true
		if q.Get("kind") == "login" {
			d.Title, d.Action, d.ShowUsername, d.PasswordLabel = "Add login", "/settings/logins", true, "Temporary password"
			d.Note = "They see every profile; only you can manage logins and backups."
		} else {
			d.Title, d.Action, d.PasswordLabel = "Reset password · "+q.Get("username"), "/settings/logins/reset", "New temporary password"
			d.Hidden = []view.Pair{{K: "username", V: q.Get("username")}}
			d.Note = "Their current sessions are signed out."
		}
	default:
		http.NotFound(w, r)
		return
	}
	a.block(w, 200, "setdrawer", d)
}

// drawerError re-renders the drawer with what was typed (X-14).
func (a *app) drawerError(w http.ResponseWriter, d view.SettingsDrawer, errs map[string]string) {
	d.Errors = errs
	a.block(w, http.StatusUnprocessableEntity, "setdrawer", d)
}

func (a *app) done(w http.ResponseWriter, r *http.Request, to string) {
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", to)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// ---- profiles, tags, categories

func (a *app) saveProfile(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	id, name := r.PostFormValue("id"), r.PostFormValue("name")
	var err error
	d := view.SettingsDrawer{Title: "Add profile", Action: "/settings/profiles", ShowName: true, NameLabel: "Name", Name: name}
	if id == "" {
		err = fixtures.AddProfile(name)
	} else {
		d.Title, d.Hidden = "Edit profile", []view.Pair{{K: "id", V: id}}
		err = fixtures.RenameProfile(id, name)
	}
	if err != nil {
		a.drawerError(w, d, map[string]string{"name": err.Error()})
		return
	}
	a.done(w, r, "/settings/profiles")
}

func (a *app) archiveProfile(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	if err := fixtures.SetProfileArchived(r.PostFormValue("id"), r.PostFormValue("archived") == "1", a.now().Format("Jan 2006")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/settings/profiles", http.StatusSeeOther)
}

func (a *app) saveTag(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	old, name := r.PostFormValue("old"), strings.TrimSpace(r.PostFormValue("name"))
	var err error
	d := view.SettingsDrawer{Title: "Add tag", Action: "/settings/tags", ShowName: true, NameLabel: "Tag", Name: name}
	if old == "" {
		err = fixtures.AddTag(name)
	} else {
		d.Title, d.Hidden = "Edit tag", []view.Pair{{K: "old", V: old}}
		if err = fixtures.RenameTag(old, name); err == nil { // every tagged account shows the new name
			a.mu.Lock()
			for i := range a.accts {
				if a.accts[i].Tag == old {
					a.accts[i].Tag = name
				}
			}
			a.mu.Unlock()
		}
	}
	if err != nil {
		a.drawerError(w, d, map[string]string{"name": err.Error()})
		return
	}
	a.done(w, r, "/settings/tags")
}

func (a *app) archiveTag(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	if err := fixtures.SetTagArchived(r.PostFormValue("name"), r.PostFormValue("archived") == "1"); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/settings/tags", http.StatusSeeOther)
}

func (a *app) saveCategory(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	old, name, typ := r.PostFormValue("old"), strings.TrimSpace(r.PostFormValue("name")), r.PostFormValue("type")
	var err error
	d := view.SettingsDrawer{Title: "Add category", Action: "/settings/categories", ShowName: true, NameLabel: "Name", Name: name, ShowType: true, Type: typ}
	if old == "" {
		err = fixtures.AddCategory(name, typ)
	} else {
		d.Title, d.Hidden = "Edit category", []view.Pair{{K: "old", V: old}}
		err = fixtures.RenameCategory(old, typ, name)
	}
	if err != nil {
		a.drawerError(w, d, map[string]string{"name": err.Error()})
		return
	}
	a.done(w, r, "/settings/categories?type="+typ)
}

func (a *app) archiveCategory(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	typ := r.PostFormValue("type")
	if err := fixtures.SetCategoryArchived(r.PostFormValue("name"), typ, r.PostFormValue("archived") == "1"); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/settings/categories?type="+typ, http.StatusSeeOther)
}

func kindForm(k fixtures.AccountKind) *view.KindForm {
	return &view.KindForm{Locked: k.Uses > 0, Selects: []view.KindSelect{
		{Name: "nature", Label: "Nature", Value: k.Nature, Opts: []view.Pair{{K: "asset", V: "Asset"}, {K: "liability", V: "Liability"}}},
		{Name: "class", Label: "Class", Value: k.Class, Opts: []view.Pair{{K: "cash", V: "Cash"}, {K: "investment", V: "Investment"}, {K: "loan", V: "Loan"}, {K: "receivable", V: "Receivable"}}},
		{Name: "asset_class", Label: "Asset class (optional)", Value: k.AssetClass, Opts: []view.Pair{{K: "", V: "None"}, {K: "equity", V: "Equity"}, {K: "intl_equity", V: "International equity"}, {K: "debt", V: "Debt"}, {K: "gold", V: "Gold"}, {K: "cash", V: "Cash"}}},
	}}
}

func (a *app) saveKind(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	old := r.PostFormValue("old")
	k := fixtures.AccountKind{Label: strings.TrimSpace(r.PostFormValue("name")), Nature: r.PostFormValue("nature"), Class: r.PostFormValue("class"), AssetClass: r.PostFormValue("asset_class")}
	d := view.SettingsDrawer{Title: "Add account kind", Action: "/settings/kinds", ShowName: true, NameLabel: "Label", Name: k.Label, Kind: kindForm(k)}
	var err error
	if old == "" {
		err = fixtures.AddKind(k)
	} else {
		d.Title, d.Hidden = "Edit account kind", []view.Pair{{K: "old", V: old}}
		err = fixtures.EditKind(old, k)
	}
	if err != nil {
		a.drawerError(w, d, map[string]string{"name": err.Error()})
		return
	}
	a.done(w, r, "/settings/kinds")
}

func (a *app) archiveKind(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	if err := fixtures.SetKindArchived(r.PostFormValue("label"), r.PostFormValue("archived") == "1"); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	http.Redirect(w, r, "/settings/kinds", http.StatusSeeOther)
}

func (a *app) deleteKind(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	if err := fixtures.DeleteKind(r.PostFormValue("label")); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/settings/kinds", http.StatusSeeOther)
}

// ---- logins (owner)

var usernameRE = regexp.MustCompile(`^[a-z0-9._-]{2,32}$`)

func (a *app) addLogin(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	name, pass := strings.ToLower(strings.TrimSpace(r.PostFormValue("username"))), r.PostFormValue("password")
	d := view.SettingsDrawer{Title: "Add login", Action: "/settings/logins", ShowUsername: true, ShowPassword: true, Username: name,
		PasswordLabel: "Temporary password", Note: "They see every profile; only you can manage logins and backups."}
	errs := map[string]string{}
	a.mu.Lock()
	taken := a.users[name] != nil
	a.mu.Unlock()
	switch {
	case !usernameRE.MatchString(name):
		errs["username"] = "Use 2 to 32 letters, digits, dots, dashes or underscores."
	case taken:
		errs["username"] = "This username is taken."
	}
	if len(pass) < minPassword {
		errs["password"] = "At least 8 characters."
	}
	if len(errs) > 0 {
		a.drawerError(w, d, errs)
		return
	}
	a.mu.Lock()
	a.users[name] = &account{pass: pass}
	a.mu.Unlock()
	a.done(w, r, "/settings/logins")
}

func (a *app) resetLogin(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	name, pass := r.PostFormValue("username"), r.PostFormValue("password")
	d := view.SettingsDrawer{Title: "Reset password · " + name, Action: "/settings/logins/reset", ShowPassword: true, PasswordLabel: "New temporary password",
		Hidden: []view.Pair{{K: "username", V: name}}, Note: "Their current sessions are signed out."}
	a.mu.Lock()
	u := a.users[name]
	a.mu.Unlock()
	switch {
	case u == nil:
		http.NotFound(w, r)
		return
	case u.owner:
		a.drawerError(w, d, map[string]string{"password": "The owner's password is reset with the command line (munshiji reset-password)."})
		return
	case len(pass) < minPassword:
		a.drawerError(w, d, map[string]string{"password": "At least 8 characters."})
		return
	}
	a.mu.Lock()
	u.pass = pass
	a.mu.Unlock()
	a.endSessions(name, "")
	a.done(w, r, "/settings/logins")
}

func (a *app) removeLogin(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	name := r.PostFormValue("username")
	a.mu.Lock()
	u := a.users[name]
	if u != nil && !u.owner {
		delete(a.users, name)
	}
	a.mu.Unlock()
	switch {
	case u == nil:
		http.NotFound(w, r)
	case u.owner:
		http.Error(w, "The owner login cannot be removed.", http.StatusUnprocessableEntity)
	default:
		a.endSessions(name, "")
		http.Redirect(w, r, "/settings/logins", http.StatusSeeOther)
	}
}

// ---- backup and data (owner)

func (a *app) manifest() []byte {
	b, _ := json.Marshal(map[string]any{"app_version": version.Version, "schema_version": currentSchema, "created_at": a.now().UTC().Format(time.RFC3339)})
	return b
}

func zipTo(w http.ResponseWriter, filename string, files map[string][]byte, order []string) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range order {
		f, _ := zw.Create(n)
		f.Write(files[n])
	}
	zw.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Write(buf.Bytes())
}

// downloadBackup is "Backup now" (D-018): a database snapshot and a manifest.
func (a *app) downloadBackup(w http.ResponseWriter, r *http.Request, _ string) {
	files := map[string][]byte{"db.sqlite": []byte("SQLite format 3 (preview snapshot)"), "manifest.json": a.manifest()}
	zipTo(w, "munshiji-"+a.now().Format("20060102-1504")+".zip", files, []string{"db.sqlite", "manifest.json"})
}

func (a *app) saveAuto(w http.ResponseWriter, r *http.Request, user string) {
	r.ParseForm()
	folder, keepText := strings.TrimSpace(r.PostFormValue("folder")), r.PostFormValue("keep")
	keep, err := strconv.Atoi(keepText)
	msg := ""
	switch {
	case folder == "":
		msg = "Choose a folder."
	case err != nil || keep < 1 || keep > 365:
		msg = "Keep a number of backups from 1 to 365."
	}
	if msg != "" {
		a.renderSettings(w, r, user, http.StatusUnprocessableEntity, "backup", func(p *view.SettingsPage) {
			p.Backup.Error, p.Backup.Folder = msg, folder
			p.Backup.Keep, _ = strconv.Atoi(keepText)
		})
		return
	}
	a.mu.Lock()
	a.autoDir, a.autoKeep = folder, keep
	if len(a.backups) > keep { // only the newest N are kept
		a.backups = a.backups[:keep]
	}
	a.mu.Unlock()
	http.Redirect(w, r, "/settings/backup", http.StatusSeeOther)
}

// restore replaces everything after checks and a safety snapshot (D-020). The preview only checks the
// file, records the snapshot and signs everyone out.
func (a *app) restore(w http.ResponseWriter, r *http.Request, user string) {
	fail := func(msg string) {
		a.renderSettings(w, r, user, http.StatusUnprocessableEntity, "backup", func(p *view.SettingsPage) { p.Backup.RestoreError = msg })
	}
	r.ParseMultipartForm(32 << 20)
	if r.FormValue("confirm") != "RESTORE" {
		fail("Type RESTORE to confirm.")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		fail("Choose a backup file.")
		return
	}
	defer file.Close()
	data, _ := io.ReadAll(file)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		fail("That file is not a munshiji backup (it is not a zip).")
		return
	}
	var man struct {
		SchemaVersion int `json:"schema_version"`
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			rc, _ := f.Open()
			found = json.NewDecoder(rc).Decode(&man) == nil
			rc.Close()
		}
	}
	switch {
	case !found:
		fail("That backup has no readable manifest.")
		return
	case man.SchemaVersion > currentSchema:
		fail(fmt.Sprintf("This backup is from a newer version of munshiji (schema %d, this app has %d). Update the app first; nothing was changed.", man.SchemaVersion, currentSchema))
		return
	}
	a.mu.Lock()
	now := a.now()
	a.backups = append([]backupItem{{"munshiji-pre-restore-" + now.Format("20060102-1504") + ".zip", now}}, a.backups...)
	a.sessions = map[string]sess{}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// exportCSV is the CSV export (D-019): transactions and investment flows for a month range and profile.
func (a *app) exportCSV(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	from, err1 := time.Parse("2006-01", q.Get("from"))
	to, err2 := time.Parse("2006-01", q.Get("to"))
	if err1 != nil || err2 != nil {
		http.Error(w, "Choose a from and a to month.", http.StatusBadRequest)
		return
	}
	profile := q.Get("profile")
	if _, ok := fixtures.ProfileBySlug(profile); !ok {
		profile = "all"
	}
	tx, fl := fixtures.ExportCSV(profile, from, to)
	zipTo(w, "munshiji-export-"+from.Format("2006-01")+"-"+to.Format("2006-01")+".zip",
		map[string][]byte{"transactions.csv": []byte(tx), "checkin_flows.csv": []byte(fl)}, []string{"transactions.csv", "checkin_flows.csv"})
}
