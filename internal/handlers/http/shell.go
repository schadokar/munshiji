package handlers

import (
	"context"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

type navItem struct {
	Href, Label, Icon string
	Divider           bool
}

var nav = []navItem{
	{"/", "Dashboard", "layout-dashboard", false}, {"/accounts", "Snapshot", "landmark", false},
	{"/transactions", "Transactions", "arrow-left-right", false}, {"/loans", "Loans", "badge-indian-rupee", false}, {"/goals", "Goals", "target", false},
	{"/commitments", "Commitments", "repeat", false},
	{"/reports", "Reports", "chart-column", false}, {"/insights", "Insights", "trending-up", false}, {"/settings", "Settings", "settings", true},
}

// transactionsEnabled is the one switch for the transactions UI (D-121). A var so tests can turn it on.
var transactionsEnabled = false

type scopeOpt struct {
	Slug, Name string // Slug is the profile ID, or "household"
	Current    bool   // the Scope in use, ticked in the menu (D-133)
}

// shellPage is what every signed-in page renders with: sidebar, top bar and Scope switcher.
// Pages embed it next to their own view model.
type shellPage struct {
	Solo                                                                                           bool   // the Scope is one profile: pages hide owner names
	Title, Path, Here, Flash, ScopeName, CheckinHref, Initials, Username, For, Version, LastBackup string // Here: this page's URL without ?saved, for the top bar's "next"
	Nav                                                                                            []navItem
	Scopes                                                                                         []scopeOpt // Household, then the active profiles
	Profiles                                                                                       []scopeOpt
}

func (s *Server) shell(r *http.Request, c *reqCtx, title string) shellPage {
	sp := shellPage{Title: title, Path: r.URL.Path, ScopeName: c.ScopeName, Nav: nav, CheckinHref: "/checkins/new",
		Version: s.versionLabel(), LastBackup: s.lastBackupText(r.Context()),
		Username: c.Login.Username, Initials: strings.ToUpper(c.Login.Username[:min(2, len(c.Login.Username))]), Scopes: []scopeOpt{{"household", "Household", c.ScopeID == "household"}}}
	q := r.URL.Query()
	switch {
	case transactionsEnabled && q.Get("saved") == "tx" && r.URL.Path != "/transactions": // /transactions shows its own notices
		sp.Flash = transactionNotices["tx"]
	case !transactionsEnabled && q.Get("saved") == "1" && r.URL.Path == "/accounts":
		sp.Flash = "Snapshot saved."
	}
	q.Del("saved")
	sp.Here = r.URL.Path
	if len(q) > 0 {
		sp.Here += "?" + q.Encode()
	}
	if c.ScopeID != "household" {
		sp.Solo = true
		sp.CheckinHref += "?profile=" + c.ScopeID
	}
	for _, p := range c.Profiles {
		o := scopeOpt{string(p.ID), p.Name, false}
		sp.Profiles = append(sp.Profiles, o)
		o.Current = string(p.ID) == c.ScopeID
		sp.Scopes = append(sp.Scopes, o)
	}
	return sp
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
	var t time.Time
	for _, it := range items { // newest regular backup; a restore's safety snapshot is not "the last backup"
		if !it.Snapshot {
			t = it.At
			break
		}
	}
	if err != nil || t.IsZero() {
		return "never"
	}
	now := s.Clock.Now().UTC()
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return "today " + t.Format("15:04")
	case t.AddDate(0, 0, 1).Year() == now.Year() && t.AddDate(0, 0, 1).YearDay() == now.YearDay():
		return "yesterday " + t.Format("15:04")
	}
	return t.Format("2 Jan 15:04")
}
