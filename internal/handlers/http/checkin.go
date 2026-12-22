package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

type checkinView struct {
	shellPage
	view.CheckinForm
	ExistsID, Month string
	Picks           []view.PickRow // "Whose snapshot?" rows
}

// ---- building the form ----

// ciData is everything a form needs about one profile: its accounts, categories and last check-in.
type ciData struct {
	profile  models.Profile
	accounts []models.AccountRow
	incomeBy map[string]models.ID // lower-case income category name -> ID
	expense  map[string]models.ID
	incName  map[models.ID]string
	expNames []string // expense category names, for the select
}

func (s *Server) ciData(ctx context.Context, p models.Profile, withArchived bool) (*ciData, error) {
	scope, err := models.NewScope(p.ID)
	if err != nil {
		return nil, err
	}
	rows, err := s.Ledger.ListAccounts(ctx, scope, withArchived)
	if err != nil {
		return nil, err
	}
	d := &ciData{profile: p, accounts: rows, incomeBy: map[string]models.ID{}, expense: map[string]models.ID{}, incName: map[models.ID]string{}}
	cats, err := s.Ledger.ListCategories(ctx, "", false)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		switch c.Type {
		case "income":
			d.incomeBy[strings.ToLower(c.Name)] = c.ID
			d.incName[c.ID] = c.Name
		case "expense":
			d.expense[strings.ToLower(c.Name)] = c.ID
			d.expNames = append(d.expNames, c.Name)
		}
	}
	return d, nil
}

func (d *ciData) account(id models.ID) (models.AccountRow, bool) {
	for _, a := range d.accounts {
		if a.ID == id {
			return a, true
		}
	}
	return models.AccountRow{}, false
}

func isBrokerage(a models.AccountRow) bool { return a.Kind == "brokerage" }

// paidFrom: cash accounts and cards, never brokerages (D-040).
func (d *ciData) opts(keep func(models.AccountRow) bool) (out []view.Opt) {
	for _, a := range d.accounts {
		if keep(a) {
			out = append(out, view.Opt{ID: string(a.ID), Name: a.Name, Cur: string(a.Currency)})
		}
	}
	return
}

// lastValues is what the form starts from: balances and lines of a stored check-in, plus the
// one before it (for the "last" column).
type lastValues struct {
	balances, prevBalances map[models.ID]int64
	invested               map[models.ID]*int64 // cost basis typed last time (D-064)
	hasPrev                bool
	income                 []models.IncomeLine
	prevIncome             map[models.ID]int64
	contrib                []models.Contribution
	sip                    map[models.ID]int64 // sip amounts added to Invested on a new form (D-082)
	prevContrib            map[models.ID]int64
	fx                     map[models.Currency]int64
	wd, exp                []models.Transaction
	date, prevDate         string
}

// newFormValues prefills a new check-in from the profile's last one (D-043: accounts added
// since show as new with opening 0). Contributions come from the commitments due in the date's
// month, not from the last check-in (D-068).
func (s *Server) newFormValues(ctx context.Context, d *ciData, date string) (lastValues, error) {
	lv := lastValues{balances: map[models.ID]int64{}, invested: map[models.ID]*int64{}, prevBalances: map[models.ID]int64{}, prevContrib: map[models.ID]int64{},
		prevIncome: map[models.ID]int64{}, fx: map[models.Currency]int64{}}
	pf, err := s.Checkins.Prefill(ctx, d.profile.ID)
	if err != nil {
		return lv, err
	}
	for _, b := range pf.Balances {
		lv.balances[b.AccountID], lv.invested[b.AccountID] = b.Amount, b.Invested
		if !b.New { // an account added since the last check-in has no earlier value (D-043)
			lv.prevBalances[b.AccountID] = b.Amount
			lv.hasPrev = true
		}
	}
	for _, l := range pf.Income {
		lv.income = append(lv.income, l)
		lv.prevIncome[l.CategoryID] = l.Amount
	}
	for _, x := range pf.LastContributions {
		lv.prevContrib[x.AccountID] += x.Amount // entries of one account add up (D-084)
	}
	pending, err := s.Checkins.Pending(ctx, d.profile.ID) // dated after the last check-in: this one picks them up (D-083)
	if err != nil {
		return lv, err
	}
	for _, t := range pending {
		if t.ToAccountID == "" {
			lv.exp = append(lv.exp, t)
		} else {
			lv.wd = append(lv.wd, t)
		}
	}
	last, err := s.Checkins.LatestCheckin(ctx, d.profile.ID)
	switch {
	case err == nil:
		lv.hasPrev, lv.prevDate = true, last.CheckedOn
		for _, fx := range last.FXRates {
			lv.fx[fx.Currency] = fx.RateMicros
		}
	case errors.Is(err, models.ErrNotFound):
		lv.hasPrev = false
	default:
		return lv, err
	}
	if lv.contrib, err = s.Commitments.Due(ctx, d.profile.ID, date, lv.prevDate); err != nil {
		return lv, err
	}
	lv.sip = map[models.ID]int64{}
	for _, x := range lv.contrib {
		if inv := lv.invested[x.AccountID]; x.Sip && inv != nil { // blank stays blank
			lv.sip[x.AccountID] += x.Amount
		}
	}
	return lv, nil
}

// editFormValues takes the stored check-in's values against its predecessor's.
func (s *Server) editFormValues(ctx context.Context, v checkin.View, d *ciData) (lastValues, error) {
	lv := lastValues{balances: map[models.ID]int64{}, invested: map[models.ID]*int64{}, prevBalances: map[models.ID]int64{}, prevContrib: map[models.ID]int64{},
		prevIncome: map[models.ID]int64{}, fx: map[models.Currency]int64{}, date: v.CheckedOn}
	for _, b := range v.Balances {
		lv.balances[b.AccountID], lv.invested[b.AccountID] = b.Amount, b.Invested
	}
	lv.contrib = v.Contributions
	lv.income = v.Income
	for _, fx := range v.FXRates {
		lv.fx[fx.Currency] = fx.RateMicros
	}
	for _, t := range v.Transactions {
		if t.ToAccountID == "" {
			lv.exp = append(lv.exp, t)
		} else {
			lv.wd = append(lv.wd, t)
		}
	}
	scope, err := models.NewScope(v.ProfileID)
	if err != nil {
		return lv, err
	}
	earlier, err := s.Checkins.List(ctx, scope, "", v.CheckedOn)
	if err != nil {
		return lv, err
	}
	var prev *checkin.View
	for i := range earlier {
		if earlier[i].ID != v.ID {
			prev = &earlier[i]
		}
	}
	if prev != nil {
		lv.hasPrev, lv.prevDate = true, prev.CheckedOn
		for _, b := range prev.Balances {
			lv.prevBalances[b.AccountID] = b.Amount
		}
		for _, x := range prev.Contributions {
			lv.prevContrib[x.AccountID] += x.Amount // entries of one account add up (D-084)
		}
		for _, l := range prev.Income {
			lv.prevIncome[l.CategoryID] = l.Amount
		}
	}
	return lv, nil
}

func dateText(iso string) string {
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("2 Jan 2006")
	}
	return "—"
}

// buildForm assembles the CheckinForm for a profile from starting values. only limits the rows
// to given accounts (an edit shows the accounts the check-in already has).
func (s *Server) buildForm(ctx context.Context, d *ciData, lv lastValues, dateISO string, only map[models.ID]bool) (view.CheckinForm, error) {
	base := s.Market.Pack().BaseCurrency
	f := view.CheckinForm{Profile: d.profile.Name, Slug: string(d.profile.ID), Date: dateText(dateISO), DateISO: dateISO,
		PrefilledFrom: dateText(lv.prevDate), Categories: d.expNames}
	var rows []models.AccountRow
	for _, a := range d.accounts {
		if only == nil || only[a.ID] {
			rows = append(rows, a)
		}
	}
	row := func(a models.AccountRow) (view.CheckinRow, error) {
		tag := map[string]string{"cash": "cash", "investment": "inv", "loan": "loan", "receivable": "lent"}[a.Class]
		note := "balance"
		switch {
		case a.Nature == "liability":
			note = "outstanding"
			if a.Class == "cash" {
				tag = "card"
			}
		case a.Class == "receivable":
			note = "still owed to you"
		case isBrokerage(a):
			note = "unused funds"
		}
		_, had := lv.prevBalances[a.ID]
		r := view.CheckinRow{ID: string(a.ID), Name: a.Name, Kind: a.KindLabel, Icon: kindIconOf(a.Kind), Tag: tag, Note: note, Value: amountText(lv.balances[a.ID]),
			Prev: lv.prevBalances[a.ID], Child: a.ParentID != "", New: lv.hasPrev && !had, HasInvested: a.Class == "investment"}
		if inv := lv.invested[a.ID]; inv != nil {
			r.Invested = amountText(*inv + lv.sip[a.ID])
			if lv.sip[a.ID] != 0 { // what the "Add SIPs" switch adds or takes off
				r.SIP = amountText(lv.sip[a.ID])
			}
		}
		if a.Currency != base {
			r.Currency = string(a.Currency)
		}
		if a.Class == "loan" {
			r.Baseline = r.New
			l, err := s.Loans.GetLoan(ctx, a.ID)
			if err != nil {
				return r, err
			}
			r.EMI = l.EMI
		}
		return r, nil
	}
	group := func(title string, keep func(models.AccountRow) bool, list []models.AccountRow) (view.CheckinGroup, error) {
		g := view.CheckinGroup{Title: title, Icon: groupIcons[title]}
		for _, a := range list {
			if keep(a) {
				r, err := row(a)
				if err != nil {
					return g, err
				}
				g.Rows = append(g.Rows, r)
			}
		}
		return g, nil
	}
	// brokerages first with their holdings underneath (D-055), then the rest
	var brokerage []models.AccountRow
	inBrokerage := map[models.ID]bool{}
	for _, a := range rows {
		if isBrokerage(a) {
			brokerage = append(brokerage, a)
			for _, h := range rows {
				if h.ParentID == a.ID {
					brokerage = append(brokerage, h)
					inBrokerage[h.ID] = true
				}
			}
		}
	}
	plain := func(a models.AccountRow) bool { return !isBrokerage(a) && !inBrokerage[a.ID] }
	for _, spec := range []struct {
		title string
		keep  func(models.AccountRow) bool
		list  []models.AccountRow
		liab  bool
	}{
		{"Cash & bank", func(a models.AccountRow) bool { return a.Nature == "asset" && a.Class == "cash" && plain(a) }, rows, false},
		{"Investments", func(a models.AccountRow) bool { return a.Class == "investment" && plain(a) }, rows, false},
		{"Money lent", func(a models.AccountRow) bool { return a.Class == "receivable" }, rows, false},
		{"Credit cards", func(a models.AccountRow) bool { return a.Nature == "liability" && a.Class == "cash" }, rows, true},
		{"Loans", func(a models.AccountRow) bool { return a.Class == "loan" }, rows, true},
	} {
		g, err := group(spec.title, spec.keep, spec.list)
		if err != nil {
			return f, err
		}
		if spec.title == "Investments" { // brokerages first, then the other investments (D-125)
			b, err := group(spec.title, func(models.AccountRow) bool { return true }, brokerage)
			if err != nil {
				return f, err
			}
			g.Rows, g.HasBrokerage = append(b.Rows, g.Rows...), len(b.Rows) > 0
		}
		if len(g.Rows) == 0 {
			continue
		}
		if spec.liab {
			f.Liabilities = append(f.Liabilities, g)
		} else {
			f.Assets = append(f.Assets, g)
		}
	}

	for i, l := range lv.income {
		f.Income = append(f.Income, view.LineRow{Key: strconv.Itoa(i), Name: d.incName[l.CategoryID], Value: amountText(l.Amount), Prev: lv.prevIncome[l.CategoryID]})
	}
	for _, a := range rows {
		if a.Class != "investment" && a.Class != "loan" {
			continue
		}
		name := a.Name
		if a.Class == "loan" {
			name = "EMI · " + a.Name
		}
		ca := view.ConAccount{Name: name, Acc: string(a.ID), Prev: lv.prevContrib[a.ID]}
		for _, x := range lv.contrib {
			if x.AccountID == a.ID {
				ca.Entries = append(ca.Entries, view.ConEntry{Key: strconv.Itoa(len(ca.Entries)), Value: amountText(x.Amount), On: x.PaidOn, Sip: x.Sip})
				ca.Sum += x.Amount
			}
		}
		if len(ca.Entries) == 0 { // always one empty entry to type into
			ca.Entries = []view.ConEntry{{Key: "0", On: dateISO}}
		}
		f.Contributions = append(f.Contributions, ca)
		for _, e := range ca.Entries {
			f.HasSIP = f.HasSIP || e.Sip
		}
	}
	for i, t := range lv.exp {
		f.Expenses = append(f.Expenses, view.ExpenseRow{Key: strconv.Itoa(i), Acc: string(t.FromAccountID), Cat: s.categoryName(ctx, t.CategoryID, d), Note: t.Note, Value: amountText(t.FromAmount),
			ID: string(t.ID), On: t.OccurredOn})
	}
	for i, t := range lv.wd {
		row := view.WithdrawalRow{Key: strconv.Itoa(i), From: string(t.FromAccountID), To: string(t.ToAccountID), Note: t.Note, Value: amountText(t.FromAmount),
			ID: string(t.ID), On: t.OccurredOn}
		if t.ToAmount != t.FromAmount { // different currencies: both amounts
			row.ToVal = amountText(t.ToAmount)
		}
		f.Withdrawals = append(f.Withdrawals, row)
	}
	var shown []string
	for _, t := range slices.Concat(lv.exp, lv.wd) {
		shown = append(shown, string(t.ID))
	}
	f.Shown = strings.Join(shown, ",")
	f.PaidFrom = d.opts(func(a models.AccountRow) bool { return a.Class == "cash" && !isBrokerage(a) })
	f.WithdrawFrom = d.opts(func(a models.AccountRow) bool { return a.Class == "investment" || a.Class == "loan" })
	f.WithdrawTo = d.opts(func(a models.AccountRow) bool { return a.Class == "cash" && a.Nature == "asset" }) // redemptions can land in a brokerage

	// one rate row per foreign currency among the accounts shown
	seen := map[models.Currency]bool{}
	for _, a := range rows {
		if a.Currency != base && !seen[a.Currency] {
			seen[a.Currency] = true
			v := ""
			if micros := lv.fx[a.Currency]; micros > 0 {
				v = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%06d", micros/1_000_000, micros%1_000_000), "0"), ".")
			}
			f.FX = append(f.FX, view.FXRow{Currency: string(a.Currency), Value: v})
		}
	}
	return f, nil
}

// categoryName looks up a category's name by ID (the form's selects use names).
func (s *Server) categoryName(ctx context.Context, id models.ID, d *ciData) string {
	cats, err := s.Ledger.ListCategories(ctx, "expense", true)
	if err == nil {
		for _, c := range cats {
			if c.ID == id {
				return c.Name
			}
		}
	}
	return ""
}

// ---- the Live panel ----

// panelOf maps figures to the sticky panel (D-041, D-057). A baseline has no flows, so the panel
// shows only what was typed and the net worth.
func panelOf(in models.Checkin, f checkin.Figures) view.LivePanel {
	p := view.LivePanel{Assets: f.Assets.Minor, Liabilities: f.Liabilities.Minor, NetWorth: f.Assets.Minor - f.Liabilities.Minor}
	if f.Baseline {
		p.Since = "first check-in"
		p.Notices = append(p.Notices, "First check-in for this profile: it is the baseline. Spending is worked out from the next one.")
		for _, l := range in.Income {
			p.Income += l.Amount
		}
		p.Identity = true
		p.InvestedPct, p.PrincipalPct, p.ToCashPct, p.UntrackedPct = "–", "–", "–", "–"
		return p
	}
	p.NWChange = p.NetWorth - f.OpeningNetWorth.Minor
	if t, err := time.Parse("2006-01-02", f.PrevOn); err == nil {
		p.Since = "since " + t.Format("2 Jan")
	}
	p.Income, p.Invested, p.Principal, p.ToCash = f.Income.Minor, f.Invested.Minor, f.PrincipalRepaid.Minor, f.AddedToCash.Minor
	p.Spent, p.Tracked, p.Untracked, p.LoanInterest, p.Withdrawals = f.Spending.Minor, f.Tracked.Minor, f.Untracked.Minor, f.LoanInterest.Minor, f.Withdrawals.Minor
	p.Contributions = f.Invested.Minor + f.PrincipalRepaid.Minor + f.LoanInterest.Minor
	p.Identity = p.Income+p.Withdrawals == p.Spent+p.Invested+p.Principal+p.ToCash
	p.Warning = f.Warning
	share := func(n int64) string {
		if p.Income <= 0 {
			return "–"
		}
		return fmt.Sprintf("%d%%", (n*100+p.Income/2)/p.Income)
	}
	p.InvestedPct, p.PrincipalPct, p.ToCashPct = share(p.Invested), share(p.Principal), share(p.ToCash)
	p.UntrackedPct = "0%"
	if base := p.Spent - p.LoanInterest; base != 0 {
		p.UntrackedPct = fmt.Sprintf("%d%%", (p.Untracked*100+base/2)/base)
	}
	return p
}

// livePanel previews the check-in. Anything the usecase refuses becomes a notice, not an error page.
func (s *Server) livePanel(ctx context.Context, in models.Checkin, notices []string) view.LivePanel {
	f, err := s.Checkins.Preview(ctx, in)
	if err != nil {
		return view.LivePanel{Notices: append(notices, cleanMessage(err)), Identity: true, InvestedPct: "–", PrincipalPct: "–", ToCashPct: "–", UntrackedPct: "–"}
	}
	p := panelOf(in, f)
	p.Notices = append(p.Notices, notices...)
	return p
}

// ---- reading the posted form ----

// postedCheckin is a check-in read from the form. Fields that are not numbers are counted and
// read as 0; problems are things only the form can say (an unknown category name).
type postedCheckin struct {
	in       models.Checkin
	invalid  int
	problems []string
}

func (p *postedCheckin) notices() []string {
	out := append([]string(nil), p.problems...)
	if p.invalid > 0 {
		out = append(out, fmt.Sprintf("%d field(s) are not valid numbers and are read as 0 here.", p.invalid))
	}
	return out
}

// parseCheckin reads: acc.<id>, con.<acc>.<k>.val|on, inc.<k>.name|val, exp.<k>.acc|cat|note|val,
// wd.<k>.from|to|note|val, fx.<CUR>. "remove" names a row (e.g. exp.77, con.<acc>.<k>) to leave out.
func (s *Server) parseCheckin(r *http.Request, d *ciData) *postedCheckin {
	r.ParseForm()
	p := &postedCheckin{}
	in := &p.in
	in.ProfileID, in.CheckedOn = d.profile.ID, r.PostFormValue("date")
	if _, err := time.Parse("2006-01-02", in.CheckedOn); err != nil {
		in.CheckedOn = s.Clock.Now().UTC().Format("2006-01-02")
	}
	in.ID = models.ID(r.PostFormValue("edit"))
	skip := r.PostFormValue("remove")
	money := func(v string) int64 {
		n, ok := parseAmount(v)
		if !ok {
			p.invalid++
		}
		return n
	}
	for _, id := range sortedFormKeys(r, "acc.") {
		b := models.CheckinBalance{AccountID: models.ID(id), Amount: money(r.PostFormValue("acc." + id))}
		if v := strings.TrimSpace(r.PostFormValue("inv." + id)); v != "" { // blank = not tracked
			n := money(v)
			b.Invested = &n
		}
		in.Balances = append(in.Balances, b)
	}
	for _, e := range postedEntries(r) {
		if skip == "con."+e {
			continue
		}
		if n := money(r.PostFormValue("con." + e + ".val")); n != 0 {
			on := strings.TrimSpace(r.PostFormValue("con." + e + ".on"))
			if on == "" {
				on = in.CheckedOn
			}
			acc, _, _ := strings.Cut(e, ".")
			in.Contributions = append(in.Contributions, models.Contribution{AccountID: models.ID(acc), Amount: n, PaidOn: on})
		}
	}
	for _, cur := range sortedFormKeys(r, "fx.") {
		if n, ok := parseScaled(r.PostFormValue("fx."+cur), 6); ok && n > 0 {
			in.FXRates = append(in.FXRates, models.FXRate{Currency: models.Currency(cur), RateMicros: n})
		} else {
			p.invalid++
		}
	}
	row := func(prefix, key, field string) string {
		return strings.TrimSpace(r.PostFormValue(prefix + "." + key + "." + field))
	}
	for _, k := range rowKeys(r, "inc") {
		if skip == "inc."+k {
			continue
		}
		n := money(row("inc", k, "val"))
		name := row("inc", k, "name")
		if n == 0 && name == "" {
			continue
		}
		id, ok := d.incomeBy[strings.ToLower(name)]
		if !ok {
			p.problems = append(p.problems, fmt.Sprintf("There is no income category %q. Use one from Settings → Categories.", name))
			continue
		}
		in.Income = append(in.Income, models.IncomeLine{CategoryID: id, Amount: n})
	}
	if !transactionsEnabled { // posted tx fields are ignored; saved rows stay (D-121)
		return p
	}
	for _, k := range rowKeys(r, "exp") {
		if skip == "exp."+k {
			continue
		}
		n := money(row("exp", k, "val"))
		if n == 0 {
			continue
		}
		cat, ok := d.expense[strings.ToLower(row("exp", k, "cat"))]
		if !ok {
			p.problems = append(p.problems, fmt.Sprintf("There is no expense category %q.", row("exp", k, "cat")))
			continue
		}
		in.Transactions = append(in.Transactions, models.Transaction{ID: models.ID(row("exp", k, "id")), OccurredOn: row("exp", k, "on"),
			FromAccountID: models.ID(row("exp", k, "acc")), FromAmount: n, CategoryID: cat, Note: row("exp", k, "note")})
	}
	for _, k := range rowKeys(r, "wd") {
		if skip == "wd."+k {
			continue
		}
		n, got := money(row("wd", k, "val")), money(row("wd", k, "to_val"))
		if n == 0 {
			continue
		}
		from, to := models.ID(row("wd", k, "from")), models.ID(row("wd", k, "to"))
		fa, okF := d.account(from)
		ta, okT := d.account(to)
		if okF && okT && fa.Currency != ta.Currency { // two currencies: the amount received is its own field
			if got == 0 {
				p.problems = append(p.problems, fmt.Sprintf("%s is in %s and %s in %s: enter the amount received as well.", fa.Name, fa.Currency, ta.Name, ta.Currency))
				continue
			}
		} else {
			got = n
		}
		in.Transactions = append(in.Transactions, models.Transaction{ID: models.ID(row("wd", k, "id")), OccurredOn: row("wd", k, "on"),
			FromAccountID: from, ToAccountID: to, FromAmount: n, ToAmount: got, Note: row("wd", k, "note")})
	}
	// rows the form listed (tx_shown) and no longer posts were removed by the user
	posted := map[models.ID]bool{}
	for _, t := range in.Transactions {
		posted[t.ID] = true
	}
	for _, id := range strings.Split(r.PostFormValue("tx_shown"), ",") {
		if id != "" && !posted[models.ID(id)] {
			in.RemovedTransactions = append(in.RemovedTransactions, models.ID(id))
		}
	}
	return p
}

// postedEntries lists "<account>.<k>" for each posted contribution entry (con.<account>.<k>.val), in key order.
func postedEntries(r *http.Request) []string {
	var out []string
	for name := range r.PostForm {
		if rest, ok := strings.CutPrefix(name, "con."); ok {
			if e, ok := strings.CutSuffix(rest, ".val"); ok {
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ai, ki, _ := strings.Cut(out[i], ".")
		aj, kj, _ := strings.Cut(out[j], ".")
		return ai < aj || (ai == aj && (len(ki) < len(kj) || (len(ki) == len(kj) && ki < kj)))
	})
	return out
}

// sortedFormKeys lists the suffixes of form fields with a prefix, in a stable order.
func sortedFormKeys(r *http.Request, prefix string) []string {
	var out []string
	for name := range r.PostForm {
		if rest, ok := strings.CutPrefix(name, prefix); ok && !strings.Contains(rest, ".") {
			out = append(out, rest)
		}
	}
	sort.Strings(out)
	return out
}

// rowKeys lists the row keys of fields like exp.<k>.<field>, in key order (keys are browser timestamps or counters).
func rowKeys(r *http.Request, prefix string) []string {
	seen := map[string]bool{}
	var keys []string
	for name := range r.PostForm {
		if rest, ok := strings.CutPrefix(name, prefix+"."); ok {
			k, _, _ := strings.Cut(rest, ".")
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) < len(keys[j]) || (len(keys[i]) == len(keys[j]) && keys[i] < keys[j])
	})
	return keys
}

// ---- handlers ----

func (s *Server) activeProfile(c *reqCtx, id string) (models.Profile, bool) {
	for _, p := range c.Profiles {
		if string(p.ID) == id {
			return p, true
		}
	}
	return models.Profile{}, false
}

// existingInMonth finds the profile's check-in in the month of date, if any.
func (s *Server) existingInMonth(ctx context.Context, profile models.ID, date string) (models.ID, bool, error) {
	scope, err := models.NewScope(profile)
	if err != nil {
		return "", false, err
	}
	month := date[:7]
	views, err := s.Checkins.List(ctx, scope, month+"-01", month+"-31")
	if err != nil || len(views) == 0 {
		return "", false, err
	}
	return views[0].ID, true, nil
}

// pickRows: each profile with its last check-in date; due when none this month.
func (s *Server) pickRows(ctx context.Context, c *reqCtx) ([]view.PickRow, error) {
	ids := make([]models.ID, len(c.Profiles))
	for i, p := range c.Profiles {
		ids[i] = p.ID
	}
	sc, err := models.NewScope(ids...)
	if err != nil {
		return nil, err
	}
	views, err := s.Checkins.List(ctx, sc, "", "")
	if err != nil {
		return nil, err
	}
	last := map[models.ID]string{}
	for _, v := range views { // keep the latest date; ISO dates compare as strings
		if v.CheckedOn > last[v.ProfileID] {
			last[v.ProfileID] = v.CheckedOn
		}
	}
	month := s.Clock.Now().UTC().Format("2006-01")
	rows := make([]view.PickRow, len(c.Profiles))
	for i, p := range c.Profiles {
		r := view.PickRow{Slug: string(p.ID), Name: p.Name, Initials: strings.ToUpper(string([]rune(p.Name)[:min(2, len([]rune(p.Name)))])), Due: true}
		if d := last[p.ID]; d != "" {
			r.Last, r.Due = "last check-in "+parseDay(d).Format("2 Jan"), d[:7] != month
		} else {
			r.Last = "no check-in yet"
		}
		rows[i] = r
	}
	return rows, nil
}

// checkinNew opens the form for ?profile=<id>, or asks which profile (Household scope).
func (s *Server) checkinNew(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	sp := s.shell(r, c, "Take snapshot")
	p, ok := s.activeProfile(c, r.URL.Query().Get("profile"))
	if !ok && len(c.Profiles) == 1 { // nobody to choose
		p, ok = c.Profiles[0], true
	}
	if !ok {
		picks, err := s.pickRows(ctx, c)
		if err != nil {
			return err
		}
		return s.render(w, http.StatusOK, "checkin_new.html", checkinView{shellPage: sp, Picks: picks})
	}
	date := s.Clock.Now().UTC().Format("2006-01-02")
	if t, err := time.Parse("2006-01-02", r.URL.Query().Get("date")); err == nil {
		date = t.Format("2006-01-02")
	}
	// one check-in per profile per month
	if id, exists, err := s.existingInMonth(ctx, p.ID, date); err != nil {
		return err
	} else if exists {
		sp.For = p.Name
		t, _ := time.Parse("2006-01-02", date)
		return s.render(w, http.StatusConflict, "checkin_new.html", checkinView{shellPage: sp, ExistsID: string(id), Month: t.Format("Jan 2006")})
	}
	d, err := s.ciData(ctx, p, false)
	if err != nil {
		return err
	}
	lv, err := s.newFormValues(ctx, d, date)
	if err != nil {
		return err
	}
	f, err := s.buildForm(ctx, d, lv, date, nil)
	if err != nil {
		return err
	}
	f.Panel = s.livePanel(ctx, s.formToCheckin(f, d, date, ""), nil)
	sp.Title = "Take snapshot"
	return s.render(w, http.StatusOK, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// formToCheckin turns the values in a built form back into a check-in, for the first Live panel.
func (s *Server) formToCheckin(f view.CheckinForm, d *ciData, date string, id models.ID) models.Checkin {
	in := models.Checkin{ID: id, ProfileID: d.profile.ID, CheckedOn: date}
	for _, groups := range [][]view.CheckinGroup{f.Assets, f.Liabilities} {
		for _, g := range groups {
			for _, row := range g.Rows {
				n, _ := parseAmount(row.Value)
				in.Balances = append(in.Balances, models.CheckinBalance{AccountID: models.ID(row.ID), Amount: n})
			}
		}
	}
	for _, l := range f.Income {
		n, _ := parseAmount(l.Value)
		in.Income = append(in.Income, models.IncomeLine{CategoryID: d.incomeBy[strings.ToLower(l.Name)], Amount: n})
	}
	for _, a := range f.Contributions {
		for _, e := range a.Entries {
			if n, _ := parseAmount(e.Value); n != 0 {
				in.Contributions = append(in.Contributions, models.Contribution{AccountID: models.ID(a.Acc), Amount: n, PaidOn: e.On})
			}
		}
	}
	for _, x := range f.FX {
		if n, ok := parseScaled(x.Value, 6); ok && n > 0 {
			in.FXRates = append(in.FXRates, models.FXRate{Currency: models.Currency(x.Currency), RateMicros: n})
		}
	}
	for _, e := range f.Expenses {
		n, _ := parseAmount(e.Value)
		in.Transactions = append(in.Transactions, models.Transaction{FromAccountID: models.ID(e.Acc), FromAmount: n, CategoryID: d.expense[strings.ToLower(e.Cat)], Note: e.Note})
	}
	for _, x := range f.Withdrawals {
		n, _ := parseAmount(x.Value)
		got := n
		if r, _ := parseAmount(x.ToVal); r != 0 {
			got = r
		}
		in.Transactions = append(in.Transactions, models.Transaction{FromAccountID: models.ID(x.From), ToAccountID: models.ID(x.To), FromAmount: n, ToAmount: got, Note: x.Note})
	}
	return in
}

// checkinEdit opens a saved check-in with its saved values.
func (s *Server) checkinEdit(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	v, err := s.Checkins.Get(ctx, models.ID(r.PathValue("id")))
	if err != nil {
		return err
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return err
	}
	var p models.Profile
	for _, x := range profiles {
		if x.ID == v.ProfileID {
			p = x
		}
	}
	d, err := s.ciData(ctx, p, true)
	if err != nil {
		return err
	}
	lv, err := s.editFormValues(ctx, v, d)
	if err != nil {
		return err
	}
	only := map[models.ID]bool{}
	for _, b := range v.Balances {
		only[b.AccountID] = true
	}
	f, err := s.buildForm(ctx, d, lv, v.CheckedOn, only)
	if err != nil {
		return err
	}
	f.Edit, f.ID = true, string(v.ID)
	f.Panel = s.livePanel(ctx, s.formToCheckin(f, d, v.CheckedOn, v.ID), nil)
	sp := s.shell(r, c, "Check-in")
	return s.render(w, http.StatusOK, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// profileFor finds the profile a posted form is about; archived ones are only allowed for edits.
func (s *Server) profileFor(r *http.Request, c *reqCtx, id string) (models.Profile, error) {
	ps, err := s.Household.ListProfiles(r.Context(), true)
	if err != nil {
		return models.Profile{}, err
	}
	for _, p := range ps {
		if string(p.ID) == id {
			return p, nil
		}
	}
	return models.Profile{}, models.ErrNotFound
}

// checkinPreview returns the Live panel (and section totals) for the posted values.
func (s *Server) checkinPreview(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	r.ParseForm()
	p, err := s.profileFor(r, c, r.PostFormValue("profile"))
	if err != nil {
		return err
	}
	d, err := s.ciData(r.Context(), p, true)
	if err != nil {
		return err
	}
	post := s.parseCheckin(r, d)
	panel := s.livePanel(r.Context(), post.in, post.notices())
	return s.block(w, http.StatusOK, "preview", panel)
}

// checkinRows returns one empty row for htmx to append; k is a unique key chosen by the browser.
func (s *Server) checkinRows(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	p, err := s.profileFor(r, c, r.URL.Query().Get("profile"))
	if err != nil {
		return err
	}
	d, err := s.ciData(r.Context(), p, false)
	if err != nil {
		return err
	}
	k := r.URL.Query().Get("k")
	paidFrom := d.opts(func(a models.AccountRow) bool { return a.Class == "cash" && !isBrokerage(a) })
	switch r.PathValue("kind") {
	case "expense":
		cat := ""
		if len(d.expNames) > 0 {
			cat = d.expNames[len(d.expNames)-1]
		}
		return s.block(w, http.StatusOK, "exprow", map[string]any{"Row": view.ExpenseRow{Key: k, Cat: cat}, "From": paidFrom, "Cats": d.expNames})
	case "withdrawal":
		from := d.opts(func(a models.AccountRow) bool { return a.Class == "investment" || a.Class == "loan" })
		to := d.opts(func(a models.AccountRow) bool { return a.Class == "cash" && a.Nature == "asset" })
		return s.block(w, http.StatusOK, "wdrow", map[string]any{"Row": view.WithdrawalRow{Key: k}, "From": from, "To": to})
	case "income":
		return s.block(w, http.StatusOK, "incrow", view.LineRow{Key: k})
	case "contribution": // one more empty entry for an account, dated the check-in date
		return s.block(w, http.StatusOK, "conentry", map[string]any{"Acc": r.URL.Query().Get("acc"), "E": view.ConEntry{Key: k, On: r.URL.Query().Get("date")}, "Name": r.URL.Query().Get("name")})
	}
	return models.ErrNotFound
}

// checkinSave saves a new check-in or an edit and goes to Transactions. On a refusal the form
// comes back with what was typed and the message at the top (X-14).
func (s *Server) checkinSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	p, err := s.profileFor(r, c, r.PostFormValue("profile"))
	if err != nil {
		return err
	}
	d, err := s.ciData(ctx, p, true)
	if err != nil {
		return err
	}
	post := s.parseCheckin(r, d)
	edit := post.in.ID

	var saveErr error
	switch {
	case len(post.problems) > 0:
		saveErr = fmt.Errorf("%s: %w", post.problems[0], models.ErrInvalid)
	case post.invalid > 0:
		saveErr = fmt.Errorf("Some amounts are not valid numbers. Fix the fields marked red and save again: %w", models.ErrInvalid)
	case edit != "":
		_, saveErr = s.Checkins.Edit(ctx, edit, post.in)
	default:
		_, saveErr = s.Checkins.Create(ctx, post.in)
	}
	if saveErr == nil {
		if !transactionsEnabled {
			return redirect(w, r, "/accounts?saved=1")
		}
		return redirect(w, r, "/transactions?saved=1")
	}
	status, href := http.StatusUnprocessableEntity, ""
	switch {
	case errors.Is(saveErr, models.ErrConflict):
		status = http.StatusConflict
		if id, ok, err := s.existingInMonth(ctx, p.ID, post.in.CheckedOn); err == nil && ok && id != edit {
			t, _ := time.Parse("2006-01-02", post.in.CheckedOn)
			saveErr, href = fmt.Errorf("You already have a check-in for %s.: %w", t.Format("Jan 2006"), models.ErrConflict), "/checkins/"+string(id)
		}
	case errors.Is(saveErr, models.ErrInvalid):
	default:
		return saveErr
	}
	// back to the form, with the typed values and the message
	only := map[models.ID]bool{}
	var lv lastValues
	if edit != "" {
		old, err := s.Checkins.Get(ctx, edit)
		if err != nil {
			return err
		}
		if lv, err = s.editFormValues(ctx, old, d); err != nil {
			return err
		}
		for _, b := range old.Balances {
			only[b.AccountID] = true
		}
	} else {
		if lv, err = s.newFormValues(ctx, d, post.in.CheckedOn); err != nil {
			return err
		}
		only = nil
	}
	f, err := s.buildForm(ctx, d, lv, post.in.CheckedOn, only)
	if err != nil {
		return err
	}
	keepPosted(&f, r)
	f.Edit, f.ID = edit != "", string(edit)
	f.Panel = s.livePanel(ctx, post.in, post.notices())
	f.Error, f.ErrorHref = cleanMessage(saveErr), href
	sp := s.shell(r, c, "Check-in")
	return s.render(w, status, "checkin.html", checkinView{shellPage: sp, CheckinForm: f})
}

// keepPosted puts what the user typed back into the form, valid or not. The posted values are the truth,
// so the "Add SIPs" data goes (D-082).
func keepPosted(f *view.CheckinForm, r *http.Request) {
	f.HasSIP = false
	for _, groups := range [][]view.CheckinGroup{f.Assets, f.Liabilities} {
		for _, g := range groups {
			for i, row := range g.Rows {
				if v, ok := r.PostForm["acc."+row.ID]; ok {
					g.Rows[i].Value = v[0]
				}
				g.Rows[i].SIP = ""
				if v, ok := r.PostForm["inv."+row.ID]; ok {
					g.Rows[i].Invested = v[0]
				}
			}
		}
	}
	for i, a := range f.Contributions { // rebuilt from what was posted, so entries added in the browser stay
		var entries []view.ConEntry
		for _, e := range postedEntries(r) {
			if acc, k, _ := strings.Cut(e, "."); acc == a.Acc {
				entries = append(entries, view.ConEntry{Key: k, Value: r.PostFormValue("con." + e + ".val"), On: r.PostFormValue("con." + e + ".on")})
			}
		}
		if entries != nil {
			f.Contributions[i].Entries = entries
		}
	}
	for i, x := range f.FX {
		if v, ok := r.PostForm["fx."+x.Currency]; ok {
			f.FX[i].Value = v[0]
		}
	}
	prev := map[string]int64{}
	for _, l := range f.Income {
		prev[l.Name] = l.Prev
	}
	f.Income, f.Expenses, f.Withdrawals = nil, nil, nil
	posted := func(prefix string) (keys []string, rows map[string]map[string]string) {
		rows = map[string]map[string]string{}
		for _, k := range rowKeys(r, prefix) {
			rows[k] = map[string]string{}
			for _, field := range []string{"name", "val", "to_val", "acc", "cat", "note", "from", "to", "id", "on"} {
				if v, ok := r.PostForm[prefix+"."+k+"."+field]; ok {
					rows[k][field] = v[0]
				}
			}
			keys = append(keys, k)
		}
		return
	}
	keys, rows := posted("inc")
	for _, k := range keys {
		f.Income = append(f.Income, view.LineRow{Key: k, Name: rows[k]["name"], Value: rows[k]["val"], Prev: prev[rows[k]["name"]]})
	}
	keys, rows = posted("exp")
	for _, k := range keys {
		m := rows[k]
		f.Expenses = append(f.Expenses, view.ExpenseRow{Key: k, Acc: m["acc"], Cat: m["cat"], Note: m["note"], Value: m["val"], ID: m["id"], On: m["on"]})
	}
	keys, rows = posted("wd")
	for _, k := range keys {
		m := rows[k]
		f.Withdrawals = append(f.Withdrawals, view.WithdrawalRow{Key: k, From: m["from"], To: m["to"], Note: m["note"], Value: m["val"], ToVal: m["to_val"], ID: m["id"], On: m["on"]})
	}
}

func (s *Server) checkinDelete(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if err := s.Checkins.Delete(r.Context(), models.ID(r.PathValue("id"))); err != nil {
		return err
	}
	return redirect(w, r, "/accounts?tab=history")
}
