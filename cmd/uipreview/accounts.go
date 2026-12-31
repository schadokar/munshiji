package main

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/fixtures"
	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/web"
)

type acctView struct {
	shellPage
	view.AccountsPage
}

var currencies = []string{"INR", "USD", "EUR"}

func (a *app) accountsSnapshot() []fixtures.Acct {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]fixtures.Acct(nil), a.accts...)
}

func (a *app) accountsPage(w http.ResponseWriter, r *http.Request, user string) {
	sp := newShell(r, user)
	sp.Title = "Snapshot"
	if !transactionsEnabled && r.URL.Query().Get("saved") == "1" {
		sp.Flash = "Snapshot saved."
	}
	slug, _ := currentScope(r)
	pg := fixtures.AccountsPage(a.accountsSnapshot(), a.kinds, slug, r.URL.Query().Get("archived") == "1")
	if r.URL.Query().Get("tab") == "history" {
		pg = view.AccountsPage{History: true, Past: fixtures.CheckinsList(slug, a.now())}
	}
	a.render(w, 200, "accounts.html", acctView{sp, pg})
}

func (a *app) block(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	view.RenderBlock(w, web.FS, name, data, transactionsEnabled)
}

func plain(paise int64) string { return strings.TrimPrefix(models.FormatINR(paise), "₹") }

// emiFormula is the standard EMI: P·r·(1+r)^n ÷ ((1+r)^n − 1), r = annual rate ÷ 12.
func emiFormula(principal, annualPct float64, months int) float64 {
	r := annualPct / 1200
	if r == 0 {
		return principal / float64(months)
	}
	pow := math.Pow(1+r, float64(months))
	return principal * r * pow / (pow - 1)
}

// emiFor reads the loan fields of a form and returns the formula's EMI in rupees, if they are usable.
func emiFor(v url.Values) (float64, bool) {
	p, ok := fixtures.ParseAmount(v.Get("principal"))
	rate, err := strconv.ParseFloat(v.Get("rate"), 64)
	n, err2 := strconv.Atoi(v.Get("tenure"))
	if !ok || p <= 0 || err != nil || rate <= 0 || err2 != nil || n <= 0 {
		return 0, false
	}
	return emiFormula(float64(p)/100, rate, n), true
}

func emiHint(emi float64) string {
	return fmt.Sprintf("Formula gives %s. Keep the bank's figure if it differs.", models.FormatINR(int64(math.Round(emi))*100))
}

func (a *app) findAcct(id string) (fixtures.Acct, bool) {
	for _, x := range a.accountsSnapshot() {
		if x.ID == id {
			return x, true
		}
	}
	return fixtures.Acct{}, false
}

// drawerFor builds the drawer from form values. Which blocks show follows the kind (D-046, D-055).
func (a *app) drawerFor(v url.Values, editID string, errs map[string]string, scope string) view.AccountDrawer {
	kind := v.Get("kind")
	if _, ok := a.kinds[kind]; !ok {
		kind = "savings"
	}
	k := a.kinds[kind]
	owner := v.Get("owner")
	if _, ok := fixtures.ProfileBySlug(owner); !ok {
		owner = "self"
		if _, ok := fixtures.ProfileBySlug(scope); ok {
			owner = scope
		}
	}
	d := view.AccountDrawer{Edit: editID != "", EditID: editID, Title: "Add account", NameLabel: "Name", ShowName: true, Name: v.Get("name"),
		Kind: kind, KindLabel: k.Label, Owner: owner, Currency: v.Get("currency"), Tag: v.Get("tag"), Parent: v.Get("parent"),
		KindGroups: view.KindGroups(a.kindList), Currencies: currencies, Tags: fixtures.ActiveTags(), Errors: errs,
		CatalogueID: v.Get("catalogue_id"), Principal: v.Get("principal"), Rate: v.Get("rate"), Tenure: v.Get("tenure"),
		Start: v.Get("start"), EMI: v.Get("emi"), EMITouched: v.Get("emi_touched") == "1"}
	if d.Currency == "" {
		d.Currency = "INR"
	}
	for _, p := range fixtures.ActiveProfiles() {
		d.Owners = append(d.Owners, view.Opt{ID: p.Slug(), Name: p.Name})
	}
	if k.RequiresParent == "brokerage" {
		d.ShowBrokerage = true
		for _, x := range a.accountsSnapshot() {
			if x.Kind == "brokerage" && x.Owner == owner && !x.Archived {
				d.Brokerages = append(d.Brokerages, view.Opt{ID: x.ID, Name: x.Name})
			}
		}
	}
	if k.Catalogue != "" && editID == "" {
		d.ShowCatalogue, d.CatType = true, k.Catalogue
		d.CatLabel = map[string]string{"bank": "Bank", "brokerage": "Brokerage firm", "mf": "Fund"}[k.Catalogue]
		d.NameLabel = "Name (filled from the list, or typed)"
	}
	if d.LoanTerms = k.Class == "loan"; d.LoanTerms {
		if emi, ok := emiFor(v); ok {
			d.EMIHint = emiHint(emi)
			if !d.EMITouched {
				d.EMI = plain(int64(math.Round(emi)) * 100)
			}
		}
	}
	if d.ShowClass = slices.Contains([]string{"mutual_fund", "stock", "nps", "etf", "reit_invit", "sif", "pms", "aif"}, kind); d.ShowClass { // D-143; no resolution in the preview
		d.Classes, d.AssetClass, d.AutoLabel = view.AssetClasses, v.Get("asset_class"), "Auto"
	}
	if d.Edit {
		d.Title = "Edit account"
		d.GoalsText = a.goalsUsing(editID)
		d.HistoryHref = "/reports?tab=timeline&account=" + editID
	}
	return d
}

func (a *app) drawerGet(w http.ResponseWriter, r *http.Request, _ string) {
	slug, _ := currentScope(r)
	q := r.URL.Query()
	if id := q.Get("edit"); id != "" {
		if _, ok := a.findAcct(id); !ok {
			http.NotFound(w, r)
			return
		}
	}
	a.block(w, 200, "drawer", a.drawerFor(q, q.Get("edit"), nil, slug))
}

// editGet opens the drawer on a saved account.
func (a *app) editGet(w http.ResponseWriter, r *http.Request, _ string) {
	x, ok := a.findAcct(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	v := url.Values{"name": {x.Name}, "kind": {x.Kind}, "owner": {x.Owner}, "currency": {x.Currency}, "tag": {x.Tag}, "parent": {x.Parent}, "emi_touched": {"1"}}
	if x.Loan != nil {
		v.Set("principal", plain(x.Loan.Principal))
		v.Set("rate", strconv.FormatFloat(x.Loan.Rate, 'f', -1, 64))
		v.Set("tenure", strconv.Itoa(x.Loan.Tenure))
		v.Set("start", x.Loan.Start)
		v.Set("emi", plain(x.Loan.EMI))
	}
	d := a.drawerFor(v, x.ID, nil, "")
	switch x.Link {
	case "l":
		d.LinkNote = "Linked to the catalogue."
	case "u":
		d.LinkNote = "Not linked to the catalogue (typed by hand)."
	}
	a.block(w, 200, "drawer", d)
}

// emiGet refreshes the EMI hint, and the EMI field unless the bank's figure was typed.
func (a *app) emiGet(w http.ResponseWriter, r *http.Request, _ string) {
	q := r.URL.Query()
	emi, ok := emiFor(q)
	data := struct {
		Hint, EMI string
		Touched   bool
	}{Touched: q.Get("emi_touched") == "1"}
	if ok {
		data.Hint, data.EMI = emiHint(emi), plain(int64(math.Round(emi))*100)
	}
	a.block(w, 200, "emi", data)
}

// catalogueSearch is the stand-in for the catalogue usecase's Search: items of one type whose
// name contains every word of q, ordered by name.
func (a *app) catalogueSearch(w http.ResponseWriter, r *http.Request, _ string) {
	typ, q := r.URL.Query().Get("type"), strings.ToLower(r.URL.Query().Get("q"))
	if typ != "bank" && typ != "brokerage" && typ != "mf" {
		http.Error(w, "unknown catalogue type", http.StatusBadRequest)
		return
	}
	var items []models.CatalogueItem
	if words := strings.Fields(q); len(words) > 0 {
	next:
		for _, it := range a.catalogue {
			if it.Type != typ || !it.Active {
				continue
			}
			name := strings.ToLower(it.Name)
			for _, w := range words {
				if !strings.Contains(name, w) {
					continue next
				}
			}
			items = append(items, it)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		if len(items) > 8 {
			items = items[:8]
		}
	}
	a.block(w, 200, "catres", map[string]any{"Items": items, "Query": q})
}

func slugify(s string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// saveAccount mirrors the step 5 rules; on errors the drawer comes back with what was typed (X-14).
func (a *app) saveAccount(w http.ResponseWriter, r *http.Request, _ string) {
	r.ParseForm()
	v := r.PostForm
	editID := v.Get("edit")
	slug, _ := currentScope(r)
	errs := map[string]string{}

	all := a.accountsSnapshot()
	var cur fixtures.Acct
	if editID != "" {
		x, ok := a.findAcct(editID)
		if !ok {
			http.NotFound(w, r)
			return
		}
		cur = x
		v.Set("kind", x.Kind) // kind never changes after saving
	}
	name := strings.TrimSpace(v.Get("name"))
	k, kindOK := a.kinds[v.Get("kind")]
	owner := v.Get("owner")
	if _, ok := fixtures.ProfileBySlug(owner); !ok {
		errs["owner"] = "Choose an owner."
	}
	if name == "" {
		errs["name"] = "Name is required."
	}
	if !kindOK {
		errs["kind"] = "Choose a kind."
	}
	for _, x := range all {
		if errs["name"] == "" && x.ID != editID && !x.Archived && x.Owner == owner && strings.EqualFold(x.Name, name) {
			errs["name"] = "You already have an account with this name."
		}
	}
	parent := ""
	if k.RequiresParent == "brokerage" {
		parent = v.Get("parent")
		var p fixtures.Acct
		for _, x := range all {
			if x.ID == parent && x.Kind == "brokerage" && !x.Archived {
				p = x
			}
		}
		switch {
		case parent == "" || p.ID == "":
			errs["parent"] = "A fund or stock sits under a brokerage account. Choose one (add the brokerage first if it is missing)."
		case p.Owner != owner:
			errs["parent"] = "The brokerage must belong to the same owner."
		}
	}
	var loan *fixtures.LoanTerms
	if k.Class == "loan" {
		loan = &fixtures.LoanTerms{}
		var ok bool
		if loan.Principal, ok = fixtures.ParseAmount(v.Get("principal")); !ok || loan.Principal <= 0 {
			errs["principal"] = "Enter the principal."
		}
		if r, err := strconv.ParseFloat(v.Get("rate"), 64); err != nil || r <= 0 || r > 100 {
			errs["rate"] = "Enter the annual rate in percent."
		} else {
			loan.Rate = r
		}
		if n, err := strconv.Atoi(v.Get("tenure")); err != nil || n <= 0 {
			errs["tenure"] = "Enter the tenure in months."
		} else {
			loan.Tenure = n
		}
		if _, err := time.Parse("2006-01-02", v.Get("start")); err != nil {
			errs["start"] = "Enter the start date."
		} else {
			loan.Start = v.Get("start")
		}
		if emi, ok := fixtures.ParseAmount(v.Get("emi")); !ok {
			errs["emi"] = "EMI must be a number."
		} else if emi > 0 {
			loan.EMI = emi
		} else if f, ok := emiFor(v); ok {
			loan.EMI = int64(math.Round(f)) * 100 // not typed: the formula's figure
		}
	}
	if len(errs) > 0 {
		a.block(w, http.StatusUnprocessableEntity, "drawer", a.drawerFor(v, editID, errs, slug))
		return
	}

	cur.Name, cur.Owner, cur.Tag, cur.Parent, cur.Loan = name, owner, v.Get("tag"), parent, loan
	cur.Currency = "INR"
	for _, c := range currencies {
		if c == v.Get("currency") {
			cur.Currency = c
		}
	}
	a.mu.Lock()
	if editID != "" {
		for i := range a.accts {
			if a.accts[i].ID == editID {
				cur.ID, cur.Kind, cur.Link = a.accts[i].ID, a.accts[i].Kind, a.accts[i].Link
				cur.Value, cur.Prev, cur.HasPrev, cur.Archived = a.accts[i].Value, a.accts[i].Prev, a.accts[i].HasPrev, a.accts[i].Archived
				a.accts[i] = cur
			}
		}
	} else {
		cur.Kind, cur.ID = v.Get("kind"), slugify(name)
		if k.Catalogue != "" {
			cur.Link = "u"
			if v.Get("catalogue_id") != "" {
				cur.Link = "l"
			}
		}
		for n, taken := 2, true; taken; n++ { // unique id
			taken = false
			for _, x := range a.accts {
				taken = taken || x.ID == cur.ID
			}
			if taken {
				cur.ID = slugify(name) + "-" + strconv.Itoa(n)
			}
		}
		a.accts = append(a.accts, cur) // opens at 0, shown as "new" until a check-in
	}
	a.mu.Unlock()

	if r.Header.Get("HX-Request") != "" {
		w.Header().Set("HX-Redirect", "/accounts")
		return
	}
	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (a *app) archiveAccount(w http.ResponseWriter, r *http.Request, _ string) {
	id, found := r.PathValue("id"), false
	a.mu.Lock()
	for i := range a.accts {
		if a.accts[i].ID == id {
			a.accts[i].Archived, found = true, true
		}
	}
	a.mu.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

// goalsUsing names the active goals that fund an account (D-034), read from the Goals page's data.
func (a *app) goalsUsing(id string) string {
	var names []string
	for _, g := range a.goalsSnapshot() {
		if g.Alloc[id] > 0 && !g.Archived {
			names = append(names, g.Name)
		}
	}
	return strings.Join(names, ", ")
}
