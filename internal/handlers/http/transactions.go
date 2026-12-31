package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
)

type txView struct {
	shellPage
	view.TransactionsPage
	Notice string
}

// categoryColours are the preview's colours for the seeded categories; others are neutral.
var categoryColours = map[string]string{"Rent": "#e11d48", "Groceries": "#e8834d", "Utilities": "#d97706", "Dining out": "#d9577a",
	"Transport": "#7c63d0", "Health": "#0d9488", "Shopping": "#2563eb", "Family transfer": "#a4824e", "Other": "#a1a1aa"}

func colourOf(category string) string {
	if c, ok := categoryColours[category]; ok {
		return c
	}
	return "#a1a1aa"
}

// categoryIcons map the seeded categories to Lucide symbols in /static/icons.svg (D-075); others get tag.
var categoryIcons = map[string]string{"Salary": "briefcase", "Side income": "laptop", "Interest": "percent", "Dividends": "trending-up",
	"Rent received": "key-round", "Gift received": "gift", "Other income": "circle-plus", "Rent": "house", "Groceries": "shopping-basket",
	"Utilities": "zap", "Dining out": "utensils", "Transport": "bus", "Shopping": "shopping-bag", "Health": "heart-pulse",
	"Education": "graduation-cap", "Travel": "plane", "Entertainment": "clapperboard", "Insurance": "shield-check",
	"Family transfer": "hand-coins", "Other": "ellipsis"}

func iconOf(category string) string {
	if i, ok := categoryIcons[category]; ok {
		return i
	}
	return "tag"
}

// kindIcons map account kind ids to Lucide symbols (D-076); an unknown kind gets tag.
var kindIcons = map[string]string{"savings": "landmark", "current_account": "building-2", "cash_in_hand": "wallet", "prepaid_wallet": "wallet-cards", "credit_card": "credit-card",
	"brokerage": "chart-line", "mutual_fund": "chart-pie", "stock": "chart-candlestick", "fixed_deposit": "vault", "recurring_deposit": "calendar-sync",
	"ppf": "shield", "epf": "briefcase-business", "nps": "umbrella",
	"etf": "chart-column", "reit_invit": "building-2", "ssy": "piggy-bank", "scss": "piggy-bank", "post_office_td": "vault", "post_office_rd": "calendar-sync",
	"post_office_mis": "landmark", "nsc": "shield", "kvp": "sprout", "sgb": "coins", "rbi_bond": "landmark", "govt_bond": "landmark", "corporate_bond": "receipt",
	"sif": "chart-pie", "pms": "briefcase", "aif": "shapes",
	"gold": "coins", "digital_gold": "coins", "home_loan": "house", "car_loan": "car",
	"personal_loan": "user-round", "education_loan": "graduation-cap", "money_lent": "hand-coins"}

// groupIcons are the D-077 icons of the account groups, by title (Accounts page and check-in).
var groupIcons = map[string]string{"Cash & bank": "landmark", "Investments": "sprout", "Money lent": "hand-coins",
	"Credit cards": "credit-card", "Loans": "badge-indian-rupee"}

func kindIconOf(kind string) string {
	if i, ok := kindIcons[kind]; ok {
		return i
	}
	return "tag"
}

// transactionNotices are the flash lines of /transactions?saved=<key>.
var transactionNotices = map[string]string{"1": "Check-in saved.", "tx": "Transaction saved.", "txdel": "Transaction deleted."}

// transactions lists expenses and withdrawals, one block per check-in, newest first (D-049). A
// transaction sits in the first check-in of its profile dated on or after it; those after the
// latest check-in form a Pending block (D-083). The default range is the last 3 months.
func (s *Server) transactions(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	now := s.Clock.Now().UTC()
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
	pg := view.TransactionsPage{From: q.From.Format("2006-01"), To: q.To.Format("2006-01"), Category: q.Category, Account: q.Account, Withdrawals: q.Withdrawals}

	views, err := s.Checkins.List(ctx, c.Scope, "", "") // all of them: a transaction's block may be outside the range
	if err != nil {
		return err
	}
	txs, err := s.Checkins.Transactions(ctx, c.Scope)
	if err != nil {
		return err
	}
	inCheckin, pending := map[models.ID][]models.Transaction{}, map[models.ID][]models.Transaction{}
	latest := map[models.ID]checkin.View{} // by profile, for the pending block's FX rates
	for _, v := range views {
		latest[v.ProfileID] = v
	}
	for _, t := range txs { // oldest first, so the first check-in on or after the date is its period's
		i := slices.IndexFunc(views, func(v checkin.View) bool { return v.ProfileID == t.ProfileID && v.CheckedOn >= t.OccurredOn })
		if i < 0 {
			pending[t.ProfileID] = append(pending[t.ProfileID], t)
		} else {
			inCheckin[views[i].ID] = append(inCheckin[views[i].ID], t)
		}
	}
	cats, err := s.Ledger.ListCategories(ctx, "", true)
	if err != nil {
		return err
	}
	catName := map[models.ID]string{}
	for _, ct := range cats {
		catName[ct.ID] = ct.Name
	}
	profiles, err := s.Household.ListProfiles(ctx, true)
	if err != nil {
		return err
	}
	owners := profileNames(profiles)
	acctName := map[models.ID]string{}
	name := func(id models.ID) (string, error) {
		if n, ok := acctName[id]; ok {
			return n, nil
		}
		a, err := s.Ledger.GetAccount(ctx, id)
		acctName[id] = a.Name
		return a.Name, err
	}

	catSet, acctSet := map[string]bool{}, map[string]bool{}
	filtering := q.Category != "" || q.Account != "" || q.Withdrawals
	// fill adds the rows of a block that pass the filters; fx are the rates of the check-in the amounts convert with.
	fill := func(b *view.TxBlock, list []models.Transaction, fx checkin.View) error {
		for _, t := range list {
			from, err := name(t.FromAccountID)
			if err != nil {
				return err
			}
			on := dayText(t.OccurredOn)
			if t.ToAccountID == "" { // expense
				cat := catName[t.CategoryID]
				catSet[cat], acctSet[from] = true, true
				amt, err := s.baseAmount(r, fx, t.FromAccountID, t.FromAmount)
				if err != nil {
					return err
				}
				if !q.Withdrawals && (q.Category == "" || q.Category == cat) && (q.Account == "" || q.Account == from) {
					b.Rows = append(b.Rows, view.TxRow{ID: string(t.ID), Category: cat, Colour: colourOf(cat), Icon: iconOf(cat), Account: from, Note: t.Note, On: on, Paise: amt, Pending: b.Pending})
				}
				continue
			}
			to, err := name(t.ToAccountID)
			if err != nil {
				return err
			}
			acctSet[from], acctSet[to] = true, true
			if q.Withdrawals && (q.Account == "" || q.Account == from || q.Account == to) {
				b.Rows = append(b.Rows, view.TxRow{ID: string(t.ID), Category: "↩ Withdrawal", Account: from + " → " + to, Note: t.Note, On: on, Paise: t.ToAmount, Pending: b.Pending})
			}
		}
		return nil
	}
	for _, p := range profiles { // pending first: it is the newest
		if len(pending[p.ID]) == 0 {
			continue
		}
		b := view.TxBlock{Profile: owners[p.ID], Pending: true}
		if err := fill(&b, pending[p.ID], latest[p.ID]); err != nil {
			return err
		}
		if len(b.Rows) > 0 {
			pg.Blocks = append(pg.Blocks, b)
		}
	}
	for i := len(views) - 1; i >= 0; i-- { // newest first
		v := views[i]
		if v.CheckedOn < pg.From+"-01" || v.CheckedOn > pg.To+"-31" {
			continue
		}
		d, _ := time.Parse("2006-01-02", v.CheckedOn)
		b := view.TxBlock{ID: string(v.ID), Profile: owners[v.ProfileID], Date: d}
		if err := fill(&b, inCheckin[v.ID], v); err != nil {
			return err
		}
		if filtering && len(b.Rows) == 0 {
			continue // blocks with no match are hidden
		}
		if f := v.Figures; !f.Baseline {
			b.Tracked, b.Spent, b.Interest, b.Untracked = f.Tracked.Minor, f.Spending.Minor, f.LoanInterest.Minor, f.Untracked.Minor
			if base := b.Spent - b.Interest; base > 0 {
				b.UntrackedPct = int((b.Untracked*100 + base/2) / base)
			}
			if b.Spent > 0 {
				b.TrackedBar = int(min(100, max(0, b.Tracked*100/b.Spent)))
				b.InterestBar = min(100-b.TrackedBar, max(0, int(b.Interest*100/b.Spent)))
				b.UntrackedBar = 100 - b.TrackedBar - b.InterestBar
			}
		}
		pg.Blocks = append(pg.Blocks, b)
	}
	for k := range catSet {
		pg.CategoryOptions = append(pg.CategoryOptions, k)
	}
	for k := range acctSet {
		pg.AccountOptions = append(pg.AccountOptions, k)
	}
	sort.Strings(pg.CategoryOptions)
	sort.Strings(pg.AccountOptions)
	sp := s.shell(r, c, "Transactions")
	return s.render(w, http.StatusOK, "transactions.html", txView{sp, pg, transactionNotices[r.URL.Query().Get("saved")]})
}

// dayText is "2 Jan" for a YYYY-MM-DD date.
func dayText(iso string) string {
	if t, err := time.Parse("2006-01-02", iso); err == nil {
		return t.Format("2 Jan")
	}
	return ""
}

// txValues is what the drawer starts from: a saved transaction, a blank one, or the form as sent (a reload).
func (s *Server) txValues(ctx context.Context, c *reqCtx, q url.Values) (url.Values, error) {
	if q.Has("kind") {
		return q, nil
	}
	if id := q.Get("id"); id != "" {
		t, err := s.Checkins.GetTransaction(ctx, c.Scope, models.ID(id))
		if err != nil {
			return nil, err
		}
		v := url.Values{"id": {id}, "owner": {string(t.ProfileID)}, "kind": {"expense"}, "on": {t.OccurredOn}, "from": {string(t.FromAccountID)},
			"amount": {amountText(t.FromAmount)}, "note": {t.Note}}
		if t.ToAccountID != "" {
			v.Set("kind", "withdrawal")
			v.Set("to", string(t.ToAccountID))
			if t.ToAmount != t.FromAmount {
				v.Set("to_val", amountText(t.ToAmount))
			}
		} else {
			v.Set("cat", s.expenseName(ctx, t.CategoryID))
		}
		return v, nil
	}
	who := c.ScopeID
	if _, ok := s.activeProfile(c, who); !ok && len(c.Profiles) > 0 {
		who = string(c.Profiles[0].ID)
	}
	return url.Values{"owner": {who}, "kind": {"expense"}, "on": {s.Clock.Now().UTC().Format("2006-01-02")}, "next": {q.Get("next")}}, nil
}

func (s *Server) expenseName(ctx context.Context, id models.ID) string {
	cats, _ := s.Ledger.ListCategories(ctx, "expense", true)
	for _, c := range cats {
		if c.ID == id {
			return c.Name
		}
	}
	return ""
}

// txDrawer lists the owner's accounts that fit the kind (the same rules as the check-in rows).
func (s *Server) txDrawer(ctx context.Context, c *reqCtx, v url.Values, errs map[string]string) (view.TxDrawer, error) {
	d := view.TxDrawer{ID: v.Get("id"), Title: "Add transaction", Owner: v.Get("owner"), Kind: v.Get("kind"), On: v.Get("on"), From: v.Get("from"), To: v.Get("to"),
		Amount: v.Get("amount"), ToVal: v.Get("to_val"), Category: v.Get("cat"), Note: v.Get("note"), Next: v.Get("next"), Solo: c.ScopeID != "household", Errors: errs}
	if d.ID != "" {
		d.Title = "Edit transaction"
	}
	for _, p := range c.Profiles {
		d.Owners = append(d.Owners, view.Opt{ID: string(p.ID), Name: p.Name})
	}
	p, ok := s.activeProfile(c, d.Owner)
	if !ok {
		return d, nil
	}
	ci, err := s.ciData(ctx, p, false)
	if err != nil {
		return d, err
	}
	d.Cats = ci.expNames
	if d.Kind == "withdrawal" {
		d.FromOpts = ci.opts(func(a models.AccountRow) bool { return a.Class == "investment" || a.Class == "loan" })
		d.ToOpts = ci.opts(func(a models.AccountRow) bool { return a.Class == "cash" && a.Nature == "asset" })
	} else {
		d.FromOpts = ci.opts(func(a models.AccountRow) bool { return a.Class == "cash" && !isBrokerage(a) })
		if d.Category == "" && len(ci.expNames) > 0 {
			d.Category = ci.expNames[len(ci.expNames)-1]
		}
	}
	return d, nil
}

func (s *Server) txDrawerGet(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	v, err := s.txValues(r.Context(), c, r.URL.Query())
	if err != nil {
		return err
	}
	d, err := s.txDrawer(r.Context(), c, v, nil)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusOK, "txdrawer", d)
}

// afterSave is where a saved transaction returns to: the page the drawer was opened from, if that is a local path.
func afterSave(next string) string {
	unsafe := strings.ContainsFunc(next, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '\\' }) // browsers drop tabs: "/\t/x" is "//x"
	if unsafe || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/transactions?saved=tx"
	}
	if strings.Contains(next, "?") {
		return next + "&saved=tx"
	}
	return next + "?saved=tx"
}

func (s *Server) txSave(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	ctx := r.Context()
	r.ParseForm()
	v := r.PostForm
	errs := map[string]string{}
	p, ok := s.activeProfile(c, v.Get("owner"))
	if !ok {
		errs["form"] = "Pick an active owner."
	}
	t := models.Transaction{ProfileID: p.ID, OccurredOn: v.Get("on"), FromAccountID: models.ID(v.Get("from")), Note: strings.TrimSpace(v.Get("note"))}
	if _, err := time.Parse("2006-01-02", t.OccurredOn); err != nil {
		errs["on"] = "Pick a date."
	}
	if t.FromAmount, ok = parseAmount(v.Get("amount")); !ok || t.FromAmount <= 0 {
		errs["amount"] = "Enter the amount."
	}
	if len(errs) == 0 {
		ci, err := s.ciData(ctx, p, false)
		if err != nil {
			return err
		}
		if v.Get("kind") == "withdrawal" {
			t.ToAccountID, t.ToAmount = models.ID(v.Get("to")), t.FromAmount
			fa, okF := ci.account(t.FromAccountID)
			ta, okT := ci.account(t.ToAccountID)
			if okF && okT && fa.Currency != ta.Currency { // the amount received is its own field
				if t.ToAmount, ok = parseAmount(v.Get("to_val")); !ok || t.ToAmount <= 0 {
					errs["to_val"] = fmt.Sprintf("%s is in %s and %s in %s: enter the amount received.", fa.Name, fa.Currency, ta.Name, ta.Currency)
				}
			}
		} else {
			t.CategoryID = ci.expense[strings.ToLower(v.Get("cat"))]
		}
	}
	id := models.ID(v.Get("id"))
	if len(errs) == 0 {
		var err error
		if id == "" {
			_, err = s.Checkins.AddTransaction(ctx, t)
		} else {
			_, err = s.Checkins.EditTransaction(ctx, c.Scope, id, t)
		}
		switch {
		case err == nil:
			return redirect(w, r, afterSave(v.Get("next")))
		case errors.Is(err, models.ErrInvalid):
			errs["form"] = cleanMessage(err)
		default:
			return err
		}
	}
	d, err := s.txDrawer(ctx, c, v, errs)
	if err != nil {
		return err
	}
	return s.block(w, http.StatusUnprocessableEntity, "txdrawer", d)
}

func (s *Server) txDelete(w http.ResponseWriter, r *http.Request, c *reqCtx) error {
	if err := s.Checkins.DeleteTransaction(r.Context(), c.Scope, models.ID(r.PathValue("id"))); err != nil {
		return err
	}
	return redirect(w, r, "/transactions?saved=txdel")
}
