package main

import (
	"net/http"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type reportsView struct {
	shellPage
	Tab      string // summary | timeline
	Summary  view.SummaryPage
	Timeline view.TimelinePage
}

// reportsPage shows the two tabs (D-053): ?tab=summary (with ?from=&to=) or ?tab=timeline (with ?account=).
func (a *app) reportsPage(w http.ResponseWriter, r *http.Request, user string) {
	q := r.URL.Query()
	slug, _ := currentScope(r)
	sp := newShell(r, user)
	sp.Title = "Reports"
	v := reportsView{shellPage: sp, Tab: "summary"}
	if q.Get("tab") == "timeline" || (q.Get("tab") == "" && q.Get("account") != "") {
		v.Tab = "timeline"
		v.Timeline = fixtures.ReportsTimeline(slug, q.Get("account"), a.accountsSnapshot(), a.kinds, a.loansSnapshot())
	} else {
		to := fixtures.LatestMonth // default: the last 6 months with check-ins
		from := to.AddDate(0, -5, 0)
		if t, err := time.Parse("2006-01", q.Get("to")); err == nil {
			to = t
		}
		if t, err := time.Parse("2006-01", q.Get("from")); err == nil {
			from = t
		} else if q.Get("to") != "" {
			from = to.AddDate(0, -5, 0)
		}
		v.Summary = fixtures.ReportsSummary(slug, from, to)
	}
	a.render(w, 200, "reports.html", v)
}

func (a *app) loansSnapshot() []fixtures.Loan {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]fixtures.Loan(nil), a.loans...)
}
