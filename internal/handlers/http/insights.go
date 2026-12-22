package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

type insightsView struct {
	shellPage
	view.InsightsPage
}

func (s *Server) insightsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	return s.renderInsights(w, r, c, http.StatusOK, nil)
}

// renderInsights draws the page; edit lets a failed save put back what was typed and show its error.
func (s *Server) renderInsights(w http.ResponseWriter, r *http.Request, c *reqCtx, status int, edit func(*view.InsightsPage)) error {
	ctx := r.Context()
	in, err := s.Insights.Insights(ctx, c.Scope)
	if err != nil {
		return err
	}
	a, err := s.Insights.Assumptions(ctx)
	if err != nil {
		return err
	}
	pg := view.NewInsights(in, a)
	pg.Form = view.FormFor(a)

	picks, err := s.Insights.EmergencyAccounts(ctx, c.Scope)
	if err != nil {
		return err
	}
	picked := map[models.ID]bool{}
	for _, id := range picks {
		picked[id] = true
	}
	rows, err := s.Ledger.ListAccounts(ctx, c.Scope, false)
	if err != nil {
		return err
	}
	vals, err := s.Report.AccountValues(ctx, c.Scope)
	if err != nil {
		return err
	}
	owners := profileNames(c.Profiles)
	for _, a := range rows {
		if a.Nature == "asset" {
			pg.Accounts = append(pg.Accounts, view.InsightAcct{ID: string(a.ID), Name: a.Name, Owner: c.ownerLabel(owners[a.ProfileID]), Value: vals.ByAccount[a.ID].Value, Picked: picked[a.ID]})
		}
	}
	if edit != nil {
		edit(&pg)
	}
	return s.render(w, status, "insights.html", insightsView{s.shell(r, c, "Insights"), pg})
}

// saveAssumptions stores all seven together; bad input re-renders the page with the typed values and saves nothing.
func (s *Server) saveAssumptions(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	f := view.InsightForm{MinMonths: r.PostFormValue("min_months"), IdealMonths: r.PostFormValue("ideal_months"), EMIMax: r.PostFormValue("emi_max"),
		SavingsMin: r.PostFormValue("savings_min"), DebtMax: r.PostFormValue("debt_max"), Inflation: r.PostFormValue("inflation"), Return: r.PostFormValue("return")}
	fail := func(msg string) error {
		return s.renderInsights(w, r, c, http.StatusUnprocessableEntity, func(p *view.InsightsPage) { p.Form, p.Error, p.AssumptionsOpen = f, msg, true })
	}
	min, err1 := strconv.ParseInt(strings.TrimSpace(f.MinMonths), 10, 64)
	ideal, err2 := strconv.ParseInt(strings.TrimSpace(f.IdealMonths), 10, 64)
	emi, ok3 := parseScaled(f.EMIMax, 2)
	sav, ok4 := parseScaled(f.SavingsMin, 2)
	debt, ok5 := parseScaled(f.DebtMax, 2)
	infl, ok6 := parseScaled(f.Inflation, 4)
	ret, ok7 := parseScaled(f.Return, 4)
	if err1 != nil || err2 != nil || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
		return fail("Enter whole months and percentages as plain numbers, like 6 or 7.5.")
	}
	err := s.Insights.SetAssumptions(r.Context(), models.Assumptions{EmergencyMonthsMin: min, EmergencyMonthsIdeal: ideal, EMIIncomeMaxBP: emi,
		SavingsRateMinBP: sav, DebtAssetsMaxBP: debt, InflationPPM: infl, ExpectedReturnPPM: ret})
	switch {
	case errors.Is(err, models.ErrInvalid):
		return fail(cleanMessage(err))
	case err != nil:
		return err
	}
	http.Redirect(w, r, "/insights", http.StatusSeeOther)
	return nil
}

// saveEmergency replaces the Scope's emergency accounts with the ticked ones.
func (s *Server) saveEmergency(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	var ids []models.ID
	for _, id := range r.PostForm["account"] {
		ids = append(ids, models.ID(id))
	}
	err := s.Insights.SetEmergencyAccounts(r.Context(), c.Scope, ids)
	switch {
	case errors.Is(err, models.ErrInvalid):
		return s.renderInsights(w, r, c, http.StatusUnprocessableEntity, func(p *view.InsightsPage) { p.EmergencyError, p.AssumptionsOpen = cleanMessage(err), true })
	case err != nil:
		return err
	}
	http.Redirect(w, r, "/insights", http.StatusSeeOther)
	return nil
}
