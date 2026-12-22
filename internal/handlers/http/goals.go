package handlers

import (
	"context"
	"errors"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/goal"
)

type goalsView struct {
	shellPage
	view.GoalsPage
}

func (s *Server) colourOf(profiles []models.Profile) map[models.ID]template.CSS {
	m := map[models.ID]template.CSS{}
	for i, p := range profiles {
		m[p.ID] = view.OwnerColour(i, len(profiles))
	}
	return m
}

func (s *Server) goalsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	list, err := s.Goals.ListGoals(ctx, c.Scope, true)
	if err != nil {
		return err
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return err
	}
	names, colours := profileNames(profiles), s.colourOf(profiles)
	var pg view.GoalsPage
	for _, p := range list {
		card := goalCard(p, names, colours)
		if p.Goal.Archived {
			pg.Archived = append(pg.Archived, card)
		} else {
			pg.Cards = append(pg.Cards, card)
		}
	}
	pg.ArchivedCount, pg.ShowArchived = len(pg.Archived), r.URL.Query().Get("archived") == "1"
	if len(pg.Cards) > 0 {
		sum, err := s.Goals.Summary(ctx, c.Scope)
		if err != nil {
			return err
		}
		card := view.GoalSummaryCard{Funded: sum.Funded, Target: sum.Target, PerMonth: sum.PerMonth, Unallocated: sum.Unallocated,
			Pct: sum.Pct, NoDate: sum.NoDate, Past: sum.Past, Goals: sum.Goals, Shared: sum.Shared}.Finish()
		pg.Summary = &card
	}
	return s.render(w, http.StatusOK, "goals.html", goalsView{s.shell(r, c, "Goals"), pg})
}

func goalCard(p goal.Progress, names map[models.ID]string, colours map[models.ID]template.CSS) view.GoalCard {
	g := p.Goal
	card := view.GoalCard{ID: string(g.ID), Name: g.Name, Date: monthText(g.TargetOn), Value: p.Current, Target: g.TargetAmount,
		Pct: int(min(100, p.PercentBP/100)), Done: p.Achieved, Shared: len(g.Members) > 1, MilestoneHit: p.MilestoneHit}
	if g.Milestone > 0 {
		card.MilestonePct = strconv.FormatFloat(float64(g.Milestone)*100/float64(g.TargetAmount), 'f', 1, 64)
	}
	for _, f := range p.Funding {
		card.Allocs = append(card.Allocs, view.GoalAlloc{Name: f.AccountName, Owner: names[f.ProfileID], Pct: bpText(f.ShareBP), Amount: f.Contributed, Colour: colours[f.ProfileID]})
		card.AllocTotal += f.Contributed
	}
	for _, m := range p.Members {
		card.Chips = append(card.Chips, view.GoalChip{Name: names[m.ProfileID], Colour: colours[m.ProfileID], Amount: m.Amount})
	}
	card.Bar = []view.BarSeg{{Colour: view.BandColour(card.Pct, card.Done),
		Width: strconv.FormatFloat(math.Min(100, float64(p.Current)*100/float64(g.TargetAmount)), 'f', 1, 64)}}
	switch {
	case p.Achieved:
	case !p.HasDate:
		card.Pace, card.Left = "nodate", p.Left
	case p.Overdue:
		card.Pace, card.Left, card.Months = "passed", p.Left, 0
	default:
		card.Pace, card.Left, card.Months, card.PerMonth = "ok", p.Left, p.MonthsLeft, p.NeededPerMonth
	}
	return card
}

// ---- the drawer ----

// goalValues is what the drawer starts from: a saved goal, or a new one with the Scope's profile ticked.
func (s *Server) goalValues(ctx context.Context, c *reqCtx, q url.Values) (url.Values, error) {
	if id := q.Get("id"); id != "" && !q.Has("name") {
		g, err := s.Goals.GetGoal(ctx, models.ID(id))
		if err != nil {
			return nil, err
		}
		v := url.Values{"id": {id}, "name": {g.Name}, "target": {amountText(g.TargetAmount)}}
		if g.Milestone > 0 {
			v.Set("milestone", amountText(g.Milestone))
		}
		if len(g.TargetOn) >= 7 {
			v.Set("date", g.TargetOn[:7])
		}
		var prev []string
		for _, m := range g.Members {
			v.Add("member", string(m))
			prev = append(prev, string(m))
		}
		v.Set("prev", strings.Join(prev, ","))
		for _, a := range g.Allocations {
			v.Set("pct."+string(a.AccountID), bpText(a.ShareBP))
		}
		return v, nil
	}
	if q.Get("id") == "" && !q.Has("name") && !q.Has("member") {
		who := ""
		if _, ok := s.activeProfile(c, c.ScopeID); ok {
			who = c.ScopeID
		} else if len(c.Profiles) > 0 {
			who = string(c.Profiles[0].ID)
		}
		return url.Values{"member": {who}}, nil
	}
	return q, nil
}

// goalDrawer builds the drawer from form values. A row is "over" when this goal's % plus what
// other active goals use passes 100.
func (s *Server) goalDrawer(ctx context.Context, c *reqCtx, v url.Values, errs map[string]string) (view.GoalDrawer, error) {
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return view.GoalDrawer{}, err
	}
	names, colours := profileNames(profiles), s.colourOf(profiles)
	d := view.GoalDrawer{ID: v.Get("id"), Title: "New goal", Name: v.Get("name"), Target: v.Get("target"), Milestone: v.Get("milestone"), Date: v.Get("date"), Errors: errs}
	on := map[string]bool{}
	for _, m := range v["member"] {
		on[m] = true
	}
	var members []models.ID
	var cur []string
	for _, p := range c.Profiles {
		d.Members = append(d.Members, view.MemberOpt{Slug: string(p.ID), Name: p.Name, Colour: colours[p.ID], On: on[string(p.ID)]})
		if on[string(p.ID)] {
			members, cur = append(members, p.ID), append(cur, string(p.ID))
		}
	}
	d.Prev = strings.Join(cur, ",")
	if d.ID != "" {
		d.Title = "Edit goal"
		if g, err := s.Goals.GetGoal(ctx, models.ID(d.ID)); err == nil {
			d.Archived = g.Archived
		}
	}

	var funded int64
	var over []string
	if len(members) > 0 {
		opts, err := s.Goals.AllocationOptions(ctx, models.ID(d.ID), members)
		if err != nil {
			return d, err
		}
		scope, err := models.NewScope(members...)
		if err != nil {
			return d, err
		}
		vals, err := s.Report.AccountValues(ctx, scope)
		if err != nil {
			return d, err
		}
		for _, o := range opts {
			val := vals.ByAccount[o.Account.ID].Value
			if !v.Has("pct." + string(o.Account.ID)) { // not in the goal yet: offered in the dropdown
				owner := ""
				if c.ScopeID == "household" {
					owner = names[o.Account.ProfileID]
				}
				opt := view.NewAddOpt(string(o.Account.ID), o.Account.Name, owner, bpText(o.UsedBP), val)
				if o.FreeBP <= 0 {
					d.Full = append(d.Full, opt)
				} else {
					d.Add = append(d.Add, opt)
				}
				continue
			}
			mine, _ := parseScaled(v.Get("pct."+string(o.Account.ID)), 2)
			r := view.AllocRow{ID: string(o.Account.ID), Name: o.Account.Name, Owner: names[o.Account.ProfileID], Value: val,
				Mine: v.Get("pct." + string(o.Account.ID)), Others: bpText(o.UsedBP), Free: bpText(max(0, o.FreeBP)),
				OthersPct: int(min(100, o.UsedBP/100))}
			r.MinePct = int(min(int64(100-r.OthersPct), mine/100))
			if r.Over = o.UsedBP+mine > 10000; r.Over {
				r.OverBy = bpText(o.UsedBP + mine - 10000)
				over = append(over, o.Account.Name)
			}
			funded += val * mine / 10000
			d.Rows = append(d.Rows, r)
		}
	}
	// dropped allocations: someone was just unticked while their accounts had a %
	if prev := v.Get("prev"); prev != "" {
		var who []string
		count := 0
		for _, m := range strings.Split(prev, ",") {
			if on[m] {
				continue
			}
			n, err := s.pctCount(ctx, v, models.ID(m))
			if err != nil {
				return d, err
			}
			if n > 0 {
				who, count = append(who, names[models.ID(m)]), count+n
			}
		}
		if count > 0 {
			d.DroppedText = strings.Join(who, ", ") + ": " + strconv.Itoa(count) + " funding share(s) will be removed when you save."
		}
	}
	t, _ := parseAmount(v.Get("target"))
	d.Summary = view.GoalSummary{Funded: funded, Target: t, OverText: strings.Join(over, ", ")}
	if t > 0 {
		d.Summary.Pct = int(math.Round(float64(funded) * 100 / float64(t)))
	}
	return d, nil
}

// pctCount counts the accounts of a profile that have a funding % typed in the form.
func (s *Server) pctCount(ctx context.Context, v url.Values, profile models.ID) (int, error) {
	scope, err := models.NewScope(profile)
	if err != nil {
		return 0, err
	}
	rows, err := s.Ledger.ListAccounts(ctx, scope, false)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, a := range rows {
		if bp, _ := parseScaled(v.Get("pct."+string(a.ID)), 2); bp > 0 {
			n++
		}
	}
	return n, nil
}

func (s *Server) goalDrawerGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	v, err := s.goalValues(r.Context(), c, r.URL.Query())
	if err != nil {
		return err
	}
	if a := v.Get("add"); a != "" && !v.Has("pct."+a) {
		v.Set("pct."+a, "")
	}
	if x := v.Get("remove"); x != "" {
		v.Del("pct." + x)
	}
	d, err := s.goalDrawer(r.Context(), c, v, nil)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "goaldrawer", d)
}

// goalPreview recomputes the summary, each row's free share and the Save button as % are typed.
func (s *Server) goalPreview(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	d, err := s.goalDrawer(r.Context(), c, r.PostForm, nil)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "goalpreview", d)
}

// goalSave re-checks the rules the drawer showed live (D-034); on errors the drawer comes back with the values.
func (s *Server) goalSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	v := r.PostForm
	errs := map[string]string{}
	id := models.ID(v.Get("id"))

	in := goal.Input{Name: strings.TrimSpace(v.Get("name"))}
	if in.Name == "" {
		errs["name"] = "Name is required."
	}
	if t, ok := parseAmount(v.Get("target")); !ok || t <= 0 {
		errs["target"] = "Enter the target amount."
	} else {
		in.TargetAmount = t
	}
	if m := v.Get("milestone"); m != "" {
		if x, ok := parseAmount(m); !ok || x <= 0 || x >= in.TargetAmount && in.TargetAmount > 0 {
			errs["milestone"] = "Enter an amount above 0 and below the target, or leave it empty."
		} else {
			in.Milestone = x
		}
	}
	if d := v.Get("date"); d != "" {
		if _, err := time.Parse("2006-01", d); err != nil {
			errs["date"] = "Enter a month, like 2027-12, or leave it empty."
		} else {
			in.TargetOn = d + "-01"
		}
	}
	on := map[string]bool{}
	for _, p := range c.Profiles {
		for _, m := range v["member"] {
			if m == string(p.ID) && !on[m] {
				in.Members, on[m] = append(in.Members, p.ID), true
			}
		}
	}
	if len(in.Members) == 0 {
		errs["members"] = "Pick at least one member."
	} else {
		opts, err := s.Goals.AllocationOptions(ctx, id, in.Members) // others' accounts are ignored
		if err != nil {
			return err
		}
		for _, o := range opts {
			key := string(o.Account.ID)
			if !v.Has("pct." + key) { // a removed row is no allocation
				continue
			}
			bp, ok := parseScaled(v.Get("pct."+key), 2)
			switch {
			case !ok || bp > 10000:
				errs["pct-"+key] = "Enter a % from 0 to 100."
			case bp > 0 && o.UsedBP+bp > 10000:
				errs["pct-"+key] = "This goes over 100% across goals (" + bpText(o.UsedBP) + "% is used by other goals)."
			case bp > 0:
				in.Allocations = append(in.Allocations, models.Allocation{AccountID: o.Account.ID, ShareBP: bp})
			}
		}
	}
	if len(errs) == 0 {
		var err error
		if id != "" {
			_, err = s.Goals.EditGoal(ctx, id, in)
		} else {
			_, err = s.Goals.CreateGoal(ctx, in)
		}
		switch {
		case err == nil:
			return redirect(w, r, "/goals")
		case errors.Is(err, models.ErrInvalid) || errors.Is(err, models.ErrConflict):
			errs["name"] = cleanMessage(err)
		default:
			return err
		}
	}
	d, err := s.goalDrawer(ctx, c, v, errs)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusUnprocessableEntity, "goaldrawer", d)
}

func (s *Server) goalArchive(archive bool) handler {
	return func(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
		id := models.ID(r.PathValue("id"))
		var err error
		if archive {
			err = s.Goals.ArchiveGoal(r.Context(), id)
		} else {
			err = s.Goals.UnarchiveGoal(r.Context(), id)
		}
		if err != nil {
			return err
		}
		return redirect(w, r, "/goals")
	}
}
