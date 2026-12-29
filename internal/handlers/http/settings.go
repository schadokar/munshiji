package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/auth"
)

type settingsView struct {
	shellPage
	view.SettingsPage
}

const maxUpload = 200 << 20 // a restore file may be at most 200 MB

var settingsMenu = []view.SetMenu{
	{Key: "mylogin", Icon: "user-round", Label: "My login"}, {Key: "profiles", Icon: "users", Label: "Profiles"}, {Key: "tags", Icon: "tag", Label: "Tags"}, {Key: "categories", Icon: "shapes", Label: "Categories"},
	{Key: "kinds", Icon: "landmark", Label: "Account kinds", OwnerOnly: true},
	{Key: "logins", Icon: "key-round", Label: "Logins", OwnerOnly: true, Divider: true}, {Key: "backup", Icon: "database-backup", Label: "Backup & data", OwnerOnly: true},
	{Key: "market", Icon: "globe", Label: "Market", Divider: true},
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + one + "s"
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	return s.renderSettings(w, r, c, http.StatusOK, r.PathValue("section"), nil)
}

// allScope covers every profile, archived too, for counting uses.
func (s *Server) allScope(r *http.Request) (models.Scope, []models.Profile, error) {
	ps, err := s.Household.ListProfiles(r.Context(), true)
	if err != nil || len(ps) == 0 {
		return models.Scope{}, ps, err
	}
	ids := make([]models.ID, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	sc, err := models.NewScope(ids...)
	return sc, ps, err
}

func (s *Server) renderSettings(w http.ResponseWriter, r *http.Request, c *reqCtx, status int, section string, edit func(*view.SettingsPage)) error {
	ctx := r.Context()
	if section == "" {
		section = "profiles"
	}
	known, ownerSection := false, false
	for _, m := range settingsMenu {
		if m.Key == section {
			known, ownerSection = true, m.OwnerOnly
		}
	}
	if !known {
		return models.ErrNotFound
	}
	owner := c.Login.IsOwner
	if ownerSection && !owner {
		return models.ErrForbidden
	}
	pg := view.SettingsPage{Section: section, Owner: owner, Explicit: r.PathValue("section") != "" || status != http.StatusOK}
	for _, m := range settingsMenu {
		if !m.OwnerOnly || owner {
			pg.Menu = append(pg.Menu, m)
		}
	}
	all, profiles, err := s.allScope(r)
	if err != nil {
		return err
	}
	var accts []models.AccountRow
	if all.IDs() != nil {
		if accts, err = s.Ledger.ListAccounts(ctx, all, false); err != nil {
			return err
		}
	}

	switch section {
	case "mylogin":
		pg.Heading = "My login"
		role := "member"
		if owner {
			role = "owner"
		}
		n, err := s.Auth.SessionCount(ctx, c.Login.ID)
		if err != nil {
			return err
		}
		pg.My = view.MyLogin{Username: c.Login.Username, Role: role, Sessions: n}
		if r.URL.Query().Get("changed") == "1" {
			pg.My.Notice = "Password changed. Your other sessions were signed out."
		}
		if r.URL.Query().Get("others") == "1" {
			pg.My.Notice = "Other sessions signed out."
		}
	case "profiles":
		pg.Heading, pg.AddLabel, pg.AddHref = "Profiles", "+ Add profile", "/settings/drawer?kind=profile"
		pg.Note = "Archived profiles keep their data but leave the Household view. Excluded profiles stay in the switcher but are left out of Household totals."
		for _, p := range profiles {
			n := 0
			for _, a := range accts {
				if a.ProfileID == p.ID {
					n++
				}
			}
			meta := plural(n, "account")
			row := view.SetRow{Name: p.Name, Archived: p.Archived, Excluded: !p.InHousehold, EditHref: "/settings/drawer?kind=profile&id=" + string(p.ID),
				ArchiveAction: "/settings/profiles/archive", Hidden: []view.Pair{{K: "id", V: string(p.ID)}}}
			if !p.Archived {
				row.HouseholdAction = "/settings/profiles/household"
			}
			last, err := s.Checkins.LatestCheckin(ctx, p.ID)
			switch {
			case p.Archived:
				meta += " · archived " + p.ArchivedAt.Format("Jan 2006")
			case err == nil:
				meta += " · last check-in " + parseDay(last.CheckedOn).Format("2 Jan")
			default:
				meta += " · no check-in yet"
			}
			row.Meta = meta
			pg.Rows = append(pg.Rows, row)
		}
	case "tags":
		pg.Heading, pg.AddLabel, pg.AddHref = "Tags", "+ Add tag", "/settings/drawer?kind=tag"
		pg.Note = "One tag per account. Used to group accounts on Accounts and in Reports."
		tags, err := s.Household.ListTags(ctx, true)
		if err != nil {
			return err
		}
		for _, t := range tags {
			n := 0
			for _, a := range accts {
				if a.TagID == t.ID {
					n++
				}
			}
			pg.Rows = append(pg.Rows, view.SetRow{Name: t.Name, Meta: plural(n, "account"), Archived: t.Archived,
				EditHref: "/settings/drawer?kind=tag&id=" + string(t.ID), ArchiveAction: "/settings/tags/archive", Hidden: []view.Pair{{K: "id", V: string(t.ID)}}})
		}
	case "categories":
		pg.CatType = "expense"
		if r.URL.Query().Get("type") == "income" {
			pg.CatType = "income"
		}
		pg.Heading, pg.AddLabel, pg.AddHref = "Categories", "+ Add category", "/settings/drawer?kind=category&type="+pg.CatType
		pg.Note = "Seeded from the India pack, then yours to edit. Archived categories stay on old expenses but are not offered for new ones."
		cats, err := s.Ledger.ListCategories(ctx, pg.CatType, true)
		if err != nil {
			return err
		}
		uses, err := s.categoryUses(r, all)
		if err != nil {
			return err
		}
		for _, ct := range cats {
			meta := "no uses yet"
			if n := uses[ct.ID]; n > 0 {
				meta = plural(n, "use")
			}
			pg.Rows = append(pg.Rows, view.SetRow{Name: ct.Name, Icon: iconOf(ct.Name), Meta: meta, Archived: ct.Archived, EditHref: "/settings/drawer?kind=category&type=" + ct.Type + "&id=" + string(ct.ID),
				ArchiveAction: "/settings/categories/archive", Hidden: []view.Pair{{K: "id", V: string(ct.ID)}, {K: "type", V: ct.Type}}})
		}
	case "kinds":
		pg.Heading, pg.AddLabel, pg.AddHref = "Account kinds", "+ Add kind", "/settings/drawer?kind=kind"
		pg.Note = "Built-in kinds come with the India pack. Your own kinds can be renamed any time; nature, class and asset class lock once an account uses the kind. Archived kinds are not offered for new accounts."
		if pg.Rows, err = s.kindRows(r); err != nil {
			return err
		}
	case "logins":
		pg.Heading = "Logins"
		logins, err := s.Auth.ListLogins(ctx, c.Login.ID)
		if err != nil {
			return err
		}
		for _, l := range logins {
			pg.Logins = append(pg.Logins, view.LoginRow{Username: l.Username, Owner: l.IsOwner, Last: s.lastSignIn(l.LastSeen)})
		}
	case "backup":
		pg.Heading = "Backup & data"
		dir, keep, err := s.Backup.Settings(ctx)
		if err != nil {
			return err
		}
		pg.Backup = view.BackupInfo{Folder: dir, Keep: keep}
		if s.DataFolder != nil {
			pg.Backup.DataFolder, pg.Backup.FolderLocked = s.DataFolder.Path(), s.DataFolder.Locked()
		}
		items, err := s.Backup.Recent(ctx)
		if err != nil {
			return err
		}
		for _, it := range items {
			pg.Backup.Recent = append(pg.Backup.Recent, view.BackupItem{Name: it.Name, At: it.At.Format("02 Jan 2006 15:04")})
		}
		to := time.Date(s.Clock.Now().Year(), s.Clock.Now().Month(), 1, 0, 0, 0, 0, time.UTC)
		if views, err := s.Checkins.List(ctx, all, "", ""); err == nil && len(views) > 0 {
			to, _ = time.Parse("2006-01", views[len(views)-1].CheckedOn[:7])
		}
		pg.Backup.ExportFrom, pg.Backup.ExportTo = to.AddDate(0, -5, 0).Format("2006-01"), to.Format("2006-01")
		for _, p := range c.Profiles {
			pg.Backup.Profiles = append(pg.Backup.Profiles, view.Opt{ID: string(p.ID), Name: p.Name})
		}
	case "market":
		pg.Heading = "Market"
		cv, err := s.Catalogue.Version(ctx)
		if err != nil {
			return err
		}
		pk := s.Market.Pack()
		pg.Market = view.MarketInfo{Market: "India", Currency: string(pk.BaseCurrency) + " (₹) · Indian digit grouping", Pack: "in.yaml (embedded)",
			Catalogue: "version " + cv + " · banks, brokerages, mutual funds (Direct + Growth)", App: s.versionLabel()}
	}
	if edit != nil {
		edit(&pg)
	}
	return s.render(w, status, "settings.html", settingsView{s.shell(r, c, "Settings"), pg})
}

// categoryUses counts how often each category appears in income lines and expenses.
func (s *Server) categoryUses(r *http.Request, all models.Scope) (map[models.ID]int, error) {
	uses := map[models.ID]int{}
	if all.IDs() == nil {
		return uses, nil
	}
	views, err := s.Checkins.List(r.Context(), all, "", "")
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		for _, l := range v.Income {
			uses[l.CategoryID]++
		}
		for _, t := range v.Transactions {
			if t.CategoryID != "" {
				uses[t.CategoryID]++
			}
		}
	}
	return uses, nil
}

func (s *Server) lastSignIn(t time.Time) string {
	now := s.Clock.Now().UTC()
	switch {
	case t.IsZero():
		return "never signed in"
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return "last sign-in today " + t.Format("15:04")
	}
	return "last sign-in " + t.Format("2 Jan")
}

// ---- My login (D-054)

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	fail := func(msg string) error {
		return s.renderSettings(w, r, c, http.StatusUnprocessableEntity, "mylogin", func(p *view.SettingsPage) { p.My.Error = msg })
	}
	if r.PostFormValue("current") == "" || r.PostFormValue("new") == "" || r.PostFormValue("confirm") == "" { // the form is novalidate
		return fail("Fill in all three fields.")
	}
	if r.PostFormValue("new") != r.PostFormValue("confirm") {
		return fail("The new passwords do not match.")
	}
	// A password change always ends the other sessions and keeps this one.
	err := s.Auth.ChangePassword(r.Context(), c.Login.ID, c.Token, r.PostFormValue("current"), r.PostFormValue("new"))
	switch {
	case errors.Is(err, auth.ErrBadCredentials):
		return fail("The current password is wrong.")
	case errors.Is(err, models.ErrInvalid):
		return fail(cleanMessage(err))
	case err != nil:
		return err
	}
	http.Redirect(w, r, "/settings/mylogin?changed=1", http.StatusSeeOther)
	return nil
}

func (s *Server) signOutOthers(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if err := s.Auth.SignOutOthers(r.Context(), c.Login.ID, c.Token); err != nil {
		return err
	}
	http.Redirect(w, r, "/settings/mylogin?others=1", http.StatusSeeOther)
	return nil
}

// ---- drawers

func (s *Server) settingsDrawer(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	q := r.URL.Query()
	d := view.SettingsDrawer{ShowName: true, NameLabel: "Name"}
	id := models.ID(q.Get("id"))
	switch q.Get("kind") {
	case "profile":
		d.Title, d.Action = "Add profile", "/settings/profiles"
		if id != "" {
			ps, err := s.Household.ListProfiles(ctx, true)
			if err != nil {
				return err
			}
			p, ok := profileNames(ps)[id]
			if !ok {
				return models.ErrNotFound
			}
			d.Title, d.Name, d.Hidden = "Edit profile", p, []view.Pair{{K: "id", V: string(id)}}
		}
	case "tag":
		d.Title, d.Action, d.NameLabel = "Add tag", "/settings/tags", "Tag"
		if id != "" {
			tags, err := s.Household.ListTags(ctx, true)
			if err != nil {
				return err
			}
			found := false
			for _, t := range tags {
				if t.ID == id {
					d.Title, d.Name, d.Hidden, found = "Edit tag", t.Name, []view.Pair{{K: "id", V: string(id)}}, true
				}
			}
			if !found {
				return models.ErrNotFound
			}
		}
	case "category":
		d.Title, d.Action, d.ShowType, d.Type = "Add category", "/settings/categories", true, q.Get("type")
		if d.Type != "income" {
			d.Type = "expense"
		}
		if id != "" {
			cats, err := s.Ledger.ListCategories(ctx, "", true)
			if err != nil {
				return err
			}
			found := false
			for _, ct := range cats {
				if ct.ID == id {
					d.Title, d.Name, d.Type, d.Hidden, found = "Edit category", ct.Name, ct.Type, []view.Pair{{K: "id", V: string(id)}}, true
				}
			}
			if !found {
				return models.ErrNotFound
			}
		}
	case "kind":
		if !c.Login.IsOwner {
			return models.ErrForbidden
		}
		var err error
		if d, err = s.kindDrawer(r, q.Get("id")); err != nil {
			return err
		}
	case "login", "reset":
		if !c.Login.IsOwner {
			return models.ErrForbidden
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
	case "datafolder":
		if s.DataFolder == nil || s.DataFolder.Locked() {
			return models.ErrNotFound
		}
		d = s.dataFolderDrawer(s.DataFolder.Path(), s.DataFolder.Path())
	default:
		return models.ErrNotFound
	}
	return s.block(w, http.StatusOK, "setdrawer", d)
}

// drawerError re-renders the drawer with what was typed (X-14).
func (s *Server) drawerError(w http.ResponseWriter, d view.SettingsDrawer, key string, err error) error {
	d.Errors = map[string]string{key: cleanMessage(err)}
	return s.block(w, http.StatusUnprocessableEntity, "setdrawer", d)
}

// refused is true for the errors a form can show back to its user.
func refused(err error) bool {
	return errors.Is(err, models.ErrInvalid) || errors.Is(err, models.ErrConflict)
}

// ---- profiles, tags, categories

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	id, name := models.ID(r.PostFormValue("id")), r.PostFormValue("name")
	d := view.SettingsDrawer{Title: "Add profile", Action: "/settings/profiles", ShowName: true, NameLabel: "Name", Name: name}
	var err error
	if id == "" {
		_, err = s.Household.CreateProfile(r.Context(), name)
	} else {
		d.Title, d.Hidden = "Edit profile", []view.Pair{{K: "id", V: string(id)}}
		err = s.Household.RenameProfile(r.Context(), id, name)
	}
	switch {
	case err == nil:
		return redirect(w, r, "/settings/profiles")
	case refused(err):
		return s.drawerError(w, d, "name", err)
	}
	return err
}

// setArchived reads id and archived=1|0 and applies the matching call.
func setArchived(r *http.Request, do func(id models.ID, archive bool) error) error {
	r.ParseForm()
	return do(models.ID(r.PostFormValue("id")), r.PostFormValue("archived") == "1")
}

func (s *Server) archiveProfile(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	err := setArchived(r, func(id models.ID, archive bool) error {
		if archive {
			return s.Household.ArchiveProfile(r.Context(), id)
		}
		return s.Household.UnarchiveProfile(r.Context(), id)
	})
	if errors.Is(err, models.ErrConflict) {
		return s.renderSettings(w, r, c, http.StatusConflict, "profiles", func(p *view.SettingsPage) { p.Error = cleanMessage(err) })
	}
	if err != nil {
		return err
	}
	return redirect(w, r, "/settings/profiles")
}

// householdProfile reads id and in=1|0; leaving out the last included profile shows the error on the page.
func (s *Server) householdProfile(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	id := models.ID(r.PostFormValue("id"))
	var err error
	if r.PostFormValue("in") == "1" {
		err = s.Household.IncludeProfile(r.Context(), id)
	} else {
		err = s.Household.ExcludeProfile(r.Context(), id)
	}
	if errors.Is(err, models.ErrConflict) {
		return s.renderSettings(w, r, c, http.StatusConflict, "profiles", func(p *view.SettingsPage) { p.Error = cleanMessage(err) })
	}
	if err != nil {
		return err
	}
	return redirect(w, r, "/settings/profiles")
}

func (s *Server) saveTag(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	id, name := models.ID(r.PostFormValue("id")), strings.TrimSpace(r.PostFormValue("name"))
	d := view.SettingsDrawer{Title: "Add tag", Action: "/settings/tags", ShowName: true, NameLabel: "Tag", Name: name}
	var err error
	if id == "" {
		_, err = s.Household.CreateTag(r.Context(), name)
	} else {
		d.Title, d.Hidden = "Edit tag", []view.Pair{{K: "id", V: string(id)}}
		err = s.Household.RenameTag(r.Context(), id, name)
	}
	switch {
	case err == nil:
		return redirect(w, r, "/settings/tags")
	case refused(err):
		return s.drawerError(w, d, "name", err)
	}
	return err
}

func (s *Server) archiveTag(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	err := setArchived(r, func(id models.ID, archive bool) error {
		if archive {
			return s.Household.ArchiveTag(r.Context(), id)
		}
		return s.Household.UnarchiveTag(r.Context(), id)
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/settings/tags")
}

func (s *Server) saveCategory(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	id, name, typ := models.ID(r.PostFormValue("id")), strings.TrimSpace(r.PostFormValue("name")), r.PostFormValue("type")
	d := view.SettingsDrawer{Title: "Add category", Action: "/settings/categories", ShowName: true, NameLabel: "Name", Name: name, ShowType: true, Type: typ}
	var err error
	if id == "" {
		_, err = s.Ledger.CreateCategory(r.Context(), name, typ)
	} else {
		d.Title, d.Hidden = "Edit category", []view.Pair{{K: "id", V: string(id)}}
		err = s.Ledger.RenameCategory(r.Context(), id, name)
	}
	switch {
	case err == nil:
		return redirect(w, r, "/settings/categories?type="+url.QueryEscape(typ))
	case refused(err):
		return s.drawerError(w, d, "name", err)
	}
	return err
}

func (s *Server) archiveCategory(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	err := setArchived(r, func(id models.ID, archive bool) error {
		if archive {
			return s.Ledger.ArchiveCategory(r.Context(), id)
		}
		return s.Ledger.UnarchiveCategory(r.Context(), id)
	})
	if err != nil {
		return err
	}
	return redirect(w, r, "/settings/categories?type="+url.QueryEscape(r.PostFormValue("type")))
}

// ---- logins (owner)

func (s *Server) loginByName(r *http.Request, c *reqCtx, username string) (auth.LoginInfo, error) {
	logins, err := s.Auth.ListLogins(r.Context(), c.Login.ID)
	if err != nil {
		return auth.LoginInfo{}, err
	}
	for _, l := range logins {
		if l.Username == strings.ToLower(strings.TrimSpace(username)) {
			return l, nil
		}
	}
	return auth.LoginInfo{}, models.ErrNotFound
}

func (s *Server) addLogin(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	name, pass := r.PostFormValue("username"), r.PostFormValue("password")
	d := view.SettingsDrawer{Title: "Add login", Action: "/settings/logins", ShowUsername: true, ShowPassword: true, Username: name,
		PasswordLabel: "Temporary password", Note: "They see every profile; only you can manage logins and backups."}
	_, err := s.Auth.AddLogin(r.Context(), c.Login.ID, name, pass)
	switch {
	case err == nil:
		return redirect(w, r, "/settings/logins")
	case errors.Is(err, models.ErrConflict):
		return s.drawerError(w, d, "username", err)
	case errors.Is(err, models.ErrInvalid):
		key := "username"
		if strings.Contains(err.Error(), "password") {
			key = "password"
		}
		return s.drawerError(w, d, key, err)
	}
	return err
}

func (s *Server) resetLogin(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	name, pass := r.PostFormValue("username"), r.PostFormValue("password")
	d := view.SettingsDrawer{Title: "Reset password · " + name, Action: "/settings/logins/reset", ShowPassword: true, PasswordLabel: "New temporary password",
		Hidden: []view.Pair{{K: "username", V: name}}, Note: "Their current sessions are signed out."}
	l, err := s.loginByName(r, c, name)
	if err != nil {
		return err
	}
	if l.IsOwner {
		return s.drawerError(w, d, "password", fmt.Errorf("The owner's password is reset with the command line (munshiji reset-password): %w", models.ErrInvalid))
	}
	switch err := s.Auth.ResetPassword(r.Context(), c.Login.ID, l.ID, pass); {
	case err == nil:
		return redirect(w, r, "/settings/logins")
	case errors.Is(err, models.ErrInvalid):
		return s.drawerError(w, d, "password", err)
	default:
		return err
	}
}

func (s *Server) removeLogin(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	l, err := s.loginByName(r, c, r.PostFormValue("username"))
	if err != nil {
		return err
	}
	if err := s.Auth.RemoveLogin(r.Context(), c.Login.ID, l.ID); err != nil {
		return err
	}
	http.Redirect(w, r, "/settings/logins", http.StatusSeeOther)
	return nil
}

// ---- backup and data (owner)

func attachment(w http.ResponseWriter, name string, b []byte) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(b)
}

// downloadBackup is "Backup now" (D-018): a database snapshot and a manifest.
func (s *Server) downloadBackup(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	var buf bytes.Buffer
	name, err := s.Backup.WriteBackup(r.Context(), c.Login.ID, &buf)
	if err != nil {
		return err
	}
	attachment(w, name, buf.Bytes())
	return nil
}

// exportCSV is the CSV export (D-019): transactions and check-in flows for a month range and profile.
func (s *Server) exportCSV(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	q := r.URL.Query()
	from, err1 := time.Parse("2006-01", q.Get("from"))
	to, err2 := time.Parse("2006-01", q.Get("to"))
	if err1 != nil || err2 != nil {
		return fmt.Errorf("choose a from and a to month: %w", models.ErrInvalid)
	}
	scope := c.Scope
	if p := q.Get("profile"); p != "" && p != "all" {
		if _, ok := s.activeProfile(c, p); !ok {
			return models.ErrNotFound
		}
		var err error
		if scope, err = models.NewScope(models.ID(p)); err != nil {
			return err
		}
	} else if sc, err := s.Household.ActiveScope(r.Context()); err == nil {
		scope = sc
	}
	var buf bytes.Buffer
	if err := s.Export.ZipBoth(r.Context(), scope, from.Format("2006-01-02"), to.AddDate(0, 1, -1).Format("2006-01-02"), &buf); err != nil {
		return err
	}
	attachment(w, "munshiji-export-"+from.Format("2006-01")+"-"+to.Format("2006-01")+".zip", buf.Bytes())
	return nil
}

func (s *Server) saveAuto(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	folder, keepText := strings.TrimSpace(r.PostFormValue("folder")), r.PostFormValue("keep")
	keep, convErr := strconv.Atoi(keepText)
	err := convErr
	if err == nil {
		err = s.Backup.SaveSettings(r.Context(), c.Login.ID, folder, keep)
	} else {
		err = fmt.Errorf("Keep a number of backups from 1 to 365: %w", models.ErrInvalid)
	}
	switch {
	case err == nil:
		http.Redirect(w, r, "/settings/backup", http.StatusSeeOther)
		return nil
	case errors.Is(err, models.ErrInvalid):
		return s.renderSettings(w, r, c, http.StatusUnprocessableEntity, "backup", func(p *view.SettingsPage) {
			p.Backup.Error, p.Backup.Folder = cleanMessage(err), folder
			p.Backup.Keep, _ = strconv.Atoi(keepText)
		})
	}
	return err
}

// restore replaces everything from an uploaded backup (D-020). It needs the typed word RESTORE,
// takes a safety snapshot first (inside backup.Restore), then signs everyone out: the restored
// logins may differ from today's.
func (s *Server) restore(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	fail := func(msg string) error {
		return s.renderSettings(w, r, c, http.StatusUnprocessableEntity, "backup", func(p *view.SettingsPage) { p.Backup.RestoreError = msg })
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return fail("That upload is too large or unreadable (the limit is 200 MB).")
	}
	defer r.MultipartForm.RemoveAll()
	if r.FormValue("confirm") != "RESTORE" {
		return fail("Type RESTORE to confirm.")
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return fail("Choose a backup file.")
	}
	defer file.Close()
	tmp, err := os.CreateTemp("", "munshiji-restore-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, file)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	switch err := s.Backup.Restore(r.Context(), c.Login.ID, tmp.Name()); {
	case err == nil:
	case errors.Is(err, models.ErrInvalid):
		return fail(cleanMessage(err) + " Nothing was changed.")
	default:
		return err
	}
	if err := s.Auth.SignOutAll(r.Context()); err != nil {
		return err
	}
	s.setCookie(w, r, sessionCookie, "", -1)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
	return nil
}

// ---- data folder (D-137)

// dataFolderDrawer shows chosen; Move data stays off while it is still the current folder, unless the picker is unavailable (typed path).
func (s *Server) dataFolderDrawer(current, chosen string) view.SettingsDrawer {
	pick := s.canPick()
	return view.SettingsDrawer{Title: "Change data folder", Action: "/settings/datafolder", Submit: "Move data",
		Folder: &view.FolderChoice{Path: chosen, Pick: pick, Disabled: pick && chosen == current},
		Note:   "munshiji will move all your data to this folder and delete it from the old one. You'll be signed out and need to sign in again."}
}

// moveDataFolder moves everything to a new folder and signs the owner out; the login page says where the data went.
func (s *Server) moveDataFolder(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if s.DataFolder == nil || s.DataFolder.Locked() {
		return models.ErrForbidden
	}
	r.ParseForm()
	to := strings.TrimSpace(r.PostFormValue("folder"))
	err := s.DataFolder.Move(r.Context(), c.Login.ID, to)
	switch {
	case err == nil:
	case errors.Is(err, models.ErrInvalid):
		return s.drawerError(w, s.dataFolderDrawer(s.DataFolder.Path(), to), "folder", err)
	default:
		return err
	}
	s.setCookie(w, r, sessionCookie, "", -1)
	s.setCookie(w, r, scopeCookie, "", -1)
	return redirect(w, r, "/login?moved=1")
}

// pickFolder opens the OS dialog and answers with the folder choice fragment; a cancel changes nothing (204).
// It is open before setup (step 1 of onboarding) and owner only after.
func (s *Server) pickFolder(w http.ResponseWriter, r *http.Request) {
	pick := func(w http.ResponseWriter, r *http.Request, _ *reqCtx) error {
		if s.DataFolder == nil || s.DataFolder.Locked() || !s.canPick() {
			return models.ErrNotFound
		}
		start := strings.TrimSpace(r.PostFormValue("folder"))
		if start == "" {
			start = s.DataFolder.Path()
		}
		path, ok, err := s.FolderPicker.Pick(r.Context(), "Choose the munshiji data folder", start)
		switch {
		case err != nil:
			return err
		case !ok:
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		fc := view.FolderChoice{Path: path, Pick: true, Go: r.PostFormValue("go")}
		fc.Disabled = fc.Go != "" && filepath.Clean(path) == s.DataFolder.Path()
		return s.block(w, http.StatusOK, "folderchoice", fc)
	}
	setUp, err := s.Auth.IsSetUp(r.Context())
	switch {
	case err != nil:
		s.fail(w, r, err)
	case setUp:
		s.guarded(ownerOnly(pick))(w, r)
	default:
		if err := pick(w, r, nil); err != nil {
			s.fail(w, r, err)
		}
	}
}
