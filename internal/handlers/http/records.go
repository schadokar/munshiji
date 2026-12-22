package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/record"
)

// loanFields reads the optional loan records of the account form (D-127). Blank = no row.
func loanFields(v url.Values, errs map[string]string) record.LoanFields {
	var f record.LoanFields
	for key, dst := range map[string]*int64{"asset_price": &f.AssetPrice, "down_payment": &f.DownPayment, "fee": &f.Fee} {
		n, ok := parseAmount(v.Get(key))
		if !ok {
			errs[key] = "Enter an amount, or leave it blank."
		}
		*dst = n
	}
	f.DownPaymentOn = strings.TrimSpace(v.Get("down_date"))
	if _, err := time.Parse("2006-01-02", f.DownPaymentOn); f.DownPayment > 0 && err != nil {
		errs["down_date"] = "Enter the down payment date."
	}
	return f
}

func qtyText(q int64) string { return strconv.FormatFloat(float64(q)/1000, 'f', -1, 64) }

// recordsFor builds the buy/sell block of a holding; v is the add form as typed.
func (s *Server) recordsFor(r *http.Request, c *reqCtx, a models.Account, v url.Values, errs map[string]string, open bool) (*view.Records, error) {
	entries, err := s.Records.List(r.Context(), c.Scope, a.ID)
	if err != nil {
		return nil, err
	}
	rec := &view.Records{AccountID: string(a.ID), Types: record.Types(a.Kind, a.Class), Unit: "units", QtyLabel: "Units", PriceLabel: "NAV / price", V: v, Errors: errs, Open: open}
	if strings.HasSuffix(a.Kind, "gold") {
		rec.Unit, rec.QtyLabel, rec.PriceLabel = "g", "Grams", "Price per gram"
	}
	for _, e := range entries {
		row := view.EntryRow{ID: string(e.ID), Date: e.OnDate, Type: e.Type, Amount: e.Amount, Price: e.UnitPrice}
		if e.Quantity > 0 {
			row.Qty = qtyText(e.Quantity)
		}
		rec.Rows = append(rec.Rows, row)
	}
	return rec, nil
}

// entryAdd adds a buy or sell and swaps the section back in, still open.
func (s *Server) entryAdd(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	v := r.PostForm
	a, err := s.Ledger.GetAccount(ctx, models.ID(r.PathValue("id")))
	if err != nil {
		return err
	}
	errs := map[string]string{}
	in := record.Input{Type: v.Get("type"), OnDate: v.Get("date"), Note: strings.TrimSpace(v.Get("note"))}
	if types := record.Types(a.Kind, a.Class); len(types) == 1 {
		in.Type = types[0]
	}
	var ok bool
	if in.Amount, ok = parseAmount(v.Get("amount")); !ok || in.Amount <= 0 {
		errs["amount"] = "Enter the amount."
	}
	if in.Quantity, ok = parseScaled(v.Get("qty"), 3); !ok {
		errs["qty"] = "Enter a number, or leave it blank."
	}
	if in.UnitPrice, ok = parseAmount(v.Get("price")); !ok {
		errs["price"] = "Enter an amount, or leave it blank."
	}
	if _, err := time.Parse("2006-01-02", in.OnDate); err != nil {
		errs["date"] = "Enter the date."
	}
	if len(errs) == 0 {
		switch err := s.Records.Add(ctx, c.Scope, a.ID, in); {
		case err == nil:
			v = url.Values{}
		case errors.Is(err, models.ErrInvalid):
			errs["amount"] = cleanMessage(err)
		default:
			return err
		}
	}
	rec, err := s.recordsFor(r, c, a, v, errs, true)
	if err != nil {
		return err
	}
	status := http.StatusOK
	if len(errs) > 0 {
		status = http.StatusUnprocessableEntity
	}
	return s.block(w, status, "records", rec)
}

func (s *Server) entryDelete(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	a, err := s.Ledger.GetAccount(ctx, models.ID(r.PathValue("id")))
	if err != nil {
		return err
	}
	if err := s.Records.Delete(ctx, c.Scope, a.ID, models.ID(r.PathValue("eid"))); err != nil {
		return err
	}
	rec, err := s.recordsFor(r, c, a, url.Values{}, nil, true)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "records", rec)
}
