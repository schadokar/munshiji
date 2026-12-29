package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/assetmix"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/loan"
	"github.com/schadokar/munshiji/internal/usecase/record"
	"github.com/schadokar/munshiji/internal/usecase/report"
)

type acctView struct {
	shellPage
	view.AccountsPage
}

var currencies = []string{"INR", "USD", "EUR"}

func initials(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
		if b.Len() == 2 {
			break
		}
	}
	return strings.ToUpper(b.String())
}

func rowsOf(as []models.AccountRow, f func(models.AccountRow) view.AcctRow) []view.AcctRow {
	out := make([]view.AcctRow, len(as))
	for i, a := range as {
		out[i] = f(a)
	}
	return out
}

// groupKind is the kind "+ New" preselects in a group (D-124).
var groupKind = map[string]string{"Cash & bank": "savings", "Investments": "fixed_deposit",
	"Money lent": "money_lent", "Credit cards": "credit_card", "Loans": "home_loan"}

func groupOf(a models.AccountRow) string {
	switch {
	case a.ParentID != "" || a.Kind == "brokerage":
		return "Investments" // brokerages and their holdings sit under Investments (D-125)
	case a.Class == "loan":
		return "Loans"
	case a.Nature == "liability":
		return "Credit cards"
	case a.Class == "receivable":
		return "Money lent"
	case a.Class == "investment":
		return "Investments"
	}
	return "Cash & bank"
}

// sanctionedOrLimit is a loan's principal or a card's limit; 0 when unknown.
func sanctionedOrLimit(a models.AccountRow, sanctioned map[models.ID]int64) int64 {
	if a.Class == "loan" {
		return sanctioned[a.ID]
	}
	return a.CreditLimit
}

func ratioPct(n, d int64) int { return int(math.Round(float64(n) * 100 / float64(d))) }

// metric is the Gain column: asset gain vs invested, loan share repaid, card share used.
func metric(a models.AccountRow, value, basis int64) (string, bool) {
	switch {
	case a.Nature == "asset":
		sign, g := "+", value-basis
		if g < 0 {
			sign, g = "−", -g
		}
		if basis == 0 {
			return sign + models.FormatINR(g), value >= basis
		}
		return fmt.Sprintf("%s%s (%d%%)", sign, models.FormatINR(g), ratioPct(abs64(value-basis), basis)), value >= basis
	case a.Class == "loan":
		return fmt.Sprintf("%d%% repaid", ratioPct(basis-value, basis)), true
	}
	return fmt.Sprintf("%d%% used", ratioPct(value, basis)), value*2 <= basis
}

// changeHead names the month the shown changes compare with, when it is the same for every active account (D-140).
func changeHead(rows []models.AccountRow, vals report.AccountValues) string {
	month := ""
	for _, a := range rows {
		if v := vals.ByAccount[a.ID]; !a.Archived && v.HasPrev {
			switch m := v.PrevOn[:7]; {
			case month == "":
				month = m
			case month != m:
				return "Change vs last check-in"
			}
		}
	}
	if month == "" {
		return "Change"
	}
	t, _ := time.Parse("2006-01", month)
	return "Change vs " + t.Format("Jan")
}

// accountsPage is the grouped balance sheet (D-045), valued at each owner's latest check-in.
func (s *Server) accountsPage(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	if r.URL.Query().Get("tab") == "history" { // History: only the past list (D-124)
		pg := view.AccountsPage{History: true}
		var err error
		if pg.Past, err = s.pastSnapshots(ctx, c); err != nil {
			return err
		}
		return s.render(w, http.StatusOK, "accounts.html", acctView{s.shell(r, c, "Snapshot"), pg})
	}
	rows, err := s.Ledger.ListAccounts(ctx, c.Scope, true)
	if err != nil {
		return err
	}
	vals, err := s.Report.AccountValues(ctx, c.Scope)
	if err != nil {
		return err
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return err
	}
	owners := profileNames(profiles)
	solo := c.ScopeID != "household"
	owner := func(id models.ID) string { // blank in a single-profile Scope
		if solo {
			return ""
		}
		return owners[id]
	}

	loans, err := s.Loans.ListLoans(ctx, c.Scope)
	if err != nil {
		return err
	}
	sanctioned := map[models.ID]int64{}
	for _, l := range loans {
		sanctioned[l.AccountID] = l.Principal
	}
	base := s.Market.Pack().BaseCurrency

	var pg view.AccountsPage
	toRow := func(a models.AccountRow) view.AcctRow {
		v := vals.ByAccount[a.ID]
		row := view.AcctRow{ID: string(a.ID), Name: a.Name, Kind: a.KindLabel, Icon: kindIconOf(a.Kind), Owner: owner(a.ProfileID), Tag: a.TagName, Initials: initials(a.Name),
			Value: v.Value, New: !v.HasPrev, Unlinked: a.Unlinked, Child: a.ParentID != ""}
		if v.HasPrev {
			row.Delta = v.Value - v.Prev
			row.Good = (a.Nature == "asset") == (row.Delta > 0)
		}
		// the basis of the gain / % column, in base currency (D-064)
		var basis *int64
		if a.Nature == "asset" && a.Class != "investment" { // no Invested for cash, bank, brokerage balance, money lent (D-123)
			row.NoBasis = true
		} else if a.Nature == "asset" {
			basis = v.Invested
		} else if n := sanctionedOrLimit(a, sanctioned); n > 0 && v.HasValue {
			if a.Currency == base {
				basis = &n
			} else if m, err := (models.Money{Minor: n, Currency: a.Currency}).Convert(base, v.RateMicros); err == nil {
				basis = &m.Minor
			}
		}
		if basis != nil {
			row.Basis, row.HasBasis = *basis, true
			row.Metric, row.MetricGood = metric(a, v.Value, *basis)
		}
		return row
	}
	groups := map[string]*view.AcctGroup{}
	order := []string{"Cash & bank", "Investments", "Money lent", "Credit cards", "Loans"}
	for _, t := range order {
		groups[t] = &view.AcctGroup{Title: t, Icon: groupIcons[t], NewKind: groupKind[t]}
	}
	// add puts a row in its group and counts it in the subtotals; the row shown may differ (a brokerage summary, D-065).
	var brkRows []view.AcctRow // brokerages are listed before the other investments (D-125)
	add := func(a models.AccountRow, shown view.AcctRow) {
		g := groups[groupOf(a)]
		if a.Kind == "brokerage" {
			brkRows = append(brkRows, shown)
		} else {
			g.Rows = append(g.Rows, shown)
		}
		g.Total += vals.ByAccount[a.ID].Value
		if r := toRow(a); r.HasBasis {
			g.Basis, g.BasisValue, g.HasBasis = g.Basis+r.Basis, g.BasisValue+r.Value, true
		}
	}
	for _, a := range rows {
		switch {
		case a.Archived:
			pg.Archived = append(pg.Archived, toRow(a))
		case a.ParentID == "":
			shown := toRow(a)
			var kids []models.AccountRow // holdings sit under their brokerage (D-055)
			for _, ch := range rows {
				if ch.ParentID == a.ID && !ch.Archived {
					kids = append(kids, ch)
				}
			}
			if len(kids) > 0 { // collapsed summary: rolled-up figures, cash line first (D-065)
				cash := shown
				cash.Name, cash.Kind, cash.Icon, cash.Initials, cash.Child = "Unused funds", "Cash in hand", kindIconOf("cash_in_hand"), "", true // the brokerage's own balance
				sum := shown
				sum.ID, sum.Kids = "", []view.AcctRow{cash}
				sum.Holdings = strconv.Itoa(len(kids)) + map[bool]string{true: " holding", false: " holdings"}[len(kids) == 1]
				sum.Basis, sum.HasBasis, sum.NoBasis, sum.Value, sum.Delta, sum.New = 0, false, false, 0, 0, true
				var gainBasis, gainValue int64
				for _, r := range append([]view.AcctRow{shown}, rowsOf(kids, toRow)...) {
					sum.Value += r.Value
					sum.Delta += r.Delta
					sum.New = sum.New && r.New
					if r.HasBasis {
						sum.Basis, sum.HasBasis = sum.Basis+r.Basis, true
						gainBasis, gainValue = gainBasis+r.Basis, gainValue+r.Value
					}
				}
				sum.Good = sum.Delta > 0
				sum.Metric, sum.MetricGood = "", false
				if sum.HasBasis {
					sum.Metric, sum.MetricGood = metric(a, gainValue, gainBasis)
				}
				sum.Kids = append(sum.Kids, rowsOf(kids, toRow)...)
				shown = sum
			}
			add(a, shown)
			for _, ch := range kids {
				g := groups[groupOf(ch)]
				g.Total += vals.ByAccount[ch.ID].Value
				if r := toRow(ch); r.HasBasis {
					g.Basis, g.BasisValue, g.HasBasis = g.Basis+r.Basis, g.BasisValue+r.Value, true
				}
			}
		}
	}
	groups["Investments"].Rows = append(brkRows, groups["Investments"].Rows...)
	change := changeHead(rows, vals)
	assets, liabs := view.AcctSheet{Title: "Assets", Solo: solo, Change: change}, view.AcctSheet{Title: "Liabilities", Solo: solo, Change: change}
	for _, t := range order[:3] {
		if g := groups[t]; len(g.Rows) > 0 {
			assets.Groups, assets.Total = append(assets.Groups, *g), assets.Total+g.Total
		}
	}
	for _, t := range order[3:] {
		if g := groups[t]; len(g.Rows) > 0 {
			liabs.Groups, liabs.Total = append(liabs.Groups, *g), liabs.Total+g.Total
		}
	}
	assets.Liab, liabs.Liab = false, true
	for _, sh := range []*view.AcctSheet{&assets, &liabs} {
		for i, g := range sh.Groups {
			if g.HasBasis {
				kind := models.AccountRow{Account: models.Account{Nature: "asset"}}
				if sh.Liab {
					kind = models.AccountRow{Account: models.Account{Nature: "liability", Class: map[bool]string{true: "loan"}[g.Title == "Loans"]}}
				}
				sh.Groups[i].Metric, sh.Groups[i].MetricGood = metric(kind, g.BasisValue, g.Basis)
			}
		}
	}
	pg.Sheets = []view.AcctSheet{assets, liabs}
	pg.Assets, pg.Liabilities, pg.NetWorth = assets.Total, liabs.Total, assets.Total-liabs.Total
	pg.ShowArchived, pg.ArchivedCount = r.URL.Query().Get("archived") == "1", len(pg.Archived)
	var asOf []string
	for _, id := range c.Scope.IDs() {
		if d, ok := vals.AsOf[id]; ok {
			t, _ := time.Parse("2006-01-02", d)
			asOf = append(asOf, owners[id]+" "+t.Format("2 Jan"))
		}
	}
	pg.AsOf = strings.Join(asOf, " · ")
	return s.render(w, http.StatusOK, "accounts.html", acctView{s.shell(r, c, "Snapshot"), pg})
}

// ---- the drawer ----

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
	p, ok := parseAmount(v.Get("principal"))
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

func (s *Server) kindMap() (map[string]models.Kind, []models.Kind) {
	list := s.Market.Pack().Kinds // active: what "+ Account" offers
	m := map[string]models.Kind{}
	for _, k := range s.Market.AllKinds() { // archived too: existing accounts keep their kind
		m[k.ID] = k
	}
	return m, list
}

// drawerFor builds the drawer from form values. Which blocks show follows the kind (D-046, D-055).
func (s *Server) drawerFor(r *http.Request, c *reqCtx, v url.Values, editID string, errs map[string]string) (view.AccountDrawer, error) {
	ctx := r.Context()
	kinds, list := s.kindMap()
	kind := v.Get("kind")
	if _, ok := kinds[kind]; !ok {
		kind = "savings"
	}
	k := kinds[kind]
	owner := v.Get("owner")
	if _, ok := s.activeProfile(c, owner); !ok {
		owner = ""
		if _, ok := s.activeProfile(c, c.ScopeID); ok {
			owner = c.ScopeID
		} else if len(c.Profiles) > 0 {
			owner = string(c.Profiles[0].ID)
		}
	}
	d := view.AccountDrawer{Edit: editID != "", EditID: editID, Title: "Add account", NameLabel: "Name", Name: v.Get("name"),
		Kind: kind, KindLabel: k.Label, Owner: owner, Solo: c.ScopeID != "household", Currency: v.Get("currency"), Tag: v.Get("tag"), Parent: v.Get("parent"),
		KindGroups: view.KindGroups(list), Currencies: currencies, Errors: errs,
		CatalogueID: v.Get("catalogue_id"), Principal: v.Get("principal"), Rate: v.Get("rate"), Tenure: v.Get("tenure"),
		Start: v.Get("start"), AssetPrice: v.Get("asset_price"), DownPayment: v.Get("down_payment"), DownDate: v.Get("down_date"), Fee: v.Get("fee"),
		ExtraOpen: errs["asset_price"]+errs["down_payment"]+errs["down_date"]+errs["fee"] != "", EMI: v.Get("emi"), EMITouched: v.Get("emi_touched") == "1", CreditCard: kind == "credit_card", Limit: v.Get("limit"),
		Current: v.Get("current"), Invested: v.Get("invested"), ShowInvested: k.Class == "investment", Owed: k.Nature == "liability"}
	if v.Get("next") == "/loans" {
		d.Next = "/loans"
	}
	if d.Currency == "" {
		d.Currency = string(s.Market.Pack().BaseCurrency)
	}
	for _, p := range c.Profiles {
		d.Owners = append(d.Owners, view.Opt{ID: string(p.ID), Name: p.Name})
	}
	tags, err := s.Household.ListTags(ctx, false)
	if err != nil {
		return d, err
	}
	for _, t := range tags {
		d.Tags = append(d.Tags, t.Name)
	}
	if k.RequiresParent == "brokerage" && owner != "" {
		d.ShowBrokerage = true
		scope, err := models.NewScope(models.ID(owner))
		if err != nil {
			return d, err
		}
		rows, err := s.Ledger.ListAccounts(ctx, scope, false)
		if err != nil {
			return d, err
		}
		for _, a := range rows {
			if a.Kind == k.RequiresParent {
				d.Brokerages = append(d.Brokerages, view.Opt{ID: string(a.ID), Name: a.Name})
			}
		}
	}
	d.ShowName = k.Catalogue == "" || d.Edit && d.CatalogueID == "" // an old unlinked account keeps its typed name
	if k.Catalogue != "" {
		d.ShowCatalogue, d.CatType, d.Q = true, k.Catalogue, v.Get("q")
		d.CatLabel = map[string]string{"bank": "Bank", "brokerage": "Brokerage firm", "mf": "Fund", "stock": "Stock"}[k.Catalogue]
	}
	if d.LoanTerms = k.Class == "loan"; d.LoanTerms {
		if emi, ok := emiFor(v); ok {
			d.EMIHint = emiHint(emi)
			if !d.EMITouched {
				d.EMI = amountText(int64(math.Round(emi)) * 100)
			}
		}
	}
	for _, f := range []string{"asset_price", "down_payment", "fee"} {
		if k.Class == "loan" && strings.TrimSpace(v.Get(f)) != "" {
			d.ExtraCount++
		}
	}
	if d.ShowClass = assetmix.CanSet(kind); d.ShowClass {
		d.Classes, d.AssetClass, d.AutoLabel = view.AssetClasses, v.Get("asset_class"), "Auto"
		if d.Edit { // the resolved class is known once the account exists
			a, err := s.Ledger.GetAccount(ctx, models.ID(editID))
			if err != nil {
				return d, err
			}
			over, def, err := s.AssetMix.Class(ctx, a)
			if err != nil {
				return d, err
			}
			if _, typed := v["asset_class"]; !typed {
				d.AssetClass = over
			}
			d.AutoLabel = "Auto · " + view.ClassLabel(def)
		}
	}
	if d.Edit {
		d.Title = "Edit account"
		if k.Class != "loan" && len(record.Types(kind, k.Class)) > 0 {
			a, err := s.Ledger.GetAccount(ctx, models.ID(editID))
			if err != nil {
				return d, err
			}
			if d.Records, err = s.recordsFor(r, c, a, url.Values{}, nil, false); err != nil {
				return d, err
			}
		}
		if kind != "brokerage" { // a brokerage has no timeline (idle cash only)
			d.HistoryHref = "/reports?tab=timeline&account=" + editID
		}
		goals, err := s.Goals.ListGoals(ctx, c.Scope, false)
		if err != nil {
			return d, err
		}
		var names []string
		for _, g := range goals {
			for _, f := range g.Funding {
				if string(f.AccountID) == editID {
					names = append(names, g.Goal.Name)
				}
			}
		}
		d.GoalsText = strings.Join(names, ", ")
	}
	return d, nil
}

func (s *Server) drawerGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	q := r.URL.Query()
	if id := q.Get("edit"); id != "" {
		if _, err := s.Ledger.GetAccount(r.Context(), models.ID(id)); err != nil {
			return err
		}
	}
	d, err := s.drawerFor(r, c, q, q.Get("edit"), nil)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "drawer", d)
}

// editGet opens the drawer on a saved account.
func (s *Server) editGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	a, err := s.Ledger.GetAccount(ctx, models.ID(r.PathValue("id")))
	if err != nil {
		return err
	}
	v := url.Values{"name": {a.Name}, "kind": {a.Kind}, "owner": {string(a.ProfileID)}, "currency": {string(a.Currency)}, "parent": {string(a.ParentID)}, "emi_touched": {"1"}}
	if a.CatalogueItemID != "" { // search shows the linked item; the name field is the nickname, blank when same
		it, err := s.Catalogue.Item(ctx, a.CatalogueItemID)
		if err != nil {
			return err
		}
		v.Set("catalogue_id", it.ID)
		v.Set("q", it.Name)
		if a.Name == it.Name {
			v.Set("name", "")
		}
	}
	if a.TagID != "" {
		tags, err := s.Household.ListTags(ctx, true)
		if err != nil {
			return err
		}
		for _, t := range tags {
			if t.ID == a.TagID {
				v.Set("tag", t.Name)
			}
		}
	}
	if a.CreditLimit > 0 {
		v.Set("limit", amountText(a.CreditLimit))
	}
	if a.Class == "loan" {
		l, err := s.Loans.GetLoan(ctx, a.ID)
		if err != nil {
			return err
		}
		v.Set("principal", amountText(l.Principal))
		v.Set("rate", ppmText(l.CurrentRatePPM))
		v.Set("tenure", strconv.Itoa(l.TenureMonths))
		v.Set("start", l.StartOn)
		v.Set("emi", amountText(l.EMI))
		entries, err := s.Records.List(ctx, c.Scope, a.ID)
		if err != nil {
			return err
		}
		for _, e := range entries {
			v.Set(e.Type, amountText(e.Amount))
			if e.Type == "down_payment" {
				v.Set("down_date", e.OnDate)
			}
		}
	}
	if line, ok, err := s.latestLine(ctx, a); err != nil {
		return err
	} else if ok { // the owner's latest snapshot (D-134)
		v.Set("current", amountText(line.Amount))
		if line.Invested != nil {
			v.Set("invested", amountText(*line.Invested))
		}
	}
	d, err := s.drawerFor(r, c, v, string(a.ID), nil)
	if err != nil {
		return err
	}
	kinds, _ := s.kindMap()
	if kinds[a.Kind].Catalogue != "" {
		d.LinkNote = "Not linked to the catalogue (typed by hand)."
		if a.CatalogueItemID != "" {
			d.LinkNote = "Linked to the catalogue."
		}
	}
	return s.block(w, http.StatusOK, "drawer", d)
}

// latestLine is the account's line in its owner's latest snapshot; ok is false when there is none.
func (s *Server) latestLine(ctx context.Context, a models.Account) (models.CheckinBalance, bool, error) {
	ck, err := s.Checkins.LatestCheckin(ctx, a.ProfileID)
	if errors.Is(err, models.ErrNotFound) {
		return models.CheckinBalance{}, false, nil
	}
	for _, b := range ck.Balances {
		if b.AccountID == a.ID {
			return b, true, err
		}
	}
	return models.CheckinBalance{}, false, err
}

// emiGet refreshes the EMI hint, and the EMI field unless the bank's figure was typed.
func (s *Server) emiGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	q := r.URL.Query()
	emi, ok := emiFor(q)
	data := struct {
		Hint, EMI string
		Touched   bool
	}{Touched: q.Get("emi_touched") == "1"}
	if ok {
		data.Hint, data.EMI = emiHint(emi), amountText(int64(math.Round(emi))*100)
	}
	return s.block(w, http.StatusOK, "emi", data)
}

// catalogueSearch lists catalogue items of one type whose name contains every word of q (D-055).
func (s *Server) catalogueSearch(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	typ, q := r.URL.Query().Get("type"), strings.TrimSpace(r.URL.Query().Get("q"))
	var items []models.CatalogueItem
	if q != "" {
		var err error
		if items, err = s.Catalogue.Search(r.Context(), s.Market.Pack().Market, typ, q, 8); err != nil {
			return err
		}
	} else if typ != "bank" && typ != "brokerage" && typ != "mf" && typ != "stock" {
		return fmt.Errorf("unknown catalogue type %q: %w", typ, models.ErrInvalid)
	}
	return s.block(w, http.StatusOK, "catres", map[string]any{"Items": items, "Query": q, "Type": typ})
}

// catalogueAdd makes a user catalogue item and picks it in the drawer (D-136).
func (s *Server) catalogueAdd(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	it, err := s.Catalogue.CreateUserItem(r.Context(), s.Market.Pack().Market, r.FormValue("type"), r.FormValue("name"))
	if errors.Is(err, models.ErrInvalid) {
		return s.block(w, http.StatusUnprocessableEntity, "catadd", map[string]any{"Err": cleanMessage(err)})
	} else if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "catadd", map[string]any{"Item": it})
}

// fieldOf guesses which drawer field a usecase message is about, so it shows next to that field.
func fieldOf(msg string) string {
	m := strings.ToLower(msg)
	for _, f := range []string{"parent", "catalogue", "tag", "currency", "loan", "profile", "limit", "invested"} {
		if strings.Contains(m, f) {
			switch f {
			case "catalogue":
				return "catalogue_id"
			case "loan":
				return "principal"
			case "profile":
				return "owner"
			}
			return f
		}
	}
	return "name"
}

// accountSave creates or edits an account (step 5 rules); on errors the drawer comes back with what was typed (X-14).
func (s *Server) accountSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	v := r.PostForm
	editID := models.ID(v.Get("edit"))
	errs := map[string]string{}

	var cur models.Account
	if editID != "" {
		a, err := s.Ledger.GetAccount(ctx, editID)
		if err != nil {
			return err
		}
		cur = a
		v.Set("kind", a.Kind) // the kind never changes after saving (D-046)
		v.Set("owner", string(a.ProfileID))
	}
	kinds, _ := s.kindMap()
	k, kindOK := kinds[v.Get("kind")]
	name := strings.TrimSpace(v.Get("name"))
	if !kindOK {
		errs["kind"] = "Choose a kind."
	} else if name == "" && k.Catalogue == "" {
		errs["name"] = "Name is required."
	} else if v.Get("catalogue_id") == "" && (name == "" || v.Get("pick") == "1") { // the drawer never offers a typed name for these kinds
		errs["catalogue_id"] = "Pick from the list, or add it."
	}
	if _, ok := s.activeProfile(c, v.Get("owner")); !ok && editID == "" {
		errs["owner"] = "Choose an owner."
	}
	var tagID models.ID
	if t := strings.TrimSpace(v.Get("tag")); t != "" {
		tags, err := s.Household.ListTags(ctx, true)
		if err != nil {
			return err
		}
		for _, x := range tags {
			if strings.EqualFold(x.Name, t) {
				tagID = x.ID
			}
		}
		if tagID == "" {
			errs["tag"] = "Unknown tag."
		}
	}
	// Only funds, stocks and NPS carry a class; checked before anything is written (D-143).
	class := v.Get("asset_class")
	_, posted := v["asset_class"] // an absent field leaves the override alone
	if class != "" && !(kindOK && assetmix.CanSet(k.ID) && slices.ContainsFunc(view.AssetClasses, func(o view.Opt) bool { return o.ID == class })) {
		errs["asset_class"] = "Choose a class from the list."
	}
	var limit int64
	if kindOK && k.ID == "credit_card" && strings.TrimSpace(v.Get("limit")) != "" {
		var ok bool
		if limit, ok = parseAmount(v.Get("limit")); !ok || limit <= 0 {
			errs["limit"] = "Enter the credit limit, or leave it blank."
		}
	}
	// Current (and Invested for investments) go into this month's snapshot (D-134); both are required.
	var current int64
	var invested *int64
	if strings.TrimSpace(v.Get("current")) == "" {
		errs["current"] = "Enter the current value."
	} else if x, ok := parseAmount(v.Get("current")); !ok {
		errs["current"] = "Enter the current value as a number."
	} else {
		current = x
	}
	if kindOK && k.Class == "investment" {
		if strings.TrimSpace(v.Get("invested")) == "" {
			errs["invested"] = "Enter the amount invested."
		} else if x, ok := parseAmount(v.Get("invested")); !ok {
			errs["invested"] = "Enter the amount invested as a number."
		} else {
			invested = &x
		}
	}
	var terms *models.LoanTerms
	var fields record.LoanFields
	if kindOK && k.Class == "loan" {
		terms = &models.LoanTerms{}
		var ok bool
		if terms.Principal, ok = parseAmount(v.Get("principal")); !ok || terms.Principal <= 0 {
			errs["principal"] = "Enter the principal."
		}
		if ppm, ok := parseScaled(v.Get("rate"), 4); !ok || ppm <= 0 || ppm > 1_000_000 {
			errs["rate"] = "Enter the annual rate in percent."
		} else {
			terms.AnnualRatePPM = ppm
		}
		if n, err := strconv.Atoi(v.Get("tenure")); err != nil || n <= 0 {
			errs["tenure"] = "Enter the tenure in months."
		} else {
			terms.TenureMonths = n
		}
		if _, err := time.Parse("2006-01-02", v.Get("start")); err != nil {
			errs["start"] = "Enter the start date."
		} else {
			terms.StartOn = v.Get("start")
		}
		if emi, ok := parseAmount(v.Get("emi")); !ok {
			errs["emi"] = "EMI must be a number."
		} else if emi > 0 {
			terms.EMI = emi
		} else if f, ok := emiFor(v); ok {
			terms.EMI = int64(math.Round(f)) * 100 // not typed: the formula's figure
		}
		fields = loanFields(v, errs)
	}
	if len(errs) == 0 {
		var err error
		id := editID
		if editID != "" {
			err = s.Ledger.EditAccount(ctx, editID, ledger.EditAccountInput{Name: name, Kind: cur.Kind, TagID: tagID, CreditLimit: limit, CatalogueItemID: v.Get("catalogue_id")})
			if err == nil && terms != nil {
				err = s.Loans.EditTerms(ctx, editID, loan.TermsInput{Principal: terms.Principal, TenureMonths: terms.TenureMonths, StartOn: terms.StartOn, EMI: terms.EMI})
			}
		} else {
			var a models.Account
			a, err = s.Ledger.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: models.ID(v.Get("owner")), Name: name, Kind: v.Get("kind"),
				Currency: v.Get("currency"), TagID: tagID, CreditLimit: limit, ParentID: models.ID(v.Get("parent")), CatalogueItemID: v.Get("catalogue_id"), Loan: terms})
			id = a.ID
		}
		if err == nil && terms != nil {
			err = s.Records.SetLoanFields(ctx, c.Scope, id, fields)
		}
		if err == nil && class != "" {
			err = s.AssetMix.SetClass(ctx, id, class)
		} else if err == nil && posted && editID != "" && assetmix.CanSet(cur.Kind) {
			err = s.AssetMix.ClearClass(ctx, id)
		}
		if err == nil {
			write := true // an edit writes only when a value changed
			if editID != "" {
				line, has, lerr := s.latestLine(ctx, cur)
				if lerr != nil {
					return lerr
				}
				write = !has || line.Amount != current || (line.Invested == nil) != (invested == nil) || line.Invested != nil && *line.Invested != *invested
			}
			if write {
				err = s.Checkins.SetBalance(ctx, id, current, invested)
			}
		}
		if err != nil && editID == "" && id != "" {
			editID = id // created but not finished: reopen as its edit so a resubmit doesn't duplicate
		}
		switch {
		case err == nil:
			if k.Class == "loan" && v.Get("next") == "/loans" { // opened with "+ New Loan": show the new loan
				return redirect(w, r, "/loans?loan="+url.QueryEscape(string(id)))
			}
			return redirect(w, r, "/accounts")
		case errors.Is(err, models.ErrInvalid) || errors.Is(err, models.ErrConflict):
			errs[fieldOf(err.Error())] = cleanMessage(err)
		default:
			return err
		}
	}
	d, err := s.drawerFor(r, c, v, string(editID), errs)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusUnprocessableEntity, "drawer", d)
}

func (s *Server) accountArchive(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if err := s.Ledger.ArchiveAccount(r.Context(), models.ID(r.PathValue("id"))); err != nil {
		return err
	}
	return redirect(w, r, "/accounts")
}
