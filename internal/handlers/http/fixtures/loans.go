package fixtures

import (
	"fmt"
	"math"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

type Rate struct {
	From time.Time
	Pct  float64
}

// LoanCheckin is a statement outstanding at a check-in (rupees): the principal after the latest EMI (D-044).
type LoanCheckin struct {
	Date              time.Time
	Paid, Outstanding int64
}

type Loan struct {
	ID, Name, Owner string
	Principal, EMI  int64 // rupees
	Start           time.Time
	Tenure          int
	Rates           []Rate // oldest first; rows are only ever added (D-044)
	Rows            []LoanCheckin
}

// SeedLoans are the loans of design/ui-05-loans.html. Outstanding values are simulated from the
// rate history, as the design does, and then fixed like a statement.
func SeedLoans() []Loan {
	home := Loan{ID: "home-loan", Name: "Home loan · HDFC", Owner: "self", Principal: 3650000, EMI: 42100, Start: d(2023, 1, 1), Tenure: 135,
		Rates: []Rate{{d(2023, 1, 1), 7.25}, {d(2023, 7, 1), 8.40}, {d(2026, 7, 1), 8.50}}}
	b := int64(2800000)
	home.Rows = []LoanCheckin{{d(2026, 6, 30), 42100, b}} // baseline: nothing paid is counted
	for _, p := range []struct {
		date time.Time
		paid int64
	}{{d(2026, 7, 31), 42100}, {d(2026, 8, 31), 242100}, {d(2026, 9, 30), 42100}, {d(2026, 10, 31), 42100}, {d(2026, 11, 30), 42100}} {
		b = int64(math.Round(float64(b)*(1+8.5/1200) - float64(p.paid)))
		home.Rows = append(home.Rows, LoanCheckin{p.date, p.paid, b})
	}
	car := Loan{ID: "car-loan", Name: "Car loan · SBI", Owner: "spouse", Principal: 650000, EMI: 13414, Start: d(2026, 11, 1), Tenure: 60,
		Rates: []Rate{{d(2026, 11, 1), 8.75}}, Rows: []LoanCheckin{{d(2026, 11, 28), 13414, 641326}}}
	return []Loan{home, car}
}

func monthKey(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

func rateAt(l Loan, t time.Time) float64 {
	r := l.Rates[0].Pct
	for _, x := range l.Rates {
		if monthKey(x.From) <= monthKey(t) {
			r = x.Pct
		}
	}
	return r
}

// expected is the outstanding the terms and rate history predict after the EMIs up to ref (rupees).
func expected(l Loan, ref time.Time) float64 {
	b := float64(l.Principal)
	for i, n := 0, monthKey(ref)-monthKey(l.Start)+1; i < n; i++ {
		m := l.Start.AddDate(0, i, 0)
		b = b*(1+rateAt(l, m)/1200) - float64(l.EMI)
		if b <= 0 {
			return 0
		}
	}
	return b
}

// Project returns the EMIs left and the interest still to pay if nothing changes. Amounts are
// rupees. When the EMI does not cover the monthly interest it returns a message instead (the loan never ends).
func Project(outstanding, emi int64, ratePct float64) (n int, interest int64, errMsg string) {
	r := ratePct / 1200
	if monthly := float64(outstanding) * r; float64(emi) <= monthly {
		return 0, 0, fmt.Sprintf("The EMI (%s) is below the monthly interest (%s), so the loan never pays off at this rate.",
			models.FormatINR(emi*100), models.FormatINR(int64(math.Round(monthly))*100))
	}
	if r == 0 {
		n = int(math.Ceil(float64(outstanding) / float64(emi)))
	} else {
		n = int(math.Ceil(-math.Log(1-r*float64(outstanding)/float64(emi)) / math.Log(1+r)))
	}
	return n, int64(n)*emi - outstanding, ""
}

// LoansPage builds the list and the selected loan's detail for a scope.
func LoansPage(loans []Loan, scope, selID string) view.LoansPage {
	var pg view.LoansPage
	var inScope []Loan
	for _, l := range loans {
		if p, ok := ProfileBySlug(l.Owner); ok && (scope == "household" || scope == p.Slug()) {
			inScope = append(inScope, l)
		}
	}
	if len(inScope) == 0 {
		return pg
	}
	sel := inScope[0]
	for _, l := range inScope {
		if l.ID == selID {
			sel = l
		}
	}
	for _, l := range inScope {
		out := l.Rows[len(l.Rows)-1].Outstanding
		owner, _ := ProfileBySlug(l.Owner)
		pg.Items = append(pg.Items, view.LoanItem{ID: l.ID, Name: l.Name, Owner: owner.Name, Outstanding: paise(out),
			Pct: int(math.Round((1 - float64(out)/float64(l.Principal)) * 100)), Selected: l.ID == sel.ID})
	}
	pg.Sel = detail(sel)
	return pg
}

func detail(l Loan) *view.LoanDetail {
	last := l.Rows[len(l.Rows)-1]
	ref := time.Date(last.Date.Year(), last.Date.Month(), 1, 0, 0, 0, 0, time.UTC)
	owner, _ := ProfileBySlug(l.Owner)
	cur := l.Rates[len(l.Rates)-1].Pct
	dt := &view.LoanDetail{ID: l.ID, Name: l.Name, Owner: owner.Name, Outstanding: paise(last.Outstanding), EMI: paise(l.EMI), Rate: cur,
		Principal: paise(l.Principal), Tenure: l.Tenure, Start: l.Start}

	n, interest, msg := Project(last.Outstanding, l.EMI, cur)
	dt.EMIsLeft, dt.InterestLeft, dt.ProjectionError = n, paise(interest), msg
	if msg == "" {
		dt.Payoff = ref.AddDate(0, n, 0).Format("Jan 2006")
	}

	exp := expected(l, ref)
	gap := float64(last.Outstanding) - exp
	dt.Expected, dt.Gap = paise(int64(math.Round(exp))), paise(int64(math.Round(gap)))
	dt.OnSchedule = math.Abs(gap) < 1000

	for i, r := range l.Rows {
		row := view.LoanRow{Date: r.Date, Paid: paise(r.Paid), Outstanding: paise(r.Outstanding), Rate: rateAt(l, r.Date), Baseline: i == 0}
		if i > 0 {
			princ := l.Rows[i-1].Outstanding - r.Outstanding
			row.Principal, row.Interest = paise(princ), paise(r.Paid-princ)
			row.InterestPct = int(math.Round(float64(r.Paid-princ) * 100 / float64(r.Paid)))
			if r.Paid > l.EMI {
				row.Prepaid = paise(r.Paid - l.EMI)
				if dt.PrepaidMonth == "" {
					dt.PrepaidMonth = r.Date.Format("Jan")
				}
				dt.Prepaid += row.Prepaid
			}
		}
		dt.Rows = append([]view.LoanRow{row}, dt.Rows...) // newest first
	}
	if rest := math.Abs(float64(dt.Gap)) - float64(dt.Prepaid); gap < 0 && rest > 0 {
		dt.GapRest = int64(rest)
	}
	for i := len(l.Rates) - 1; i >= 0; i-- {
		dt.Rates = append(dt.Rates, view.RateRow{Pct: l.Rates[i].Pct, From: l.Rates[i].From, Current: i == len(l.Rates)-1})
	}
	return dt
}
