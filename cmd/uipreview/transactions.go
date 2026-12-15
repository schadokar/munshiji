package main

import (
	"net/http"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type txView struct {
	shellPage
	view.TransactionsPage
	Notice string
}

// transactions reads the filter from the query string; the default range is the last 3 months.
func (a *app) transactions(w http.ResponseWriter, r *http.Request, user string) {
	now := a.now()
	q := view.TxQuery{
		From:        time.Date(now.Year(), now.Month()-3, 1, 0, 0, 0, 0, time.UTC),
		To:          time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC),
		Category:    r.URL.Query().Get("category"),
		Account:     r.URL.Query().Get("account"),
		Withdrawals: r.URL.Query().Get("kind") == "withdrawals",
	}
	if t, err := time.Parse("2006-01", r.URL.Query().Get("from")); err == nil {
		q.From = t
	}
	if t, err := time.Parse("2006-01", r.URL.Query().Get("to")); err == nil {
		q.To = t
	}
	sp := newShell(r, user)
	sp.Title = "Transactions"
	slug, _ := currentScope(r)
	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = "Check-in saved."
	}
	a.render(w, 200, "transactions.html", txView{sp, fixtures.Transactions(slug, q), notice})
}
