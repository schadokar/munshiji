package sqlite

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/checkin"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

// rupees converts whole rupees to paise (C-9: fixture amounts are multiples of 100 rupees).
func rupees(n int64) int64 { return n * 100 }

func inrMoney(minor int64) models.Money { return models.Money{Minor: minor, Currency: "INR"} }

// ckEnv is "Shubham's February": Sir's accounts plus Maya's savings.
type ckEnv struct {
	*ledgerEnv
	svc *checkin.Service
	acc map[string]models.ID
	cat map[string]models.ID
}

func newCkEnv(t *testing.T) *ckEnv {
	t.Helper()
	e := newLedgerEnv(t)
	ctx := context.Background()
	c := &ckEnv{ledgerEnv: e, acc: map[string]models.ID{}, cat: map[string]models.ID{}}
	store := NewLedgerStore(e.db)
	c.svc = checkin.New(NewCheckinStore(e.db), store, store, NewProfileStore(e.db), e.packs, e.clk)

	mk := func(name, kind string, owner models.ID, parent string, loan *models.LoanTerms) {
		in := ledger.CreateAccountInput{ProfileID: owner, Name: name, Kind: kind, Loan: loan}
		if parent != "" {
			in.ParentID = c.acc[parent]
		}
		c.acc[name] = e.add(t, in).ID
	}
	mk("hdfc", "savings", e.sir.ID, "", nil)
	mk("card", "credit_card", e.sir.ID, "", nil)
	mk("fd1", "fixed_deposit", e.sir.ID, "", nil)
	mk("zer", "brokerage", e.sir.ID, "", nil)
	mk("ppfas", "mutual_fund", e.sir.ID, "zer", nil)
	mk("loan", "home_loan", e.sir.ID, "", &models.LoanTerms{Principal: rupees(3000000), AnnualRatePPM: 85_000, TenureMonths: 180, StartOn: "2027-01-05", EMI: rupees(30000)})
	mk("lent", "money_lent", e.sir.ID, "", nil)
	mk("sbi", "savings", e.maya.ID, "", nil)
	for _, n := range []struct{ name, typ string }{{"salary", "income"}, {"rent", "expense"}, {"groceries", "expense"}, {"dining", "expense"}} {
		cat, err := e.led.CreateCategory(ctx, n.name, n.typ)
		if err != nil {
			t.Fatal(err)
		}
		c.cat[n.name] = cat.ID
	}
	return c
}

func (c *ckEnv) bal(pairs ...any) (out []models.CheckinBalance) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, models.CheckinBalance{AccountID: c.acc[pairs[i].(string)], Amount: rupees(pairs[i+1].(int64))})
	}
	return out
}

func (c *ckEnv) contrib(pairs ...any) (out []models.Contribution) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, models.Contribution{AccountID: c.acc[pairs[i].(string)], Amount: rupees(pairs[i+1].(int64)), PaidOn: "2027-01-01"})
	}
	return out
}

func (c *ckEnv) jan() models.Checkin {
	return models.Checkin{ProfileID: c.sir.ID, CheckedOn: "2027-01-31", Balances: c.bal(
		"hdfc", int64(200000), "card", int64(20000), "fd1", int64(100000), "zer", int64(0), "ppfas", int64(50000), "loan", int64(3000000), "lent", int64(0))}
}

func (c *ckEnv) feb() models.Checkin {
	return models.Checkin{
		ProfileID: c.sir.ID, CheckedOn: "2027-02-28",
		Income:        []models.IncomeLine{{CategoryID: c.cat["salary"], Amount: rupees(150000)}},
		Contributions: c.contrib("ppfas", int64(10000), "loan", int64(30000)),
		Balances: c.bal("hdfc", int64(290000), "card", int64(25000), "fd1", int64(100000), "zer", int64(0),
			"ppfas", int64(61000), "loan", int64(2995000), "lent", int64(0)),
		Transactions: []models.Transaction{
			{FromAccountID: c.acc["hdfc"], FromAmount: rupees(12000), CategoryID: c.cat["groceries"]},
			{FromAccountID: c.acc["card"], FromAmount: rupees(5000), CategoryID: c.cat["dining"]},
		},
	}
}

func (c *ckEnv) mar(withWithdrawal bool) models.Checkin {
	m := models.Checkin{
		ProfileID: c.sir.ID, CheckedOn: "2027-03-31",
		Income:        []models.IncomeLine{{CategoryID: c.cat["salary"], Amount: rupees(150000)}},
		Contributions: c.contrib("ppfas", int64(10000), "loan", int64(30000)),
		Balances: c.bal("hdfc", int64(475000), "card", int64(25000), "fd1", int64(0), "zer", int64(0),
			"ppfas", int64(61000), "loan", int64(2990000), "lent", int64(0)),
	}
	if withWithdrawal {
		m.Transactions = []models.Transaction{{FromAccountID: c.acc["fd1"], FromAmount: rupees(100000), ToAccountID: c.acc["hdfc"], ToAmount: rupees(100000)}}
	}
	return m
}

func (c *ckEnv) create(t *testing.T, in models.Checkin) models.Checkin {
	t.Helper()
	got, err := c.svc.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("create %s: %v", in.CheckedOn, err)
	}
	return got
}

func (c *ckEnv) figures(t *testing.T, id models.ID) checkin.Figures {
	t.Helper()
	v, err := c.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return v.Figures
}

func TestCheckin_T7_01_BaselineAndRoundTrip(t *testing.T) {
	c := newCkEnv(t)
	jan := c.create(t, c.jan())
	v, err := c.svc.Get(context.Background(), jan.ID)
	if err != nil || !v.Figures.Baseline || len(v.Balances) != 7 {
		t.Fatalf("view = %+v, %v", v, err)
	}
}

func TestCheckin_T7_02_OnePerProfilePerMonth(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	again := c.jan()
	again.CheckedOn = "2027-01-05"
	if _, err := c.svc.Create(context.Background(), again); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("same month: %v", err)
	}
	c.create(t, models.Checkin{ProfileID: c.maya.ID, CheckedOn: "2027-01-31", Balances: c.bal("sbi", int64(100000))})
}

func TestCheckin_T7_03_to_07_Figures(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	feb := c.create(t, c.feb())
	f := c.figures(t, feb.ID)
	if f.LoanInterest != inrMoney(rupees(25000)) || f.Spending != inrMoney(rupees(50000)) ||
		f.Tracked != inrMoney(rupees(17000)) || f.Untracked != inrMoney(rupees(8000)) {
		t.Fatalf("february = %+v", f)
	}

	mar := c.create(t, c.mar(true))
	if f := c.figures(t, mar.ID); f.Spending != inrMoney(rupees(50000)) || f.Warning {
		t.Fatalf("march with withdrawal = %+v", f)
	}
	v, err := c.svc.Preview(context.Background(), c.mar(false)) // T-7.7, without saving
	if err != nil || v.Spending != inrMoney(-rupees(50000)) || !v.Warning {
		t.Fatalf("march without withdrawal = %+v, %v", v, err)
	}
}

func TestCheckin_Preview_SavesNothing(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	f, err := c.svc.Preview(context.Background(), c.feb())
	if err != nil || f.Spending != inrMoney(rupees(50000)) {
		t.Fatalf("preview = %+v, %v", f, err)
	}
	if n := countRows(t, c.db, "checkins"); n != 1 {
		t.Fatalf("checkins = %d", n)
	}
}

func TestCheckin_T7_13_MissedMonth(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	m := c.mar(true)
	m.Transactions = nil
	mar := c.create(t, m) // no February in between
	if f := c.figures(t, mar.ID); f.Baseline {
		t.Fatal("March should compare against January")
	}
}

func TestCheckin_T7_15_ExpenseTransactions(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	try := func(tx models.Transaction) error {
		in := c.feb()
		in.Transactions = []models.Transaction{tx}
		_, err := c.svc.Preview(context.Background(), in)
		return err
	}
	ok := models.Transaction{FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000), CategoryID: c.cat["rent"]}
	if err := try(ok); err != nil {
		t.Fatalf("valid expense: %v", err)
	}
	bad := map[string]models.Transaction{
		"income category":   {FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000), CategoryID: c.cat["salary"]},
		"no category":       {FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000)},
		"other's account":   {FromAccountID: c.acc["sbi"], FromAmount: rupees(1000), CategoryID: c.cat["rent"]},
		"zero amount":       {FromAccountID: c.acc["hdfc"], FromAmount: 0, CategoryID: c.cat["rent"]},
		"unknown category":  {FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000), CategoryID: "nope"},
		"nothing at all":    {},
		"stray to-amount":   {FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000), ToAmount: 5, CategoryID: c.cat["rent"]},
		"income into hdfc":  {ToAccountID: c.acc["hdfc"], ToAmount: rupees(1000)}, // T-7.17
		"income with a cat": {ToAccountID: c.acc["hdfc"], ToAmount: rupees(1000), CategoryID: c.cat["salary"]},
	}
	for name, tx := range bad {
		if err := try(tx); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestCheckin_T7_16_Withdrawals(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	try := func(tx models.Transaction) error {
		in := c.feb()
		in.Transactions = []models.Transaction{tx}
		_, err := c.svc.Preview(context.Background(), in)
		return err
	}
	h, fd, loan := c.acc["hdfc"], c.acc["fd1"], c.acc["loan"]
	if err := try(models.Transaction{FromAccountID: fd, FromAmount: 1000, ToAccountID: h, ToAmount: 1000}); err != nil {
		t.Fatalf("investment to cash: %v", err)
	}
	if err := try(models.Transaction{FromAccountID: loan, FromAmount: 1000, ToAccountID: h, ToAmount: 1000}); err != nil {
		t.Fatalf("loan to cash: %v", err)
	}
	bad := map[string]models.Transaction{
		"cash to cash":      {FromAccountID: c.acc["card"], FromAmount: 1000, ToAccountID: h, ToAmount: 1000},
		"investment to inv": {FromAccountID: fd, FromAmount: 1000, ToAccountID: c.acc["ppfas"], ToAmount: 1000},
		"with a category":   {FromAccountID: fd, FromAmount: 1000, ToAccountID: h, ToAmount: 1000, CategoryID: c.cat["rent"]},
		"other's cash":      {FromAccountID: fd, FromAmount: 1000, ToAccountID: c.acc["sbi"], ToAmount: 1000},
		"missing amount":    {FromAccountID: fd, FromAmount: 1000, ToAccountID: h},
	}
	for name, tx := range bad {
		if err := try(tx); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestCheckin_T7_18_Contributions(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	try := func(cs []models.Contribution) error {
		in := c.feb()
		in.Contributions = cs
		_, err := c.svc.Preview(context.Background(), in)
		return err
	}
	if err := try(c.contrib("hdfc", int64(1000))); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("to cash: %v", err)
	}
	if err := try(c.contrib("lent", int64(1000))); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("to receivable: %v", err)
	}
	if err := try(c.contrib("fd1", int64(1000), "loan", int64(1000))); err != nil {
		t.Fatalf("to investment and loan: %v", err)
	}
	if err := try(c.contrib("fd1", int64(1000), "fd1", int64(1000))); err != nil { // several entries per account (D-084)
		t.Fatalf("two entries: %v", err)
	}
}

func TestCheckin_Validation(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	with := func(edit func(*models.Checkin)) error {
		in := c.feb()
		edit(&in)
		_, err := c.svc.Preview(ctx, in)
		return err
	}
	cases := map[string]func(*models.Checkin){
		"bad date":                   func(in *models.Checkin) { in.CheckedOn = "28-02-2027" },
		"other's balance":            func(in *models.Checkin) { in.Balances = append(in.Balances, c.bal("sbi", int64(1))...) },
		"duplicate balance":          func(in *models.Checkin) { in.Balances = append(in.Balances, c.bal("hdfc", int64(1))...) },
		"expense category as income": func(in *models.Checkin) { in.Income[0].CategoryID = c.cat["rent"] },
		"negative income":            func(in *models.Checkin) { in.Income[0].Amount = -1 },
		"bad rate":                   func(in *models.Checkin) { in.FXRates = []models.FXRate{{Currency: "USD", RateMicros: 0}} },
		"unknown profile":            func(in *models.Checkin) { in.ProfileID = "nope" },
	}
	for name, edit := range cases {
		if err := with(edit); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// archived account
	c.led.ArchiveAccount(ctx, c.acc["lent"])
	if err := with(func(*models.Checkin) {}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("archived account: %v", err)
	}
}

func TestCheckin_T7_19_Prefill(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	jan := c.jan()
	jan.Income = []models.IncomeLine{{CategoryID: c.cat["salary"], Amount: rupees(150000)}}
	jan.Contributions = c.contrib("ppfas", int64(10000))
	c.create(t, jan)
	newAcct := c.add(t, ledger.CreateAccountInput{ProfileID: c.sir.ID, Name: "Wallet", Kind: "cash_in_hand"})

	p, err := c.svc.Prefill(ctx, c.sir.ID)
	if err != nil {
		t.Fatal(err)
	}
	by := map[models.ID]checkin.PrefillLine{}
	for _, l := range p.Balances {
		by[l.AccountID] = l
	}
	if l := by[c.acc["hdfc"]]; l.Amount != rupees(200000) || l.New {
		t.Errorf("hdfc = %+v", l)
	}
	if l := by[newAcct.ID]; l.Amount != 0 || !l.New {
		t.Errorf("new account = %+v", l)
	}
	if len(p.Income) != 1 || len(p.LastContributions) != 1 {
		t.Errorf("income=%v contributions=%v", p.Income, p.LastContributions)
	}
	if len(by) != 8 {
		t.Errorf("lines = %d, want Sir's 7 + the wallet", len(by))
	}
	// a profile with no check-in yet: every active account, nothing marked new
	p, _ = c.svc.Prefill(ctx, c.maya.ID)
	if len(p.Balances) != 1 || p.Balances[0].New {
		t.Errorf("first check-in prefill = %+v", p)
	}
}

func TestCheckin_T7_21_Delete(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	feb := c.create(t, c.feb())
	mar := c.create(t, c.mar(true))
	if err := c.svc.Delete(ctx, feb.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"checkin_balances", "checkin_income", "checkin_contributions"} {
		var n int
		c.db.QueryRow(`SELECT count(*) FROM `+table+` WHERE checkin_id = ?`, feb.ID).Scan(&n)
		if n != 0 {
			t.Errorf("%s still has %d rows", table, n)
		}
	}
	// March now spans Jan -> Mar: it is not a baseline and its figures changed
	f := c.figures(t, mar.ID)
	if f.Baseline || f.Spending == inrMoney(rupees(50000)) {
		t.Fatalf("march after deleting February = %+v", f)
	}
	if err := c.svc.Delete(ctx, feb.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

func TestCheckin_T7_22_Edit(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	feb := c.create(t, c.feb())
	mar := c.create(t, c.mar(true))
	marBefore := c.figures(t, mar.ID)

	edited := c.feb()
	edited.Balances = c.bal("hdfc", int64(300000), "card", int64(25000), "fd1", int64(100000), "zer", int64(0),
		"ppfas", int64(61000), "loan", int64(2995000), "lent", int64(0)) // HDFC +10,000
	edited.CheckedOn = "2027-02-27" // date moves inside the month
	if _, err := c.svc.Edit(ctx, feb.ID, edited); err != nil {
		t.Fatal(err)
	}
	if f := c.figures(t, feb.ID); f.Spending != inrMoney(rupees(40000)) {
		t.Fatalf("february spending = %v", f.Spending)
	}
	if f := c.figures(t, mar.ID); f.Spending == marBefore.Spending {
		t.Fatalf("march figures did not change: %v", f.Spending)
	}
	var n int
	c.db.QueryRow(`SELECT count(*) FROM transactions WHERE profile_id = ? AND occurred_on = '2027-02-27'`, c.sir.ID).Scan(&n)
	if n != 2 { // the two old rows were dropped, the two posted ones dated the new check-in date
		t.Fatalf("transactions after edit = %d", n)
	}
	// moving it into January's month collides
	edited.CheckedOn = "2027-01-15"
	if _, err := c.svc.Edit(ctx, feb.ID, edited); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("collision: %v", err)
	}
	if f := c.figures(t, feb.ID); f.Baseline {
		t.Fatal("a failed edit changed the stored check-in")
	}
	// the owner cannot change
	edited.CheckedOn = "2027-02-27"
	edited.ProfileID = c.maya.ID
	if _, err := c.svc.Edit(ctx, feb.ID, edited); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("profile change: %v", err)
	}
}

func TestCheckin_List(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	c.create(t, c.feb())
	c.create(t, c.mar(true))
	c.create(t, models.Checkin{ProfileID: c.maya.ID, CheckedOn: "2027-02-10", Balances: c.bal("sbi", int64(100000))})

	sir, _ := c.hh.Profile(ctx, c.sir.ID)
	views, err := c.svc.List(ctx, sir, "", "")
	if err != nil || len(views) != 3 || !views[0].Figures.Baseline || views[1].Figures.Spending != inrMoney(rupees(50000)) {
		t.Fatalf("list = %+v, %v", views, err)
	}
	all, _ := c.hh.Household(ctx)
	views, _ = c.svc.List(ctx, all, "2027-02-01", "2027-02-28")
	if len(views) != 2 { // Sir's February and Maya's check-in
		t.Fatalf("household february = %d", len(views))
	}
}

func TestCheckin_T7_14_ForeignAccountViaService(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	us := c.add(t, ledger.CreateAccountInput{ProfileID: c.maya.ID, Name: "US Brokerage", Kind: "brokerage", Currency: "USD"})
	rate := []models.FXRate{{Currency: "USD", RateMicros: 84_000_000}}
	sbi := models.CheckinBalance{AccountID: c.acc["sbi"], Amount: rupees(100000)}
	c.create(t, models.Checkin{ProfileID: c.maya.ID, CheckedOn: "2027-01-31", FXRates: rate,
		Balances: []models.CheckinBalance{sbi, {AccountID: us.ID, Amount: rupees(1000)}}})
	f, err := c.svc.Create(ctx, models.Checkin{ProfileID: c.maya.ID, CheckedOn: "2027-02-28", FXRates: rate,
		Balances: []models.CheckinBalance{sbi, {AccountID: us.ID, Amount: rupees(1500)}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := c.figures(t, f.ID).AddedToCash; got != inrMoney(rupees(42000)) {
		t.Fatalf("added to cash = %v", got)
	}
}

func TestCheckin_MissingBalanceRejected(t *testing.T) {
	c := newCkEnv(t)
	in := c.jan()
	var kept []models.CheckinBalance
	for _, b := range in.Balances {
		if b.AccountID != c.acc["hdfc"] {
			kept = append(kept, b)
		}
	}
	in.Balances = kept
	_, err := c.svc.Create(context.Background(), in)
	if !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "hdfc") {
		t.Fatalf("omitted HDFC: %v", err)
	}
	if _, err := c.svc.Preview(context.Background(), in); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("preview omitted HDFC: %v", err)
	}
}

// Required balances follow the check-in's date: an account archived later is still required on an
// old check-in, one archived before it is not, and one created after it is not.
func TestCheckin_RequiredAccountsFollowTheDate(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	jan := c.create(t, c.jan())

	c.clk.Advance(550 * 24 * time.Hour) // the fake clock starts in 2026; this puts "now" in mid-2027
	c.led.ArchiveAccount(ctx, c.acc["lent"])
	wallet := c.add(t, ledger.CreateAccountInput{ProfileID: c.sir.ID, Name: "Wallet", Kind: "cash_in_hand"})

	// editing January: lent (archived after) is still required and accepted; the wallet (created after) is not
	if _, err := c.svc.Edit(ctx, jan.ID, c.jan()); err != nil {
		t.Fatalf("edit January with lent: %v", err)
	}
	noLent := c.jan()
	var kept []models.CheckinBalance
	for _, b := range noLent.Balances {
		if b.AccountID != c.acc["lent"] {
			kept = append(kept, b)
		}
	}
	noLent.Balances = kept
	if _, err := c.svc.Edit(ctx, jan.ID, noLent); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("edit January without lent: %v", err)
	}

	// a new check-in after the archival: lent is not required and not accepted; the wallet is required
	late := noLent
	late.CheckedOn = "2028-12-31"
	if _, err := c.svc.Preview(ctx, late); !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "Wallet") {
		t.Fatalf("late check-in without wallet: %v", err)
	}
	late.Balances = append(late.Balances, models.CheckinBalance{AccountID: wallet.ID, Amount: 100})
	if _, err := c.svc.Preview(ctx, late); err != nil {
		t.Fatalf("late check-in: %v", err)
	}
	late.Balances = append(late.Balances, models.CheckinBalance{AccountID: c.acc["lent"], Amount: 0})
	if _, err := c.svc.Preview(ctx, late); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("late check-in with archived lent: %v", err)
	}
}

func TestCheckin_ExpenseSourceMustBeCash(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	try := func(from string) error {
		in := c.feb()
		in.Transactions = []models.Transaction{{FromAccountID: c.acc[from], FromAmount: rupees(1000), CategoryID: c.cat["rent"]}}
		_, err := c.svc.Preview(context.Background(), in)
		return err
	}
	for _, ok := range []string{"hdfc", "card", "zer"} {
		if err := try(ok); err != nil {
			t.Errorf("expense from %s: %v", ok, err)
		}
	}
	for _, bad := range []string{"fd1", "ppfas", "loan", "lent"} {
		if err := try(bad); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("expense from %s: %v", bad, err)
		}
	}
}

// Step 22 (D-064): invested per check-in balance and card limit.

func p64(n int64) *int64 { return &n }

func TestCheckin_T22_01_02_InvestedRoundTripAndPrefill(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	jan := c.jan()
	for i, b := range jan.Balances {
		if b.AccountID == c.acc["ppfas"] {
			jan.Balances[i].Invested = p64(rupees(40000))
		}
		if b.AccountID == c.acc["fd1"] {
			jan.Balances[i].Invested = p64(0) // zero is a value, not "blank"
		}
	}
	saved := c.create(t, jan)
	v, _ := c.svc.Get(ctx, saved.ID)
	got := map[models.ID]*int64{}
	for _, b := range v.Balances {
		got[b.AccountID] = b.Invested
	}
	if p := got[c.acc["ppfas"]]; p == nil || *p != rupees(40000) {
		t.Errorf("ppfas invested = %v", p)
	}
	if p := got[c.acc["fd1"]]; p == nil || *p != 0 {
		t.Errorf("fd1 invested = %v, want 0", p)
	}
	if got[c.acc["hdfc"]] != nil {
		t.Error("blank invested is not NULL")
	}
	pf, _ := c.svc.Prefill(ctx, c.sir.ID)
	for _, l := range pf.Balances {
		if l.AccountID == c.acc["ppfas"] && (l.Invested == nil || *l.Invested != rupees(40000)) {
			t.Errorf("prefill invested = %v", l.Invested)
		}
	}
	// only assets, never negative
	for name, id := range map[string]models.ID{"card": c.acc["card"], "loan": c.acc["loan"]} {
		bad := c.feb()
		for i, b := range bad.Balances {
			if b.AccountID == id {
				bad.Balances[i].Invested = p64(1)
			}
		}
		if _, err := c.svc.Create(ctx, bad); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("invested on %s: %v", name, err)
		}
	}
	neg := c.feb()
	neg.Balances[0].Invested = p64(-1)
	if _, err := c.svc.Create(ctx, neg); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("negative invested: %v", err)
	}
}

func TestAccount_T22_05_CreditLimit(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	card := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Card", Kind: "credit_card", CreditLimit: rupees(500000)})
	if got, _ := e.led.GetAccount(ctx, card.ID); got.CreditLimit != rupees(500000) {
		t.Errorf("limit = %d", got.CreditLimit)
	}
	if err := e.led.EditAccount(ctx, card.ID, ledger.EditAccountInput{Name: "Card", CreditLimit: rupees(600000)}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.led.GetAccount(ctx, card.ID); got.CreditLimit != rupees(600000) {
		t.Errorf("limit after edit = %d", got.CreditLimit)
	}
	sav := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Sav", Kind: "savings"})
	if err := e.led.EditAccount(ctx, sav.ID, ledger.EditAccountInput{Name: "Sav", CreditLimit: 100}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("limit on a savings account: %v", err)
	}
	if _, err := e.led.CreateAccount(ctx, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Neg", Kind: "credit_card", CreditLimit: -1}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("negative limit: %v", err)
	}
}

// at moves the fake clock to a date.
func (c *ckEnv) at(date string) {
	d, _ := time.Parse("2006-01-02", date)
	c.clk.Advance(d.Sub(c.clk.Now()))
}

func (c *ckEnv) balanceOf(ck models.Checkin, name string) models.CheckinBalance {
	for _, b := range ck.Balances {
		if b.AccountID == c.acc[name] {
			return b
		}
	}
	return models.CheckinBalance{}
}

// T-85.1: no snapshot this month, so one is created from the latest values.
func TestCheckin_T85_01_SetBalanceCreates(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	jan := c.jan()
	for i, b := range jan.Balances {
		if b.AccountID == c.acc["ppfas"] {
			jan.Balances[i].Invested = p64(rupees(40000))
		}
	}
	saved := c.create(t, jan)
	c.at("2027-02-26")
	if err := c.svc.SetBalance(ctx, c.acc["hdfc"], rupees(220000), nil); err != nil {
		t.Fatal(err)
	}
	got, _ := c.svc.LatestCheckin(ctx, c.sir.ID)
	if got.ID == saved.ID || got.CheckedOn != "2027-02-26" || len(got.Income) != 0 || len(got.Contributions) != 0 {
		t.Fatalf("new snapshot = %+v", got)
	}
	if b := c.balanceOf(got, "hdfc"); b.Amount != rupees(220000) {
		t.Errorf("hdfc = %v", b.Amount)
	}
	if b := c.balanceOf(got, "ppfas"); b.Amount != rupees(50000) || b.Invested == nil || *b.Invested != rupees(40000) {
		t.Errorf("ppfas not copied: %+v", b)
	}
	if old, _ := c.svc.Get(ctx, saved.ID); c.balanceOf(old.Checkin, "hdfc").Amount != rupees(200000) {
		t.Error("January changed")
	}
}

// T-85.2: a snapshot exists this month, so only the line changes.
func TestCheckin_T85_02_SetBalanceEdits(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	feb := c.feb()
	feb.CheckedOn = "2027-02-05"
	saved := c.create(t, feb)
	c.at("2027-02-26")
	if err := c.svc.SetBalance(ctx, c.acc["ppfas"], rupees(90000), p64(rupees(70000))); err != nil {
		t.Fatal(err)
	}
	got, _ := c.svc.LatestCheckin(ctx, c.sir.ID)
	if got.ID != saved.ID || got.CheckedOn != "2027-02-26" {
		t.Fatalf("snapshot = %s %s", got.ID, got.CheckedOn)
	}
	if b := c.balanceOf(got, "ppfas"); b.Amount != rupees(90000) || b.Invested == nil || *b.Invested != rupees(70000) {
		t.Errorf("ppfas = %+v", b)
	}
	if c.balanceOf(got, "hdfc").Amount != rupees(290000) {
		t.Error("hdfc changed")
	}
	if len(got.Income) != 1 || len(got.Contributions) != 2 || len(got.Transactions) != 2 {
		t.Errorf("income %d contributions %d transactions %d kept", len(got.Income), len(got.Contributions), len(got.Transactions))
	}
}

// T-85.3: invested only on an investment; a loan's current is its balance; no earlier snapshot.
func TestCheckin_T85_03_SetBalanceRules(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.at("2027-02-26")
	if err := c.svc.SetBalance(ctx, c.acc["hdfc"], rupees(1000), p64(rupees(1000))); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("invested on savings: %v", err)
	}
	if _, err := c.svc.LatestCheckin(ctx, c.sir.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("a failed save left a snapshot: %v", err)
	}
	if err := c.svc.SetBalance(ctx, c.acc["loan"], rupees(3000000), nil); err != nil {
		t.Fatal(err)
	}
	got, _ := c.svc.LatestCheckin(ctx, c.sir.ID)
	if c.balanceOf(got, "loan").Amount != rupees(3000000) || c.balanceOf(got, "hdfc").Amount != 0 || len(got.Balances) != 7 {
		t.Errorf("balances = %+v", got.Balances)
	}
}
