package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/commitment"
)

type commitmentsView struct {
	shellPage
	view.CommitmentsPage
}

var commitmentTypes = []view.Opt{{ID: "debt", Name: "Debt (EMI)"}, {ID: "sip", Name: "SIP"}, {ID: "subscription", Name: "Subscription"}, {ID: "bills", Name: "Bills"}}

var months = []view.Opt{{ID: "1", Name: "Jan"}, {ID: "2", Name: "Feb"}, {ID: "3", Name: "Mar"}, {ID: "4", Name: "Apr"}, {ID: "5", Name: "May"}, {ID: "6", Name: "Jun"},
	{ID: "7", Name: "Jul"}, {ID: "8", Name: "Aug"}, {ID: "9", Name: "Sep"}, {ID: "10", Name: "Oct"}, {ID: "11", Name: "Nov"}, {ID: "12", Name: "Dec"}}

// typeColours is each type's colour, for its tile and the dot on its rows.
var typeColours = map[string]string{"debt": "loans", "sip": "invested", "subscription": "spending", "bills": "cash"}

// ordinal is 1st, 2nd, 3rd, 4th, 11th, 12th, 13th, 21st ...
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		suffix = map[int]string{1: "st", 2: "nd", 3: "rd"}[n%10]
		if suffix == "" {
			suffix = "th"
		}
	}
	return strconv.Itoa(n) + suffix
}

func typeLabel(id string) string {
	for _, t := range commitmentTypes {
		if t.ID == id {
			return t.Name
		}
	}
	return id
}

func (s *Server) commitmentsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	typ := r.URL.Query().Get("type")
	all, err := s.Commitments.List(ctx, c.Scope, "")
	if err != nil {
		return err
	}
	list := all
	if typ != "" {
		if list, err = s.Commitments.List(ctx, c.Scope, typ); err != nil {
			return err
		}
	}
	accounts, err := s.Ledger.ListAccounts(ctx, c.Scope, true)
	if err != nil {
		return err
	}
	accName, accCur := map[models.ID]string{}, map[models.ID]models.Currency{}
	for _, a := range accounts {
		accName[a.ID], accCur[a.ID] = a.Name, a.Currency
	}
	vals, err := s.Report.AccountValues(ctx, c.Scope)
	if err != nil {
		return err
	}
	base := s.Market.Pack().BaseCurrency
	// the account's latest check-in rate, as the Accounts page does; no account = base currency
	toBase := func(m models.Commitment) (int64, bool) {
		cur := accCur[m.AccountID]
		if cur == "" || cur == base {
			return m.Amount, true
		}
		conv, err := (models.Money{Minor: m.Amount, Currency: cur}).Convert(base, vals.ByAccount[m.AccountID].RateMicros)
		return conv.Minor, err == nil
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return err
	}
	owners := profileNames(profiles)
	pg := view.CommitmentsPage{Filter: typ, Types: commitmentTypes}
	for _, m := range list {
		due := "Monthly on the " + ordinal(m.DueDay)
		switch {
		case m.Payment == "one-time":
			due = "Once on " + strconv.Itoa(m.DueDay) + " " + monthText(m.DueOn+"-01")
		case m.Frequency == "yearly":
			due = "Yearly on " + strconv.Itoa(m.DueDay) + " " + months[m.DueMonth-1].Name
		}
		pg.Rows = append(pg.Rows, view.CommitmentRow{ID: string(m.ID), Name: m.Name, Owner: c.ownerLabel(owners[m.ProfileID]), Type: typeLabel(m.Type), Colour: typeColours[m.Type],
			Account: accName[m.AccountID], Due: due, Amount: m.Amount, Autopay: m.Autopay, Active: m.Active})
	}
	pg.KPIs = commitmentKPIs(commitment.Outflow(all, toBase))
	return s.render(w, http.StatusOK, "commitments.html", commitmentsView{s.shell(r, c, "Commitments"), pg})
}

// commitmentKPIs is the outflow headline and one tile per type; nothing counted, no tiles (D-119).
func commitmentKPIs(o commitment.OutflowTotals) []view.KPI {
	whole := func(paise int64) int64 { return (paise + 50) / 100 * 100 } // tiles show whole rupees; the yearly line stays exact (D-140)
	if o.Monthly == 0 && o.LeftOut == 0 {
		return nil
	}
	head := view.KPI{Label: "Monthly outflow", Colour: "spending", Icon: "repeat", Paise: whole(o.Monthly), ID: "kpi-commit-monthly",
		Delta: models.FormatINR(o.Yearly) + " a year", DeltaClass: "muted", DeltaID: "kpi-commit-yearly"}
	if o.LeftOut > 0 {
		head.Note = strconv.Itoa(o.LeftOut) + " left out: no rate yet"
	}
	kpis := []view.KPI{head}
	for i, t := range commitmentTypes {
		kpis = append(kpis, view.KPI{Label: t.Name, Colour: typeColours[t.ID], Icon: []string{"landmark", "trending-up", "receipt", "zap"}[i],
			Paise: whole(o.ByType[t.ID]), ID: "kpi-commit-" + t.ID})
	}
	return kpis
}

// commitmentValues is what the drawer starts from: a saved commitment, a blank one, or the form as sent (a reload).
func (s *Server) commitmentValues(ctx context.Context, c *reqCtx, q url.Values) (url.Values, error) {
	if q.Has("type") {
		return q, nil
	}
	if id := q.Get("id"); id != "" {
		m, err := s.Commitments.Get(ctx, c.Scope, models.ID(id))
		if err != nil {
			return nil, err
		}
		v := url.Values{"id": {id}, "owner": {string(m.ProfileID)}, "name": {m.Name}, "amount": {amountText(m.Amount)}, "type": {m.Type}, "account": {string(m.AccountID)},
			"due_day": {strconv.Itoa(m.DueDay)}, "payment": {m.Payment}, "frequency": {m.Frequency}, "due_on": {m.DueOn}}
		if m.DueMonth > 0 {
			v.Set("due_month", strconv.Itoa(m.DueMonth))
		}
		if m.Autopay {
			v.Set("autopay", "1")
		}
		if m.Active {
			v.Set("active", "1")
		}
		return v, nil
	}
	who := c.ScopeID
	if _, ok := s.activeProfile(c, who); !ok && len(c.Profiles) > 0 {
		who = string(c.Profiles[0].ID)
	}
	return url.Values{"owner": {who}, "type": {"sip"}, "due_day": {"1"}, "payment": {"fixed"}, "frequency": {"monthly"}, "active": {"1"}}, nil
}

// commitmentDrawer lists the owner's accounts that fit the type: SIP investments, EMI loans, any for the rest.
func (s *Server) commitmentDrawer(ctx context.Context, c *reqCtx, v url.Values, errs map[string]string) (view.CommitmentDrawer, error) {
	d := view.CommitmentDrawer{ID: v.Get("id"), Title: "New commitment", Owner: v.Get("owner"), Name: v.Get("name"), Amount: v.Get("amount"), Type: v.Get("type"), Account: v.Get("account"),
		DueDay: v.Get("due_day"), Payment: v.Get("payment"), Frequency: v.Get("frequency"), DueMonth: v.Get("due_month"), DueOn: v.Get("due_on"),
		Autopay: v.Get("autopay") == "1", Active: v.Get("active") == "1", Solo: c.ScopeID != "household", Types: commitmentTypes, Months: months, Errors: errs}
	if d.ID != "" {
		d.Title = "Edit commitment"
	}
	for _, p := range c.Profiles {
		d.Owners = append(d.Owners, view.Opt{ID: string(p.ID), Name: p.Name})
	}
	if p, ok := s.activeProfile(c, d.Owner); ok {
		scope, err := models.NewScope(p.ID)
		if err != nil {
			return d, err
		}
		rows, err := s.Ledger.ListAccounts(ctx, scope, false)
		if err != nil {
			return d, err
		}
		for _, a := range rows {
			if (d.Type == "sip" && a.Class != "investment") || (d.Type == "debt" && a.Class != "loan") {
				continue
			}
			d.Accounts = append(d.Accounts, view.Opt{ID: string(a.ID), Name: a.Name, Cur: string(a.Currency)})
		}
	}
	return d, nil
}

func (s *Server) commitmentDrawerGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	v, err := s.commitmentValues(r.Context(), c, r.URL.Query())
	if err != nil {
		return err
	}
	d, err := s.commitmentDrawer(r.Context(), c, v, nil)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "commitmentdrawer", d)
}

func (s *Server) commitmentSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	v := r.PostForm
	errs := map[string]string{}
	in := commitment.Input{ProfileID: models.ID(v.Get("owner")), Name: v.Get("name"), AccountID: models.ID(v.Get("account")), Payment: v.Get("payment"),
		Frequency: v.Get("frequency"), Autopay: v.Get("autopay") == "1", Type: v.Get("type"), Active: v.Get("active") == "1"}
	in.DueOn = v.Get("due_on")
	var ok bool
	if in.Amount, ok = parseAmount(v.Get("amount")); !ok || in.Amount <= 0 {
		errs["amount"] = "Enter the amount."
	}
	if in.DueDay, _ = strconv.Atoi(v.Get("due_day")); in.DueDay < 1 || in.DueDay > 31 {
		errs["due_day"] = "Enter a day from 1 to 31."
	}
	in.DueMonth, _ = strconv.Atoi(v.Get("due_month"))
	if in.Payment == "fixed" && in.Frequency == "yearly" && (in.DueMonth < 1 || in.DueMonth > 12) {
		errs["due_month"] = "Pick the due month."
	}
	if _, err := time.Parse("2006-01", in.DueOn); in.Payment == "one-time" && err != nil {
		errs["due_on"] = "Enter a month, like 2027-12."
	}
	if _, ok := s.activeProfile(c, v.Get("owner")); !ok {
		errs["form"] = "Pick an active owner."
	}
	id := models.ID(v.Get("id"))
	status := http.StatusUnprocessableEntity
	if len(errs) == 0 {
		var err error
		if id == "" {
			_, err = s.Commitments.Create(ctx, in)
		} else {
			err = s.Commitments.Update(ctx, c.Scope, id, in)
		}
		switch {
		case err == nil:
			return redirect(w, r, "/commitments")
		case errors.Is(err, models.ErrInvalid):
			errs["form"] = cleanMessage(err)
		default:
			return err
		}
	}
	d, err := s.commitmentDrawer(ctx, c, v, errs)
	if err != nil {
		return err
	}
	return s.block(w, status, "commitmentdrawer", d)
}

func (s *Server) commitmentDelete(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if err := s.Commitments.Delete(r.Context(), c.Scope, models.ID(r.PathValue("id"))); err != nil {
		return err
	}
	return redirect(w, r, "/commitments")
}
