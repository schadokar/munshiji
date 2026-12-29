package fixtures

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

// profileRM is one profile's figures for a month, if it checked in (see figures.go).
func profileRM(slug, key string) (fig, bool) { return figureOf(slug, key) }

func addTo(r *view.SummaryRow, x fig) {
	r.MoneyIn += paise(x.inc + x.wd)
	r.Withdrawals += paise(x.wd)
	r.Other += paise(x.tr + x.un)
	r.EMI += paise(x.li + x.pr)
	r.Invested += paise(x.inv)
}

// finish works out money out, cash left and the % of money in (D-139: money in = money out + invested + cash left).
// Card owed is 0 here: the fixtures carry no per-month card balances.
func finish(r *view.SummaryRow) {
	r.MoneyOut = r.EMI + r.Other
	r.CashLeft = r.MoneyIn - r.MoneyOut - r.Invested
	r.NoPct, r.Warning = r.MoneyIn <= 0, r.MoneyOut < 0
	if !r.NoPct {
		pct := func(n int64) int64 { return int64(math.Round(float64(n) * 100 / float64(r.MoneyIn))) }
		r.OutPct, r.InvPct, r.CashPct = pct(r.MoneyOut), pct(r.Invested), pct(r.CashLeft)
	}
}

// ReportsSummary builds the monthly summary for a scope and an inclusive month range.
func ReportsSummary(scope string, from, to time.Time) view.SummaryPage {
	pg := view.SummaryPage{From: from.Format("2006-01"), To: to.Format("2006-01")}
	var chronological []view.SummaryRow
	for m := from; !m.After(to) && len(chronological) < 24; m = m.AddDate(0, 1, 0) {
		row := view.SummaryRow{Month: m.Format("Jan 2006")}
		var missing []string
		for _, p := range ActiveProfiles() {
			if scope != "household" && scope != p.Slug() {
				continue
			}
			if x, ok := profileRM(p.Slug(), m.Format("2006-01")); ok {
				addTo(&row, x)
				row.HasData = true
			} else {
				missing = append(missing, p.Name)
			}
		}
		if row.HasData {
			finish(&row)
		}
		row.MissingText = strings.Join(missing, ", ")
		chronological = append(chronological, row)
	}
	months := 0
	chart := view.ChartBars{Series: []view.ChartSeries{{Name: "Money in", Colour: view.FlowColour("income")}, {Name: "Money out", Colour: view.FlowColour("spending")},
		{Name: "Invested", Colour: view.FlowColour("invested")}, {Name: "Cash left", Colour: view.FlowColour("cash")}}}
	var top, bottom int64
	for _, r := range chronological {
		pg.Rows = append([]view.SummaryRow{r}, pg.Rows...)
		if !r.HasData {
			continue
		}
		months++
		pg.Total.MoneyIn += r.MoneyIn
		pg.Total.Other += r.Other
		pg.Total.EMI += r.EMI
		pg.Total.Card = r.Card
		pg.Total.Invested += r.Invested
		pg.Total.Withdrawals += r.Withdrawals
		chart.Labels = append(chart.Labels, strings.Fields(r.Month)[0])
		for i, v := range []int64{r.MoneyIn, r.MoneyOut, r.Invested, r.CashLeft} {
			chart.Series[i].Data = append(chart.Series[i].Data, v)
			top, bottom = max(top, v), min(bottom, v)
		}
	}
	pg.Total.HasData = months > 0
	finish(&pg.Total)
	pg.TotalLabel = fmt.Sprintf("%d months", months)
	if months == 1 {
		pg.TotalLabel = "1 month"
	}
	lakh := int64(10_000_000) // ₹1 lakh in paise
	chart.Interval = lakh
	chart.Max = max(lakh, (top+lakh-1)/lakh*lakh)
	chart.Min = -((-bottom + lakh - 1) / lakh * lakh)
	pg.Chart = chart
	pg.Mix = AssetMixChart(from, to)
	return pg
}

type hist struct {
	date                                string
	val, contrib, expenses, wdIn, wdOut int64 // rupees
}

// Histories from the design page; other accounts get a generic one built from their two latest values.
var histories = map[string][]hist{
	"axis-bluechip": {{"30 Jun", 498000, 40000, 0, 0, 0}, {"31 Jul", 521000, 40000, 0, 0, 0}, {"31 Aug", 549000, 40000, 0, 0, 0},
		{"30 Sep", 571000, 40000, 0, 0, 0}, {"31 Oct", 562000, 40000, 0, 0, 0}, {"30 Nov", 610000, 40000, 0, 0, 0}},
	"hdfc-savings": {{"30 Jun", 162000, 0, 41200, 0, 0}, {"31 Jul", 171500, 0, 44900, 0, 0}, {"31 Aug", 158000, 0, 39800, 0, 0},
		{"30 Sep", 149000, 0, 46100, 0, 0}, {"31 Oct", 154400, 0, 44700, 150000, 0}, {"30 Nov", 184200, 0, 38200, 0, 0}},
	"icici-amazon": {{"30 Jun", 24100, 0, 26500, 0, 0}, {"31 Jul", 27800, 0, 30100, 0, 0}, {"31 Aug", 22400, 0, 24800, 0, 0},
		{"30 Sep", 25900, 0, 28300, 0, 0}, {"31 Oct", 28000, 0, 31400, 0, 0}, {"30 Nov", 32400, 0, 21300, 0, 0}},
	"sbi-fd": {{"30 Jun", 200000, 0, 0, 0, 0}, {"31 Jul", 200000, 0, 0, 0, 0}, {"31 Aug", 200000, 0, 0, 0, 0},
		{"30 Sep", 200000, 0, 0, 0, 0}, {"31 Oct", 200000, 0, 0, 0, 0}},
}

func historyOf(a Acct) []hist {
	if h, ok := histories[a.ID]; ok {
		return h
	}
	switch {
	case a.HasPrev:
		return []hist{{"31 Oct", a.Prev / 100, 0, 0, 0, 0}, {"30 Nov", a.Value / 100, 0, 0, 0, 0}}
	case a.Value > 0:
		return []hist{{"30 Nov", a.Value / 100, 0, 0, 0, 0}}
	}
	return nil
}

// ReportsTimeline builds the account picker (the Scope's accounts, grouped as on Accounts) and the
// selected account's timeline. Loan figures come from the same code as the Loans page.
func ReportsTimeline(scope, selID string, accts []Acct, kinds map[string]models.Kind, loans []Loan) view.TimelinePage {
	var pg view.TimelinePage
	order := []string{"Cash & bank", "Investments", "Money lent", "Credit cards", "Loans"}
	groups := map[string][]Acct{}
	var inScope []Acct
	for _, a := range accts {
		if p, ok := ProfileBySlug(a.Owner); ok && !a.Archived && (scope == "household" || scope == p.Slug()) {
			g := groupOf(a, kinds[a.Kind])
			groups[g] = append(groups[g], a)
			inScope = append(inScope, a)
		}
	}
	if selID == "" {
		for _, a := range inScope {
			if a.ID == "axis-bluechip" {
				selID = a.ID
			}
		}
		if selID == "" && len(inScope) > 0 {
			selID = groups[order[firstGroup(groups, order)]][0].ID
		}
	}
	var sel *Acct
	for _, t := range order {
		if len(groups[t]) == 0 {
			continue
		}
		g := view.PickGroup{Title: t}
		for _, a := range groups[t] {
			owner, _ := ProfileBySlug(a.Owner)
			g.Opts = append(g.Opts, view.PickOpt{ID: a.ID, Name: a.Name + " · " + owner.Name, Selected: a.ID == selID})
			if a.ID == selID {
				a := a
				sel = &a
			}
		}
		pg.Picker = append(pg.Picker, g)
	}
	if sel == nil {
		for _, a := range accts {
			if a.ID == selID {
				pg.Missing = "That account isn't in this Scope."
				return pg
			}
		}
		if selID != "" {
			pg.Missing = "Unknown account."
		}
		return pg
	}
	k := kinds[sel.Kind]
	owner, _ := ProfileBySlug(sel.Owner)
	t := &view.TimelineAcct{ID: sel.ID, Name: sel.Name, Kind: k.Label, Owner: owner.Name, Liab: k.Nature == "liability", Loan: k.Class == "loan"}
	pg.Sel = t
	if t.Loan {
		for _, l := range loans {
			if l.ID == sel.ID {
				fillLoanTimeline(t, detail(l))
			}
		}
		return pg
	}
	h := historyOf(*sel)
	var rows []view.TLRow
	for i, x := range h {
		r := view.TLRow{Date: x.date + " 2026", Value: paise(x.val), Contrib: paise(x.contrib), Expenses: paise(x.expenses), WdIn: paise(x.wdIn), WdOut: paise(x.wdOut)}
		if i > 0 {
			r.HasChange, r.Change = true, r.Value-paise(h[i-1].val)
			r.Good = (r.Change >= 0) != t.Liab || r.Change == 0
		}
		rows = append(rows, r)
		t.Chart.Labels = append(t.Chart.Labels, x.date)
		t.Chart.Values = append(t.Chart.Values, r.Value)
	}
	for i := len(rows) - 1; i >= 0; i-- {
		t.Rows = append(t.Rows, rows[i])
	}
	return pg
}

func firstGroup(groups map[string][]Acct, order []string) int {
	for i, t := range order {
		if len(groups[t]) > 0 {
			return i
		}
	}
	return 0
}

func fillLoanTimeline(t *view.TimelineAcct, d *view.LoanDetail) {
	for i, r := range d.Rows { // newest first, as on the Loans page
		row := view.TLRow{Date: r.Date.Format("2 Jan 2006"), Value: r.Outstanding, Paid: r.Paid, Interest: r.Interest, Principal: r.Principal,
			Rate: r.Rate, Baseline: r.Baseline}
		if !r.Baseline && i+1 < len(d.Rows) {
			row.HasChange, row.Change = true, r.Outstanding-d.Rows[i+1].Outstanding
			row.Good = row.Change <= 0
		}
		t.Rows = append(t.Rows, row)
	}
	for i := len(d.Rows) - 1; i >= 0; i-- {
		t.Chart.Labels = append(t.Chart.Labels, d.Rows[i].Date.Format("2 Jan"))
		t.Chart.Values = append(t.Chart.Values, d.Rows[i].Outstanding)
	}
}
