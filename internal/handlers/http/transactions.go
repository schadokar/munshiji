package handlers

import (
	"net/http"
	"sort"
	"time"

	"github.com/schadokar/munshiji/internal/handlers/http/view"
	"github.com/schadokar/munshiji/internal/models"
)

type txView struct {
	shellPage
	view.TransactionsPage
	Saved bool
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
var kindIcons = map[string]string{"savings": "landmark", "current_account": "building-2", "cash_in_hand": "wallet", "credit_card": "credit-card",
	"brokerage": "chart-line", "mutual_fund": "chart-pie", "stock": "chart-candlestick", "fixed_deposit": "vault", "recurring_deposit": "calendar-sync",
	"ppf": "shield", "epf": "briefcase-business", "nps": "umbrella", "gold": "coins", "home_loan": "house", "car_loan": "car",
	"personal_loan": "user-round", "education_loan": "graduation-cap", "money_lent": "hand-coins"}

// groupIcons are the D-077 icons of the account groups, by title (Accounts page and check-in).
var groupIcons = map[string]string{"Cash & bank": "landmark", "Brokerages": "chart-line", "Investments": "sprout", "Money lent": "hand-coins",
	"Credit cards": "credit-card", "Loans": "badge-indian-rupee"}

func kindIconOf(kind string) string {
	if i, ok := kindIcons[kind]; ok {
		return i
	}
	return "tag"
}

// transactions is the read-only list of expenses and withdrawals, one block per check-in, newest
// first (D-049). The default range is the last 3 months.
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

	views, err := s.Checkins.List(ctx, c.Scope, q.From.Format("2006-01")+"-01", q.To.Format("2006-01")+"-31")
	if err != nil {
		return err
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
	for i := len(views) - 1; i >= 0; i-- { // newest first
		v := views[i]
		d, _ := time.Parse("2006-01-02", v.CheckedOn)
		b := view.TxBlock{ID: string(v.ID), Profile: owners[v.ProfileID], Date: d}
		for _, t := range v.Transactions {
			from, err := name(t.FromAccountID)
			if err != nil {
				return err
			}
			if t.ToAccountID == "" { // expense
				cat := catName[t.CategoryID]
				catSet[cat], acctSet[from] = true, true
				amt, err := s.baseAmount(r, v, t.FromAccountID, t.FromAmount)
				if err != nil {
					return err
				}
				b.Tracked += amt
				if !q.Withdrawals && (q.Category == "" || q.Category == cat) && (q.Account == "" || q.Account == from) {
					b.Rows = append(b.Rows, view.TxRow{Category: cat, Colour: colourOf(cat), Icon: iconOf(cat), Account: from, Note: t.Note, Paise: amt})
				}
				continue
			}
			to, err := name(t.ToAccountID)
			if err != nil {
				return err
			}
			acctSet[from], acctSet[to] = true, true
			if q.Withdrawals && (q.Account == "" || q.Account == from || q.Account == to) {
				b.Rows = append(b.Rows, view.TxRow{Category: "↩ Withdrawal", Account: from + " → " + to, Note: t.Note, Paise: t.ToAmount})
			}
		}
		if filtering && len(b.Rows) == 0 {
			continue // blocks with no match are hidden
		}
		if f := v.Figures; !f.Baseline {
			b.Spent, b.Interest, b.Untracked = f.Spending.Minor, f.LoanInterest.Minor, f.Untracked.Minor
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
	return s.render(w, http.StatusOK, "transactions.html", txView{sp, pg, r.URL.Query().Get("saved") == "1"})
}
