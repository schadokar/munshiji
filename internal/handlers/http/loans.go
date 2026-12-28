package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/loan"
)

type loansView struct {
	shellPage
	view.LoansPage
}

func parseDay(d string) time.Time {
	t, _ := time.Parse("2006-01-02", d)
	return t
}

// loansPage is the list plus the selected loan's detail (D-050).
func (s *Server) loansPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	rows, err := s.Loans.ListLoans(ctx, c.Scope)
	if err != nil {
		return err
	}
	var pg view.LoansPage
	if len(rows) > 0 {
		vals, err := s.Report.AccountValues(ctx, c.Scope)
		if err != nil {
			return err
		}
		base := s.Market.Pack().BaseCurrency
		pg.Total = &view.LoansTotal{}
		sel := rows[0]
		for _, row := range rows {
			if string(row.AccountID) == r.URL.Query().Get("loan") {
				sel = row
			}
		}
		for _, row := range rows {
			out := row.Outstanding
			if !row.HasOutstanding {
				out = row.Principal // no statement figure yet
			}
			emi := row.EMI // the total counts it in base currency; a paid-off loan adds no EMI
			if row.HasOutstanding && out == 0 {
				emi = 0
			}
			owed, pay := out, emi
			if row.Currency != base { // at the latest check-in rate, as Commitments does
				rate := vals.ByAccount[row.AccountID].RateMicros
				o, err1 := models.Money{Minor: out, Currency: row.Currency}.Convert(base, rate)
				m, err2 := models.Money{Minor: emi, Currency: row.Currency}.Convert(base, rate)
				if err1 != nil || err2 != nil {
					pg.Total.LeftOut++
					owed, pay = 0, 0
				} else {
					owed, pay = o.Minor, m.Minor
				}
			}
			pg.Total.Outstanding += owed
			pg.Total.EMI += pay
			pg.Items = append(pg.Items, view.LoanItem{ID: string(row.AccountID), Name: row.Name, Icon: kindIconOf(row.Kind), Owner: c.ownerLabel(row.OwnerName), Outstanding: out, Sanctioned: row.Principal,
				Pct: int((row.RepaidBP + 50) / 100), Selected: row.AccountID == sel.AccountID})
		}
		d, err := s.Loans.GetLoan(ctx, sel.AccountID)
		if err != nil {
			return err
		}
		pg.Sel = loanDetail(d, c.ownerLabel(sel.OwnerName))
		entries, err := s.Records.List(ctx, c.Scope, sel.AccountID)
		if err != nil {
			return err
		}
		for _, e := range entries {
			switch e.Type {
			case "asset_price":
				pg.Sel.AssetPrice = e.Amount
			case "down_payment":
				pg.Sel.DownPayment, pg.Sel.DownDate = e.Amount, parseDay(e.OnDate)
			case "fee":
				pg.Sel.Fee = e.Amount
			}
		}
	}
	return s.render(w, http.StatusOK, "loans.html", loansView{s.shell(r, c, "Loans"), pg})
}

// loanDetail maps the loan usecase's detail to the page. The view's gap is actual − expected, so
// negative means ahead of schedule.
func loanDetail(d loan.Detail, owner string) *view.LoanDetail {
	out := d.Outstanding
	if !d.HasOutstanding {
		out = d.Principal
	}
	dt := &view.LoanDetail{ID: string(d.Account.ID), Name: d.Account.Name, Owner: owner, Outstanding: out, EMI: d.EMI, Rate: ppmPercent(d.CurrentRatePPM),
		Principal: d.Principal, Tenure: d.TenureMonths, Start: parseDay(d.StartOn)}
	if d.ProjectionErr != nil {
		dt.ProjectionError = cleanMessage(d.ProjectionErr)
	}
	if p := d.Projection; p != nil {
		dt.EMIsLeft, dt.InterestLeft, dt.Expected, dt.Gap = p.EMIsLeft, p.RemainingInterest, p.ExpectedOutstanding, -p.Gap
		if t, err := time.Parse("2006-01", p.PayoffMonth); err == nil {
			dt.Payoff = t.Format("Jan 2006")
		}
		dt.OnSchedule = abs64(dt.Gap) < 100000 // within Rs 1,000
	}
	for _, r := range d.Rows { // oldest first in, newest first out
		row := view.LoanRow{Date: parseDay(r.CheckedOn), Paid: r.EMIPaid, Interest: r.Interest, Principal: r.Principal, Outstanding: r.Outstanding,
			Rate: ppmPercent(r.RatePPM), Baseline: r.Baseline}
		if !r.Baseline && r.EMIPaid > 0 {
			row.InterestPct = int((r.Interest*100 + r.EMIPaid/2) / r.EMIPaid)
			if r.EMIPaid > d.EMI {
				row.Prepaid = r.EMIPaid - d.EMI
				if dt.PrepaidMonth == "" {
					dt.PrepaidMonth = row.Date.Format("Jan")
				}
				dt.Prepaid += row.Prepaid
			}
		}
		dt.Rows = append([]view.LoanRow{row}, dt.Rows...)
	}
	if rest := abs64(dt.Gap) - dt.Prepaid; dt.Gap < 0 && rest > 0 {
		dt.GapRest = rest
	}
	for i := len(d.Rates) - 1; i >= 0; i-- {
		dt.Rates = append(dt.Rates, view.RateRow{Pct: ppmPercent(d.Rates[i].AnnualRatePPM), From: parseDay(d.Rates[i].EffectiveFrom), Current: i == len(d.Rates)-1})
	}
	return dt
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func (s *Server) rateGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	l, err := s.Loans.GetLoan(r.Context(), models.ID(r.PathValue("id")))
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "ratedrawer", view.RateDrawer{LoanID: string(l.Account.ID), LoanName: l.Account.Name, Date: s.Clock.Now().UTC().Format("2006-01-02")})
}

// rateSave adds a rate row from a date, never changing old rows (D-044).
func (s *Server) rateSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	id := models.ID(r.PathValue("id"))
	l, err := s.Loans.GetLoan(ctx, id)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	ppm, ok := parseScaled(r.PostFormValue("rate"), 4)
	if !ok || ppm <= 0 || ppm > 1_000_000 {
		errs["rate"] = "Enter the new annual rate in percent."
	}
	date := r.PostFormValue("date")
	if _, err := time.Parse("2006-01-02", date); err != nil {
		errs["date"] = "Enter the effective date."
	}
	if len(errs) == 0 {
		switch err := s.Loans.ChangeRate(ctx, id, date, ppm); {
		case err == nil:
			return redirect(w, r, "/loans?loan="+string(id))
		case errors.Is(err, models.ErrConflict):
			errs["date"] = "A rate from this date already exists."
		case errors.Is(err, models.ErrInvalid):
			errs["rate"] = cleanMessage(err)
		default:
			return err
		}
	}
	return s.block(w, http.StatusUnprocessableEntity, "ratedrawer", view.RateDrawer{LoanID: string(id), LoanName: l.Account.Name,
		Rate: r.PostFormValue("rate"), Date: date, Errors: errs})
}
