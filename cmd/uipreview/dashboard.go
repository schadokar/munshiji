package main

import (
	"net/http"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type dashView struct {
	shellPage
	view.DashboardPage
}

// dashboard shows ?month=YYYY-MM (default: the latest month with check-ins) for the current Scope.
func (a *app) dashboard(w http.ResponseWriter, r *http.Request, user string) {
	month := fixtures.LatestMonth
	if t, err := time.Parse("2006-01", r.URL.Query().Get("month")); err == nil {
		month = t
	}
	sp := newShell(r, user)
	sp.Title = "Dashboard"
	slug, _ := currentScope(r)
	pg := fixtures.Dashboard(slug, month)
	if a.empty {
		pg = view.DashboardPage{Welcome: true}
	}
	a.render(w, 200, "dashboard.html", dashView{sp, pg})
}
