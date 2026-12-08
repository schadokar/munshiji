package handlers

import (
	"context"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/schadokar/munshiji/internal/models"
)

type navItem struct {
	Href, Label string
	Divider     bool
}

var nav = []navItem{
	{"/", "Dashboard", false}, {"/checkins", "Check-ins", false}, {"/accounts", "Accounts", false},
	{"/transactions", "Transactions", false}, {"/loans", "Loans", false}, {"/goals", "Goals", false},
	{"/reports", "Reports", false}, {"/settings", "Settings", true},
}

// placeholders names the UI task that builds each page not wired yet.
var placeholders = map[string]string{"/checkins": "U-11"}

type scopeOpt struct{ Slug, Name string } // Slug is the profile ID, or "household"

type acctLine struct {
	Name, Owner string
	Paise       int64
}

// shellPage is what every signed-in page renders with: sidebar, top bar and Scope switcher.
// Pages embed it next to their own view model.
type shellPage struct {
	Title, Task, Path, ScopeName, CheckinHref, Initials, For, Version, LastBackup string
	Nav                                                                           []navItem
	Scopes                                                                        []scopeOpt // Household, then the active profiles
	Accounts                                                                      []acctLine // placeholder pages only
	Profiles                                                                      []scopeOpt
}

func (s *Server) shell(r *http.Request, c *reqCtx, title string) shellPage {
	sp := shellPage{Title: title, Path: r.URL.Path, ScopeName: c.ScopeName, Nav: nav, CheckinHref: "/checkins/new",
		Version: s.versionLabel(), LastBackup: s.lastBackupText(r.Context()),
		Initials: strings.ToUpper(c.Login.Username[:min(2, len(c.Login.Username))]), Scopes: []scopeOpt{{"household", "Household"}}}
	if c.ScopeID != "household" {
		sp.CheckinHref += "?profile=" + c.ScopeID
	}
	for _, p := range c.Profiles {
		o := scopeOpt{string(p.ID), p.Name}
		sp.Scopes = append(sp.Scopes, o)
		sp.Profiles = append(sp.Profiles, o)
	}
	return sp
}

// placeholder serves the pages that arrive with later UI tasks, and 404s everything else.
func (s *Server) placeholder(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	task, ok := placeholders[r.URL.Path]
	if !ok {
		return models.ErrNotFound
	}
	sp := s.shell(r, c, "")
	for _, n := range nav {
		if n.Href == r.URL.Path {
			sp.Title = n.Label
		}
	}
	sp.Task = task
	if c.Scope.IDs() != nil {
		rows, err := s.Ledger.ListAccounts(r.Context(), c.Scope, false)
		if err != nil {
			return err
		}
		vals, err := s.Report.AccountValues(r.Context(), c.Scope)
		if err != nil {
			return err
		}
		names := profileNames(c.Profiles)
		for _, a := range rows {
			sp.Accounts = append(sp.Accounts, acctLine{a.Name, names[a.ProfileID], vals.ByAccount[a.ID].Value})
		}
	}
	return s.render(w, http.StatusOK, "placeholder.html", sp)
}

func profileNames(ps []models.Profile) map[models.ID]string {
	m := map[models.ID]string{}
	for _, p := range ps {
		m[p.ID] = p.Name
	}
	return m
}

// versionLabel is the sidebar footer: the app version from the git tag plus the short commit (C-10).
func (s *Server) versionLabel() string {
	commit := "no-commit"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, kv := range bi.Settings {
			if kv.Key == "vcs.revision" && len(kv.Value) >= 7 {
				commit = kv.Value[:7]
			}
		}
	}
	return s.Version + " · " + commit
}

// lastBackupText is the newest backup file's time, or "never".
func (s *Server) lastBackupText(ctx context.Context) string {
	if s.Backup == nil {
		return "never"
	}
	items, err := s.Backup.Recent(ctx)
	if err != nil || len(items) == 0 {
		return "never"
	}
	now, t := s.Clock.Now().UTC(), items[0].At
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return "today " + t.Format("15:04")
	case t.AddDate(0, 0, 1).Year() == now.Year() && t.AddDate(0, 0, 1).YearDay() == now.YearDay():
		return "yesterday " + t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}
