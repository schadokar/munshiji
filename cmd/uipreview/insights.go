package main

import (
	"net/http"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type insightsView struct {
	shellPage
	view.InsightsPage
}

// insightsPage is the household's Insights on dummy data (D-130); saving does nothing in the preview.
func (a *app) insightsPage(w http.ResponseWriter, r *http.Request, user string) {
	in, as := fixtures.Insights()
	pg := view.NewInsights(in, as)
	pg.Form = view.FormFor(as)
	pg.Accounts = []view.InsightAcct{{ID: "hdfc", Name: "Savings (HDFC)", Owner: "Shubham", Value: 6_840_000, Picked: true},
		{ID: "fd", Name: "FD (SBI)", Owner: "Shubham", Value: 15_000_000, Picked: true}, {ID: "ppf", Name: "PPF (HDFC)", Owner: "Shubham", Value: 38_500_000}}
	sp := newShell(r, user)
	sp.Title = "Insights"
	a.render(w, 200, "insights.html", insightsView{sp, pg})
}

func (a *app) insightsSave(w http.ResponseWriter, r *http.Request, _ string) {
	http.Redirect(w, r, "/insights", http.StatusSeeOther)
}
