package handlers

import (
	"context"
	"net/http"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

// pastSnapshots lists the Scope's check-ins, newest first, and who still owes this month's (D-122).
func (s *Server) pastSnapshots(ctx context.Context, c *reqCtx) (view.CheckinsPage, error) {
	var pg view.CheckinsPage
	views, err := s.Checkins.List(ctx, c.Scope, "", "")
	if err != nil {
		return pg, err
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return pg, err
	}
	names := profileNames(profiles)
	thisMonth := s.Clock.Now().UTC().Format("2006-01")
	done := map[string]bool{}
	for i := len(views) - 1; i >= 0; i-- {
		v := views[i]
		d := parseDay(v.CheckedOn)
		if v.CheckedOn[:7] == thisMonth {
			done[string(v.ProfileID)] = true
		}
		row := view.CheckinListRow{ID: string(v.ID), Month: d.Format("Jan 2006"), Profile: names[v.ProfileID], Date: d.Format("2 Jan"), EditHref: "/checkins/" + string(v.ID)}
		if f := v.Figures; !f.Baseline {
			row.MoneyOut, row.Warning, row.OutWarning = f.MoneyOut.Minor, f.Warning, f.OutWarning
			if base := f.Spending.Minor - f.LoanInterest.Minor; base > 0 {
				row.UntrackedPct = int((f.Untracked.Minor*100 + base/2) / base)
			}
		}
		pg.Rows = append(pg.Rows, row)
	}
	for _, p := range c.Profiles {
		inScope := false
		for _, id := range c.Scope.IDs() {
			inScope = inScope || id == p.ID
		}
		if inScope && !done[string(p.ID)] {
			pg.Due = append(pg.Due, view.DueChip{Name: p.Name, Href: "/checkins/new?profile=" + string(p.ID)})
		}
	}
	return pg, nil
}

// checkinsRedirect keeps the old list URL working (D-122).
func (s *Server) checkinsRedirect(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	return redirect(w, r, "/accounts?tab=history")
}
