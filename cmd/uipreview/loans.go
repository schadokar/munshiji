package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type loansView struct {
	shellPage
	view.LoansPage
}

func (a *app) findLoan(id string) (fixtures.Loan, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.loans {
		if l.ID == id {
			return l, true
		}
	}
	return fixtures.Loan{}, false
}

func (a *app) loansPage(w http.ResponseWriter, r *http.Request, user string) {
	a.mu.Lock()
	loans := append([]fixtures.Loan(nil), a.loans...)
	a.mu.Unlock()
	slug, _ := currentScope(r)
	sp := newShell(r, user)
	sp.Title = "Loans"
	a.render(w, 200, "loans.html", loansView{sp, fixtures.LoansPage(loans, slug, r.URL.Query().Get("loan"))})
}

func (a *app) rateGet(w http.ResponseWriter, r *http.Request, _ string) {
	l, ok := a.findLoan(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	a.block(w, 200, "ratedrawer", view.RateDrawer{LoanID: l.ID, LoanName: l.Name, Date: a.now().Format("2006-01-02")})
}

// rateSave adds a rate row from a date. Rows are never changed, so a date that is not after the
// last row is refused (D-044).
func (a *app) rateSave(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	l, ok := a.findLoan(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	errs := map[string]string{}
	pct, err := strconv.ParseFloat(strings.TrimSpace(r.PostFormValue("rate")), 64)
	if err != nil || pct <= 0 || pct > 100 {
		errs["rate"] = "Enter the new annual rate in percent."
	}
	date, err := time.Parse("2006-01-02", r.PostFormValue("date"))
	if err != nil {
		errs["date"] = "Enter the effective date."
	} else if last := l.Rates[len(l.Rates)-1].From; date.Equal(last) {
		errs["date"] = "A rate from this date already exists."
	} else if date.Before(last) {
		errs["date"] = "Date must be after the last rate change (" + last.Format("2 Jan 2006") + ")."
	}
	if len(errs) > 0 {
		a.block(w, http.StatusUnprocessableEntity, "ratedrawer", view.RateDrawer{LoanID: l.ID, LoanName: l.Name,
			Rate: r.PostFormValue("rate"), Date: r.PostFormValue("date"), Errors: errs})
		return
	}
	a.mu.Lock()
	for i := range a.loans {
		if a.loans[i].ID == l.ID {
			a.loans[i].Rates = append(a.loans[i].Rates, fixtures.Rate{From: date, Pct: pct})
		}
	}
	a.mu.Unlock()
	to := "/loans?loan=" + l.ID
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", to)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}
