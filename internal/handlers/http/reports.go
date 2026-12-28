package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

type reportsView struct {
	shellPage
	Tab      string // summary | timeline
	Summary  view.SummaryPage
	Timeline view.TimelinePage
}

func pctOf(bp int64) int64 { return (bp + 50) / 100 }

func summaryRow(m report.Month, label string) view.SummaryRow {
	return view.SummaryRow{Month: label, HasData: m.Checkins > 0, NoPct: m.NoIncome, Warning: m.Warning, MoneyIn: m.MoneyIn.Minor, Withdrawals: m.Withdrawals.Minor,
		MoneyOut: m.MoneyOut.Minor, EMI: m.EMIPaid.Minor, Other: m.MoneyOut.Minor - m.EMIPaid.Minor, Invested: m.Invested.Minor,
		CashLeft: m.CashLeft.Minor, Card: m.CardOwed.Minor, OutPct: pctOf(m.MoneyOutBP), InvPct: pctOf(m.InvestedBP), CashPct: pctOf(m.CashLeftBP)}
}

// reportsPage shows the two tabs (D-053): ?tab=summary with ?from=&to=, or ?tab=timeline with ?account=.
func (s *Server) reportsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	q := r.URL.Query()
	v := reportsView{shellPage: s.shell(r, c, "Reports"), Tab: "summary"}
	var err error
	if q.Get("tab") == "timeline" || (q.Get("tab") == "" && q.Get("account") != "") {
		v.Tab = "timeline"
		v.Timeline, err = s.timelinePage(r, c, q.Get("account"))
	} else {
		v.Summary, err = s.summaryPage(r, c, q.Get("from"), q.Get("to"))
	}
	if err != nil {
		return err
	}
	return s.render(w, http.StatusOK, "reports.html", v)
}

// summaryPage is the monthly summary for the Scope; the default range is the last 6 months up to the
// latest month with a check-in. Months without a check-in are marked and left out of the totals.
func (s *Server) summaryPage(r *http.Request, c *reqCtx, fromText, toText string) (view.SummaryPage, error) {
	ctx := r.Context()
	now := s.Clock.Now().UTC()
	latest := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if all, err := s.Checkins.List(ctx, c.Scope, "", ""); err != nil {
		return view.SummaryPage{}, err
	} else if len(all) > 0 {
		latest, _ = time.Parse("2006-01", all[len(all)-1].CheckedOn[:7])
	}
	to := latest
	if t, err := time.Parse("2006-01", toText); err == nil {
		to = t
	}
	from := to.AddDate(0, -5, 0)
	if t, err := time.Parse("2006-01", fromText); err == nil {
		from = t
	}
	if from.After(to) || to.Sub(from) > 24*31*24*time.Hour {
		return view.SummaryPage{}, fmt.Errorf("choose a range of at most 24 months, from before to: %w", models.ErrInvalid)
	}
	pg := view.SummaryPage{From: from.Format("2006-01"), To: to.Format("2006-01")}
	fy := latest.AddDate(0, -(int(latest.Month())+8)%12, 0) // this financial year's April: year to date, no empty future months
	for _, p := range []struct {
		id, label string
		from      time.Time
	}{{"3m", "3M", latest.AddDate(0, -2, 0)}, {"6m", "6M", latest.AddDate(0, -5, 0)}, {"1y", "1Y", latest.AddDate(0, -11, 0)}, {"fy", "FY", fy}} {
		pr := view.Preset{ID: p.id, Label: p.label, From: p.from.Format("2006-01"), To: latest.Format("2006-01")}
		pr.On = pr.From == pg.From && pr.To == pg.To
		for _, q := range pg.Presets {
			pr.On = pr.On && !q.On // only the first match is marked
		}
		pg.Presets = append(pg.Presets, pr)
	}
	sum, err := s.Report.MonthlySummary(ctx, c.Scope, pg.From, pg.To)
	if err != nil {
		return pg, err
	}
	chart := view.ChartBars{Series: []view.ChartSeries{{Name: "Money in", Colour: view.FlowColour("income")}, {Name: "Money out", Colour: view.FlowColour("spending")},
		{Name: "Invested", Colour: view.FlowColour("invested")}, {Name: "Cash left", Colour: view.FlowColour("cash")}}}
	var top, bottom int64
	months := 0
	for _, m := range sum.Months { // oldest first; rows are shown newest first
		t, _ := time.Parse("2006-01", m.Month)
		row := summaryRow(m, t.Format("Jan 2006"))
		var missing []string
		for _, p := range m.Missing {
			missing = append(missing, p.Name)
		}
		row.MissingText = strings.Join(missing, ", ")
		if len(m.Baselines) > 0 { // baseline check-ins carry balances only, no flows
			row.Baseline = "baseline"
			if len(m.Baselines) == m.Checkins {
				row.HasData = false // every check-in is a baseline: the month is not counted
			} else {
				var names []string
				for _, id := range m.Baselines {
					names = append(names, c.ownerLabel(profileNames(c.Profiles)[id]))
				}
				row.Baseline += ": " + strings.Join(names, ", ")
			}
		}
		pg.Rows = append([]view.SummaryRow{row}, pg.Rows...)
		if !row.HasData {
			continue
		}
		months++
		chart.Labels = append(chart.Labels, t.Format("Jan"))
		for i, v := range []int64{row.MoneyIn, row.MoneyOut, row.Invested, row.CashLeft} {
			chart.Series[i].Data = append(chart.Series[i].Data, v)
			top, bottom = max(top, v), min(bottom, v)
		}
	}
	pg.Total = summaryRow(sum.Total, "")
	pg.Total.HasData = months > 0
	pg.TotalLabel = fmt.Sprintf("%d months", months)
	if months == 1 {
		pg.TotalLabel = "1 month"
	}
	if months >= 2 {
		pg.Avg = monthlyAvg(pg.Total, months)
	}
	lakh := int64(10_000_000) // Rs 1 lakh in paise
	chart.Interval = lakh
	chart.Max = max(lakh, (top+lakh-1)/lakh*lakh)
	chart.Min = -((-bottom + lakh - 1) / lakh * lakh)
	pg.Chart = chart
	pg.Mix, err = s.assetMixChart(ctx, c.Scope, from, to)
	return pg, err
}

// timelinePage is the account picker (the Scope's accounts, grouped as on Accounts) and the selected
// account's timeline. Loan figures come from the same rows as the Loans page.
func (s *Server) timelinePage(r *http.Request, c *reqCtx, selID string) (view.TimelinePage, error) {
	ctx := r.Context()
	var pg view.TimelinePage
	rows, err := s.Ledger.ListAccounts(ctx, c.Scope, false)
	if err != nil {
		return pg, err
	}
	owners := profileNames(c.Profiles)
	order := []string{"Cash & bank", "Investments", "Money lent", "Credit cards", "Loans"}
	groups := map[string][]models.AccountRow{}
	for _, a := range rows {
		if a.Kind == "brokerage" { // idle cash only (D-065): its holdings are listed, it is not
			if string(a.ID) == selID {
				pg.Missing = "A brokerage account only holds idle cash, so it has no timeline. Pick one of its holdings."
				selID = ""
			}
			continue
		}
		groups[groupOf(a)] = append(groups[groupOf(a)], a)
	}
	if selID == "" && pg.Missing == "" {
		for _, t := range order {
			if len(groups[t]) > 0 {
				selID = string(groups[t][0].ID)
				break
			}
		}
	}
	var sel *models.AccountRow
	for _, t := range order {
		if len(groups[t]) == 0 {
			continue
		}
		g := view.PickGroup{Title: t}
		for _, a := range groups[t] {
			g.Opts = append(g.Opts, view.PickOpt{ID: string(a.ID), Name: strings.TrimSuffix(a.Name+" · "+c.ownerLabel(owners[a.ProfileID]), " · "), Selected: string(a.ID) == selID})
			if string(a.ID) == selID {
				a := a
				sel = &a
			}
		}
		pg.Picker = append(pg.Picker, g)
	}
	if sel == nil {
		if selID != "" && pg.Missing == "" {
			pg.Missing = "Unknown account."
			if _, err := s.Ledger.GetAccount(ctx, models.ID(selID)); err == nil {
				pg.Missing = "That account isn't in this Scope."
			}
		}
		return pg, nil
	}
	tl, err := s.Report.AccountTimeline(ctx, c.Scope, sel.ID)
	if err != nil {
		return pg, err
	}
	t := &view.TimelineAcct{ID: string(sel.ID), Name: sel.Name, Kind: sel.KindLabel, Owner: owners[sel.ProfileID], Liab: sel.Nature == "liability", Loan: sel.Class == "loan"}
	pg.Sel = t
	for i := len(tl) - 1; i >= 0; i-- { // newest first
		x := tl[i]
		row := view.TLRow{Date: dateText(x.CheckedOn), Value: x.Value, Baseline: x.Baseline, HasChange: !x.Baseline, Change: x.Change,
			Contrib: x.Contributions, Expenses: x.Expenses, WdIn: x.WithdrawalsIn, WdOut: x.WithdrawalsOut,
			Paid: x.EMIPaid, Interest: x.Interest, Principal: x.Principal, Rate: ppmPercent(x.RatePPM)}
		if t.Loan {
			row.Good = x.Change <= 0 // a falling loan is good
		} else {
			row.Good = (x.Change >= 0) != t.Liab || x.Change == 0
		}
		t.Rows = append(t.Rows, row)
	}
	for _, x := range tl {
		d := parseDay(x.CheckedOn)
		t.Chart.Labels = append(t.Chart.Labels, d.Format("2 Jan"))
		t.Chart.Values = append(t.Chart.Values, x.Value)
	}
	return pg, nil
}

// monthlyAvg is the total over the counted months, in whole rupees. Money in, Invested, Cash left and EMI are rounded
// and Money out and Other follow by subtraction, so Money in = Money out + Invested + Cash left still holds (D-139).
func monthlyAvg(t view.SummaryRow, months int) *view.SummaryRow {
	whole := func(paise int64) int64 { // nearest rupee, halves away from zero
		d := int64(months) * 100
		if paise < 0 {
			return -((-paise + d/2) / d * 100)
		}
		return (paise + d/2) / d * 100
	}
	a := view.SummaryRow{HasData: true, NoPct: t.NoPct, MoneyIn: whole(t.MoneyIn), Invested: whole(t.Invested), CashLeft: whole(t.CashLeft), EMI: whole(t.EMI),
		OutPct: t.OutPct, InvPct: t.InvPct, CashPct: t.CashPct}
	a.MoneyOut = a.MoneyIn - a.Invested - a.CashLeft
	a.Other = a.MoneyOut - a.EMI
	return &a
}
