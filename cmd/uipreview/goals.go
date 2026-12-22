package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
)

type goalsView struct {
	shellPage
	view.GoalsPage
}

func (a *app) goalsSnapshot() []fixtures.Goal {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]fixtures.Goal, len(a.goals))
	for i, g := range a.goals {
		alloc := map[string]int{}
		for k, v := range g.Alloc {
			alloc[k] = v
		}
		g.Alloc, out[i] = alloc, g
	}
	return out
}

func (a *app) goalsPage(w http.ResponseWriter, r *http.Request, user string) {
	sp := newShell(r, user)
	sp.Title = "Goals"
	slug, _ := currentScope(r)
	pg := fixtures.GoalsPage(a.goalsSnapshot(), a.accountsSnapshot(), a.kinds, slug, a.now(), r.URL.Query().Get("archived") == "1")
	a.render(w, 200, "goals.html", goalsView{sp, pg})
}

// drawerValues is what the drawer starts from: a saved goal, or a new one with the Scope's profile ticked.
func (a *app) goalDrawerValues(q url.Values, scope string) url.Values {
	if id := q.Get("id"); id != "" && !q.Has("name") {
		for _, g := range a.goalsSnapshot() {
			if g.ID == id {
				return fixtures.GoalValues(g)
			}
		}
	}
	if id := q.Get("id"); id == "" && !q.Has("name") && !q.Has("member") {
		who := "self"
		if _, ok := fixtures.ProfileBySlug(scope); ok {
			who = scope
		}
		return url.Values{"member": {who}}
	}
	return q
}

func (a *app) goalDrawerGet(w http.ResponseWriter, r *http.Request, _ string) {
	slug, _ := currentScope(r)
	v := a.goalDrawerValues(r.URL.Query(), slug)
	if id := v.Get("id"); id != "" && !a.goalExists(id) {
		http.NotFound(w, r)
		return
	}
	if x := v.Get("add"); x != "" && !v.Has("pct."+x) {
		v.Set("pct."+x, "")
	}
	if x := v.Get("remove"); x != "" {
		v.Del("pct." + x)
	}
	a.block(w, 200, "goaldrawer", fixtures.GoalDrawer(a.goalsSnapshot(), a.accountsSnapshot(), a.kinds, v, nil, slug == "household"))
}

func (a *app) goalExists(id string) bool {
	for _, g := range a.goalsSnapshot() {
		if g.ID == id {
			return true
		}
	}
	return false
}

// goalPreview recomputes the summary, each row's free share and the Save button as % are typed.
func (a *app) goalPreview(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	d := fixtures.GoalDrawer(a.goalsSnapshot(), a.accountsSnapshot(), a.kinds, r.PostForm, nil, false)
	a.block(w, 200, "goalpreview", d)
}

// goalSave re-checks the rules the drawer showed live (D-034); on errors the drawer comes back with the values.
func (a *app) goalSave(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	v := r.PostForm
	goals, accts := a.goalsSnapshot(), a.accountsSnapshot()
	errs := map[string]string{}
	id := v.Get("id")
	var g fixtures.Goal
	if id != "" {
		found := false
		for _, x := range goals {
			if x.ID == id {
				g, found = x, true
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
	}
	g.Name = strings.TrimSpace(v.Get("name"))
	if g.Name == "" {
		errs["name"] = "Name is required."
	}
	if t, ok := fixtures.ParseAmount(v.Get("target")); !ok || t <= 0 {
		errs["target"] = "Enter the target amount."
	} else {
		g.Target = t / 100
	}
	g.Date = ""
	if d := v.Get("date"); d != "" {
		if _, err := time.Parse("2006-01", d); err != nil {
			errs["date"] = "Enter a month, like 2027-12, or leave it empty."
		} else {
			g.Date = d
		}
	}
	g.Members = nil
	on := map[string]bool{}
	for _, p := range fixtures.ActiveProfiles() {
		for _, m := range v["member"] {
			if m == p.Slug() {
				g.Members, on[m] = append(g.Members, m), true
			}
		}
	}
	if len(g.Members) == 0 {
		errs["members"] = "Pick at least one member."
	}
	g.Alloc = map[string]int{}
	for _, acct := range fixtures.Eligible(accts, a.kinds, on) { // others' accounts are ignored
		if !v.Has("pct." + acct.ID) { // a removed row is no allocation
			continue
		}
		raw := v.Get("pct." + acct.ID)
		bp, ok := fixtures.ParsePct(raw)
		switch {
		case !ok:
			errs["pct-"+acct.ID] = "Enter a % from 0 to 100."
		case bp > 0 && fixtures.OthersBP(goals, id, acct.ID)+bp > 10000:
			errs["pct-"+acct.ID] = "This goes over 100% across goals (" + fixtures.BPText(fixtures.OthersBP(goals, id, acct.ID)) + "% is used by other goals)."
		case bp > 0:
			g.Alloc[acct.ID] = bp
		}
	}
	if len(errs) > 0 {
		slug, _ := currentScope(r)
		d := fixtures.GoalDrawer(goals, accts, a.kinds, v, errs, slug == "household")
		a.block(w, http.StatusUnprocessableEntity, "goaldrawer", d)
		return
	}

	a.mu.Lock()
	if id != "" {
		for i := range a.goals {
			if a.goals[i].ID == id {
				g.ID, g.Archived = id, a.goals[i].Archived
				a.goals[i] = g
			}
		}
	} else {
		g.ID = slugify(g.Name)
		for n, taken := 2, true; taken; n++ {
			taken = false
			for _, x := range a.goals {
				taken = taken || x.ID == g.ID
			}
			if taken {
				g.ID = slugify(g.Name) + "-" + strconv.Itoa(n)
			}
		}
		a.goals = append(a.goals, g)
	}
	a.mu.Unlock()
	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", "/goals")
		return
	}
	http.Redirect(w, r, "/goals", http.StatusSeeOther)
}

func (a *app) goalArchive(archive bool) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		id, found := r.PathValue("id"), false
		a.mu.Lock()
		for i := range a.goals {
			if a.goals[i].ID == id {
				a.goals[i].Archived, found = archive, true
			}
		}
		a.mu.Unlock()
		if !found {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/goals", http.StatusSeeOther)
	}
}
