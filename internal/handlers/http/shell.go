package handlers

import (
	"net/http"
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
var placeholders = map[string]string{"/checkins": "U-4", "/reports": "U-9", "/settings": "U-10"}

type scopeOpt struct{ Slug, Name string } // Slug is the profile ID, or "household"

type acctLine struct {
	Name, Owner string
	Paise       int64
}

// shellPage is what every signed-in page renders with: sidebar, top bar and Scope switcher.
// Pages embed it next to their own view model.
type shellPage struct {
	Title, Task, Path, ScopeName, CheckinHref, Initials, For string
	Nav                                                      []navItem
	Scopes                                                   []scopeOpt // Household, then the active profiles
	Accounts                                                 []acctLine // placeholder pages only
	Profiles                                                 []scopeOpt
}

func (s *Server) shell(r *http.Request, c *reqCtx, title string) shellPage {
	sp := shellPage{Title: title, Path: r.URL.Path, ScopeName: c.ScopeName, Nav: nav, CheckinHref: "/checkins/new",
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
