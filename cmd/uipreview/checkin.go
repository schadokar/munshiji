package main

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/web"
)

type checkinView struct {
	shellPage
	view.CheckinForm
	ExistsID, Month string
	Picks           []view.PickRow
}

// checkinNew opens the form for ?profile=<slug>, or asks which profile (Household scope).
func (a *app) checkinNew(w http.ResponseWriter, r *http.Request, user string) {
	sp := newShell(r, user)
	sp.Title = "Take snapshot"
	p, ok := fixtures.ProfileBySlug(r.URL.Query().Get("profile"))
	if !ok {
		var picks []view.PickRow
		for _, f := range fixtures.ActiveProfiles() {
			picks = append(picks, view.PickRow{Slug: f.Slug(), Name: f.Name, Initials: strings.ToUpper(f.Name[:2]), Last: "no check-in yet", Due: true})
		}
		a.render(w, 200, "checkin_new.html", checkinView{shellPage: sp, Picks: picks})
		return
	}
	date := a.now()
	if t, err := time.Parse("2006-01-02", r.URL.Query().Get("date")); err == nil {
		date = t
	}
	// one check-in per profile per month (C-21)
	if id, last, ok := fixtures.LastCheckin(p.Slug()); ok && last.Year() == date.Year() && last.Month() == date.Month() {
		sp.For = p.Name
		a.render(w, http.StatusConflict, "checkin_new.html", checkinView{shellPage: sp, ExistsID: id, Month: date.Format("Jan 2006")})
		return
	}
	f, ok := fixtures.Checkin(p.Slug(), false, date)
	if !ok {
		http.NotFound(w, r)
		return
	}
	sp.Title = "Take snapshot"
	a.render(w, 200, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// checkinEdit opens a saved check-in with its saved values.
func (a *app) checkinEdit(w http.ResponseWriter, r *http.Request, user string) {
	slug, ok := fixtures.CheckinProfile(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	date, _ := fixtures.CheckinDate(r.PathValue("id"))
	f, _ := fixtures.Checkin(slug, true, date)
	sp := newShell(r, user)
	sp.Title = "Take snapshot"
	a.render(w, 200, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// parseInputs reads the posted form. Names: acc.<id>, con.<acc>.<k>.val|on, inc.<k>.val, exp.<k>.val,
// wd.<k>.val, fx.<CUR>. "remove" names a row (e.g. exp.77) to leave out.
func parseInputs(r *http.Request) fixtures.Inputs {
	in := fixtures.Inputs{Balances: map[string]int64{}, Contribs: map[string]int64{}, Rates: map[string]float64{}, Posted: true}
	skip := r.PostFormValue("remove")
	for name, vals := range r.PostForm {
		if skip != "" && strings.HasPrefix(name, skip+".") {
			continue
		}
		kind, rest, _ := strings.Cut(name, ".")
		if kind == "fx" {
			if f, err := strconv.ParseFloat(vals[0], 64); err == nil && f > 0 {
				in.Rates[rest] = f
			} else {
				in.Invalid++
			}
			continue
		}
		if strings.HasSuffix(name, ".to_val") { // the amount received: checked, not summed
			if _, ok := fixtures.ParseAmount(vals[0]); !ok {
				in.Invalid++
			}
			continue
		}
		if kind == "con" && !strings.HasSuffix(name, ".val") { // an entry's date
			continue
		}
		if kind != "acc" && kind != "con" && !strings.HasSuffix(name, ".val") {
			continue
		}
		v, ok := fixtures.ParseAmount(vals[0])
		if !ok {
			in.Invalid++
			continue
		}
		switch kind {
		case "acc":
			in.Balances[rest] = v
		case "con":
			acc, _, _ := strings.Cut(rest, ".")
			in.Contribs[acc] += v // entries of one account add up
		case "inc":
			in.Income = append(in.Income, v)
		case "exp":
			in.Expenses = append(in.Expenses, v)
		case "wd":
			in.Withdrawals = append(in.Withdrawals, v)
		}
	}
	return in
}

// preview returns the Live panel (and section totals) for the posted values.
func (a *app) preview(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	p, ok := fixtures.LivePanel(r.PostFormValue("profile"), r.PostFormValue("edit") != "", parseInputs(r))
	if !ok {
		http.Error(w, "unknown profile", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	view.RenderBlock(w, web.FS, "preview", p, transactionsEnabled)
}

// rows returns one empty row for htmx to append; k is a unique key chosen by the browser.
func (a *app) rows(w http.ResponseWriter, r *http.Request, _ string) {
	f, ok := fixtures.Checkin(r.URL.Query().Get("profile"), true, a.now())
	if !ok {
		http.NotFound(w, r)
		return
	}
	k := r.URL.Query().Get("k")
	var block string
	var data any
	switch r.PathValue("kind") {
	case "expense":
		block, data = "exprow", map[string]any{"Row": view.ExpenseRow{Key: k, Cat: "Other"}, "From": f.PaidFrom, "Cats": f.Categories}
	case "withdrawal":
		block, data = "wdrow", map[string]any{"Row": view.WithdrawalRow{Key: k}, "From": f.WithdrawFrom, "To": f.WithdrawTo}
	case "income":
		block, data = "incrow", view.LineRow{Key: k}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	view.RenderBlock(w, web.FS, block, data, transactionsEnabled)
}

// save checks the form and goes to Transactions (the preview stores nothing). On an error the
// form comes back with what was typed and the message at the top (X-14).
func (a *app) saveCheckin(w http.ResponseWriter, r *http.Request, user string) {
	r.ParseForm()
	slug, edit := r.PostFormValue("profile"), r.PostFormValue("edit") != ""
	date := a.now()
	if t, err := time.Parse("2006-01-02", r.PostFormValue("date")); err == nil {
		date = t
	}
	if id, last, ok := fixtures.LastCheckin(slug); ok && !edit && last.Year() == date.Year() && last.Month() == date.Month() {
		a.formWithError(w, r, user, http.StatusConflict, "You already have a check-in for "+date.Format("Jan 2006")+".", "/checkins/"+id)
		return
	}
	if parseInputs(r).Invalid > 0 {
		a.formWithError(w, r, user, http.StatusUnprocessableEntity, "Some amounts are not valid numbers. Fix the fields marked red and save again.", "")
		return
	}
	if !transactionsEnabled {
		http.Redirect(w, r, "/accounts?saved=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/transactions?saved=1", http.StatusSeeOther)
}

func (a *app) formWithError(w http.ResponseWriter, r *http.Request, user string, status int, msg, href string) {
	slug, edit := r.PostFormValue("profile"), r.PostFormValue("edit") != ""
	date := a.now()
	if t, err := time.Parse("2006-01-02", r.PostFormValue("date")); err == nil {
		date = t
	}
	f, ok := fixtures.Checkin(slug, edit, date)
	if !ok {
		http.Error(w, msg, status)
		return
	}
	keepPosted(&f, r)
	f.Panel, _ = fixtures.LivePanel(slug, edit, parseInputs(r))
	f.Error, f.ErrorHref = msg, href
	sp := newShell(r, user)
	sp.Title = "Take snapshot"
	a.render(w, status, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// posted groups fields like exp.<k>.<field> by row key, in key order.
func posted(r *http.Request, prefix string) (keys []string, rows map[string]map[string]string) {
	rows = map[string]map[string]string{}
	for name, vals := range r.PostForm {
		if rest, ok := strings.CutPrefix(name, prefix+"."); ok {
			k, field, _ := strings.Cut(rest, ".")
			if rows[k] == nil {
				rows[k] = map[string]string{}
				keys = append(keys, k)
			}
			rows[k][field] = vals[0]
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) < len(keys[j]) || (len(keys[i]) == len(keys[j]) && keys[i] < keys[j])
	})
	return
}

// keepPosted puts what the user typed back into the form, valid or not.
func keepPosted(f *view.CheckinForm, r *http.Request) {
	for _, groups := range [][]view.CheckinGroup{f.Assets, f.Liabilities} {
		for _, g := range groups {
			for i, row := range g.Rows {
				if v, ok := r.PostForm["acc."+row.ID]; ok {
					g.Rows[i].Value = v[0]
				}
			}
		}
	}
	for i, c := range f.Contributions {
		if v, ok := r.PostForm["con."+c.Acc+".0.val"]; ok {
			f.Contributions[i].Entries[0].Value = v[0]
		}
	}
	for i, x := range f.FX {
		if v, ok := r.PostForm["fx."+x.Currency]; ok {
			f.FX[i].Value = v[0]
		}
	}
	prev := map[string]int64{}
	for _, l := range f.Income {
		prev[l.Key] = l.Prev
	}
	f.Income, f.Expenses, f.Withdrawals = nil, nil, nil
	keys, rows := posted(r, "inc")
	for _, k := range keys {
		f.Income = append(f.Income, view.LineRow{Key: k, Name: rows[k]["name"], Value: rows[k]["val"], Prev: prev[k]})
	}
	keys, rows = posted(r, "exp")
	for _, k := range keys {
		m := rows[k]
		f.Expenses = append(f.Expenses, view.ExpenseRow{Key: k, Acc: m["acc"], Cat: m["cat"], Note: m["note"], Value: m["val"]})
	}
	keys, rows = posted(r, "wd")
	for _, k := range keys {
		m := rows[k]
		f.Withdrawals = append(f.Withdrawals, view.WithdrawalRow{Key: k, From: m["from"], To: m["to"], Note: m["note"], Value: m["val"]})
	}
}

func (a *app) deleteCheckin(w http.ResponseWriter, r *http.Request, _ string) {
	http.Redirect(w, r, "/accounts?tab=history", http.StatusSeeOther)
}
