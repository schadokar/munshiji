package main

import (
	"net/http"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type checkinsView struct {
	shellPage
	view.CheckinsPage
}

func (a *app) checkinsList(w http.ResponseWriter, r *http.Request, user string) {
	sp := newShell(r, user)
	sp.Title = "Check-ins"
	slug, _ := currentScope(r)
	a.render(w, 200, "checkins.html", checkinsView{sp, fixtures.CheckinsList(slug, a.now())})
}
