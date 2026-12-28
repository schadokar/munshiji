package handlers

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

type dashView struct {
	shellPage
	view.DashboardPage
}

// baseAmount converts an amount in an account's currency to base with the check-in's own FX rates.
func (s *Server) baseAmount(r *http.Request, v checkin.View, account models.ID, amount int64) (int64, error) {
	a, err := s.Ledger.GetAccount(r.Context(), account)
	if err != nil {
		return 0, err
	}
	base := s.Market.Pack().BaseCurrency
	if a.Currency == base {
		return amount, nil
	}
	for _, fx := range v.FXRates {
		if fx.Currency == a.Currency {
			m, err := models.Money{Minor: amount, Currency: a.Currency}.Convert(base, fx.RateMicros)
			return m.Minor, err
		}
	}
	return 0, nil
}

// noCheckins reports whether the whole household has no check-in yet, whatever the Scope.
func (s *Server) noCheckins(r *http.Request, c *reqCtx) bool {
	if c.ScopeID == "household" {
		return true // the caller already found none in the Household Scope
	}
	sc, err := s.Household.Household(r.Context())
	if err != nil {
		return false
	}
	all, err := s.Checkins.List(r.Context(), sc, "", "")
	return err == nil && len(all) == 0
}

// dashboard shows ?month=YYYY-MM (default: the latest month with check-ins) for the current Scope (D-038).
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	all, err := s.Checkins.List(ctx, c.Scope, "", "")
	if err != nil {
		return err
	}
	if len(all) == 0 && s.noCheckins(r, c) { // a brand-new install: nothing to show yet (D-10)
		return s.render(w, http.StatusOK, "dashboard.html", dashView{s.shell(r, c, "Dashboard"), view.DashboardPage{Welcome: true}})
	}
	now := s.Clock.Now().UTC()
	latest := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if len(all) > 0 {
		latest, _ = time.Parse("2006-01", all[len(all)-1].CheckedOn[:7])
	}
	month := latest
	if t, err := time.Parse("2006-01", r.URL.Query().Get("month")); err == nil {
		month = t
	}
	key, prevKey := month.Format("2006-01"), month.AddDate(0, -1, 0).Format("2006-01")

	pg := view.DashboardPage{Month: month.Format("Jan 2006"), PrevHref: "/?month=" + prevKey}
	if month.Before(latest) {
		pg.NextHref = "/?month=" + month.AddDate(0, 1, 0).Format("2006-01")
	}
	names := map[models.ID]string{}
	if ps, err := s.Household.ListProfiles(ctx, true); err == nil {
		names = profileNames(ps)
	} else {
		return err
	}

	sum, err := s.Report.MonthlySummary(ctx, c.Scope, key, key)
	if err != nil {
		return err
	}
	m := sum.Months[0]
	var notes []string
	var inMonth []checkin.View
	for _, v := range all {
		if v.CheckedOn[:7] == key {
			inMonth = append(inMonth, v)
			d, _ := time.Parse("2006-01-02", v.CheckedOn)
			notes = append(notes, strings.TrimSpace(c.ownerLabel(names[v.ProfileID])+" "+d.Format("2 Jan")))
		}
	}
	for _, p := range m.Missing {
		pg.Due = append(pg.Due, view.DueChip{Name: c.ownerLabel(p.Name), Href: "/checkins/new?profile=" + string(p.ProfileID)})
		notes = append(notes, strings.TrimPrefix(c.ownerLabel(p.Name)+": no check-in yet", ": "))
	}
	pg.HasData = m.Checkins > 0
	pg.FunnelNote = strings.Join(notes, " · ")
	if pg.HasData {
		if err := s.fillMonth(r, &pg, c, m, prevKey, inMonth); err != nil {
			return err
		}
	}

	pts, err := s.Report.NetWorthSeries(ctx, c.Scope, key, 12)
	if err != nil {
		return err
	}
	for _, p := range pts {
		t, _ := time.Parse("2006-01", p.Month)
		pg.NWSeries.Labels = append(pg.NWSeries.Labels, t.Format("Jan 2006"))
		pg.NWSeries.Assets = append(pg.NWSeries.Assets, p.Assets)
		pg.NWSeries.Liabilities = append(pg.NWSeries.Liabilities, p.Liabilities)
		pg.NWSeries.Values = append(pg.NWSeries.Values, p.Assets-p.Liabilities)
	}
	pg.BalanceKPIs = view.BalanceKPIs(pg.NWSeries, "")

	goals, err := s.Goals.ListGoals(ctx, c.Scope, false)
	if err != nil {
		return err
	}
	sort.SliceStable(goals, func(i, j int) bool { // by target date, undated last; ties keep their order
		a, b := goals[i].Goal.TargetOn, goals[j].Goal.TargetOn
		return a != "" && (b == "" || a < b)
	})
	for _, g := range goals {
		var who []string
		for _, id := range g.Goal.Members {
			who = append(who, names[id])
		}
		pg.Goals = append(pg.Goals, view.GoalRow{Name: g.Goal.Name, Date: monthText(g.Goal.TargetOn), Members: strings.Join(who, " + "),
			Pct: int(min(100, g.PercentBP/100)), Current: g.Current, Target: g.Goal.TargetAmount, Done: g.Achieved,
			Colour: view.BandColour(int(min(100, g.PercentBP/100)), g.Achieved)})
	}
	sp := s.shell(r, c, "Dashboard")
	return s.render(w, http.StatusOK, "dashboard.html", dashView{sp, pg})
}

// monthText shows a YYYY-MM-DD date as "Dec 2027"; empty stays empty.
func monthText(d string) string {
	if t, err := time.Parse("2006-01-02", d); err == nil {
		return t.Format("Jan 2006")
	}
	return ""
}

// hasRate is true when the month has a savings rate: a check-in with flows (not only baselines) and some money in.
func hasRate(m report.Month) bool { return m.Checkins > len(m.Baselines) && !m.NoIncome }

// fillMonth fills the KPIs and the funnel from the month's summary and its check-ins (D-057, D-058).
func (s *Server) fillMonth(r *http.Request, pg *view.DashboardPage, c *reqCtx, m report.Month, prevKey string, views []checkin.View) error {
	ctx := r.Context()
	prev, err := s.Report.MonthlySummary(ctx, c.Scope, prevKey, prevKey)
	if err != nil {
		return err
	}
	p := prev.Months[0]
	vs := time.Month(0)
	if t, err := time.Parse("2006-01", prevKey); err == nil {
		vs = t.Month()
	}
	kpi := func(label, colour string, cur, before models.Money, higherGood bool) view.KPI {
		k := view.KPI{Label: label, Colour: colour, Icon: view.KPIIcons[label], Paise: cur.Minor, ID: "kpi-" + strings.ReplaceAll(strings.ToLower(label), " ", "-")}
		k.DeltaID = k.ID + "-delta"
		if p.Checkins > 0 {
			k.Delta, k.DeltaClass = view.Delta(cur.Minor, before.Minor, higherGood, vs.String()[:3])
		}
		return k
	}
	pg.KPIs = []view.KPI{kpi("Money in", "income", m.MoneyIn, p.MoneyIn, true), kpi("Money out", "spending", m.MoneyOut, p.MoneyOut, false)}
	pg.SavingsRate = int((m.SavingsRateBP + 50) / 100)
	if hasRate(m) && hasRate(p) { // points between the two rounded rates shown
		switch d := pg.SavingsRate - int((p.SavingsRateBP+50)/100); {
		case d == 0:
			pg.RateDelta, pg.RateDeltaClass = "No change vs "+vs.String()[:3], "muted"
		case d > 0:
			pg.RateDelta, pg.RateDeltaClass = fmt.Sprintf("▲ %d pts vs %s", d, vs.String()[:3]), "good"
		default:
			pg.RateDelta, pg.RateDeltaClass = fmt.Sprintf("▼ %d pts vs %s", -d, vs.String()[:3]), "bad"
		}
	}

	cats, err := s.Ledger.ListCategories(ctx, "", true)
	if err != nil {
		return err
	}
	catName := map[models.ID]string{}
	for _, ct := range cats {
		catName[ct.ID] = ct.Name
	}
	income := map[string]int64{}
	for _, v := range views {
		for _, l := range v.Income {
			income[catName[l.CategoryID]] += l.Amount
		}
	}
	var src []view.Line
	for _, n := range sortedKeys(income) {
		src = append(src, view.Line{Name: n, Paise: income[n]})
	}
	// the other ways money came in, so the funnel adds up to Money in (D-139)
	for _, f := range []struct {
		name string
		v    int64
	}{{"Withdrawals", m.Withdrawals.Minor}, {"Money lent repaid", m.LentRepaid.Minor}, {"Cash used", max(0, -m.CashLeft.Minor)}} {
		if f.v != 0 {
			src = append(src, view.Line{Name: f.name, Paise: f.v})
		}
	}
	var sinks []view.FlowLine
	for _, f := range []struct {
		name string
		v    int64
		kind string
	}{{"EMI", m.EMIPaid.Minor, "loans"}, {"Other", m.MoneyOut.Minor - m.EMIPaid.Minor, "spending"}, {"Invested", m.Invested.Minor, "invested"},
		{"Cash left", max(0, m.CashLeft.Minor), "cash"}} {
		if f.v != 0 {
			sinks = append(sinks, view.FlowLine{Name: f.name, Paise: f.v, Kind: f.kind})
		}
	}
	switch {
	case len(src) == 0 && len(sinks) == 0:
		pg.Warning = "This month only has first (baseline) check-ins, so there are no flows to draw yet."
	default:
		pg.Sankey, pg.Warning = view.BuildSankey(src, sinks)
	}
	if pg.Warning != "" {
		for _, v := range views {
			if pg.WarningHref == "" || v.Figures.Warning {
				pg.WarningHref = "/checkins/" + string(v.ID)
			}
		}
	}
	return nil
}

func sortedKeys(m map[string]int64) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
