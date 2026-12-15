package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// ck is a check-in on the date with January's balances (nothing changes, so spending is only what the
// transactions explain).
func (c *ckEnv) ck(date string) models.Checkin {
	in := c.jan()
	in.CheckedOn = date
	return in
}

func (c *ckEnv) spend(t *testing.T, date string, rs int64) models.Transaction {
	t.Helper()
	tx, err := c.svc.AddTransaction(context.Background(), models.Transaction{ProfileID: c.sir.ID, OccurredOn: date,
		FromAccountID: c.acc["hdfc"], FromAmount: rupees(rs), CategoryID: c.cat["rent"]})
	if err != nil {
		t.Fatalf("add %s: %v", date, err)
	}
	return tx
}

func (c *ckEnv) tracked(t *testing.T, id models.ID) models.Money {
	t.Helper()
	return c.figures(t, id).Tracked
}

func (c *ckEnv) pending(t *testing.T) (out []models.Transaction) {
	t.Helper()
	all, err := c.svc.Transactions(context.Background(), mustScope(c.sir.ID))
	if err != nil {
		t.Fatal(err)
	}
	last, err := c.svc.LatestCheckin(context.Background(), c.sir.ID)
	for _, x := range all {
		if errors.Is(err, models.ErrNotFound) || x.OccurredOn > last.CheckedOn {
			out = append(out, x)
		}
	}
	return out
}

func mustScope(id models.ID) models.Scope { s, _ := models.NewScope(id); return s }

func TestTransactions_T45_01_Schema(t *testing.T) {
	c := newCkEnv(t)
	var cols []string
	rows, _ := c.db.Query(`SELECT name FROM pragma_table_info('transactions')`)
	for rows.Next() {
		var n string
		rows.Scan(&n)
		cols = append(cols, n)
	}
	rows.Close()
	for _, n := range cols {
		if n == "checkin_id" {
			t.Fatal("transactions still has checkin_id")
		}
	}
	// no profile_id, then no occurred_on
	if _, err := c.db.Exec(`INSERT INTO transactions (id, occurred_on, from_account_id, from_amount, created_at, updated_at) VALUES ('a', '2026-11-05', ?, 100, 'x', 'x')`, c.acc["hdfc"]); err == nil {
		t.Error("insert without profile_id accepted")
	}
	if _, err := c.db.Exec(`INSERT INTO transactions (id, profile_id, from_account_id, from_amount, created_at, updated_at) VALUES ('b', ?, ?, 100, 'x', 'x')`, c.sir.ID, c.acc["hdfc"]); err == nil {
		t.Error("insert without occurred_on accepted")
	}
}

func TestTransactions_T45_02_PeriodByDate(t *testing.T) {
	c := newCkEnv(t)
	nov := c.create(t, c.ck("2026-11-05"))
	c.spend(t, "2026-11-05", 1200)
	c.spend(t, "2026-11-20", 8000)
	c.spend(t, "2026-12-05", 2000)
	c.spend(t, "2026-12-06", 500)
	dec := c.create(t, c.ck("2026-12-05"))
	if got := c.tracked(t, dec.ID); got != inrMoney(rupees(10000)) {
		t.Fatalf("5 Dec tracked = %v", got)
	}
	if got := c.tracked(t, nov.ID); got.Minor != 0 { // the first check-in is the baseline: it counts none
		t.Fatalf("5 Nov tracked = %v", got)
	}
	p := c.pending(t)
	if len(p) != 1 || p[0].FromAmount != rupees(500) {
		t.Fatalf("pending = %+v", p)
	}
	// untracked = spending - tracked: nothing else moved, so spending is 0 and untracked -10,000 (a warning)
	if f := c.figures(t, dec.ID); f.Untracked.Minor != -rupees(10000) || !f.Warning {
		t.Fatalf("figures = %+v", f)
	}
}

func TestTransactions_T45_03_Baseline(t *testing.T) {
	c := newCkEnv(t)
	c.spend(t, "2026-10-20", 3000)
	nov := c.create(t, c.ck("2026-11-05"))
	dec := c.create(t, c.ck("2026-12-05"))
	all, _ := c.svc.Transactions(context.Background(), mustScope(c.sir.ID))
	if len(all) != 1 {
		t.Fatalf("listed = %d", len(all))
	}
	for _, id := range []models.ID{nov.ID, dec.ID} {
		if got := c.tracked(t, id); got.Minor != 0 {
			t.Errorf("check-in %s counts it: %v", id, got)
		}
	}
	if len(c.pending(t)) != 0 {
		t.Error("a baseline row shows as pending")
	}
}

func TestTransactions_T45_04_Regroup(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.ck("2026-11-05"))
	c.spend(t, "2026-11-20", 8000)
	c.spend(t, "2026-12-05", 2000)
	dec := c.create(t, c.ck("2026-12-05"))
	moved := c.ck("2026-12-01")
	if _, err := c.svc.Edit(context.Background(), dec.ID, moved); err != nil { // the form posts nothing: it lists only what it showed
		t.Fatal(err)
	}
	if got := c.tracked(t, dec.ID); got != inrMoney(rupees(8000)) {
		t.Fatalf("tracked after the move = %v", got)
	}
	if p := c.pending(t); len(p) != 1 || p[0].FromAmount != rupees(2000) {
		t.Fatalf("pending = %+v", p)
	}
}

func TestTransactions_T45_05_Withdrawal(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.ck("2026-11-05"))
	_, err := c.svc.AddTransaction(context.Background(), models.Transaction{ProfileID: c.sir.ID, OccurredOn: "2026-11-15",
		FromAccountID: c.acc["fd1"], FromAmount: rupees(12000), ToAccountID: c.acc["hdfc"], ToAmount: rupees(12000)})
	if err != nil {
		t.Fatal(err)
	}
	dec := c.create(t, c.ck("2026-12-05"))
	f := c.figures(t, dec.ID)
	if f.Withdrawals != inrMoney(rupees(12000)) {
		t.Fatalf("withdrawals = %v", f.Withdrawals)
	}
	// D-035: spending = income + cash opening - cash closing - contributions + interest + withdrawals
	if f.Spending != inrMoney(rupees(12000)) || f.Untracked != f.Spending {
		t.Fatalf("spending = %v, untracked = %v", f.Spending, f.Untracked)
	}
}

func TestTransactions_T45_06_DeleteCheckinKeepsThem(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.ck("2026-11-05"))
	c.spend(t, "2026-11-20", 8000)
	dec := c.create(t, c.ck("2026-12-05"))
	if err := c.svc.Delete(context.Background(), dec.ID); err != nil {
		t.Fatal(err)
	}
	if p := c.pending(t); len(p) != 1 {
		t.Fatalf("pending after the delete = %+v", p)
	}
	jan := c.create(t, c.ck("2027-01-05"))
	if got := c.tracked(t, jan.ID); got != inrMoney(rupees(8000)) {
		t.Fatalf("next check-in tracked = %v", got)
	}
}

func TestTransactions_T45_07_RulesKept(t *testing.T) {
	c := newCkEnv(t)
	add := func(tx models.Transaction) error {
		tx.ProfileID = c.sir.ID
		if tx.OccurredOn == "" {
			tx.OccurredOn = "2026-11-20"
		}
		_, err := c.svc.AddTransaction(context.Background(), tx)
		return err
	}
	bad := map[string]models.Transaction{
		"other profile's account": {FromAccountID: c.acc["sbi"], FromAmount: rupees(1000), CategoryID: c.cat["rent"]},
		"withdrawal to non-cash":  {FromAccountID: c.acc["fd1"], FromAmount: 1000, ToAccountID: c.acc["ppfas"], ToAmount: 1000},
		"expense, no category":    {FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000)},
	}
	for name, tx := range bad {
		if err := add(tx); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := add(models.Transaction{FromAccountID: c.acc["hdfc"], FromAmount: rupees(1000), CategoryID: c.cat["rent"], OccurredOn: "soon"}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("bad date: err = %v", err)
	}
}

// The check-in form edits its own period only: a row it no longer posts is deleted, one it posts keeps
// its date, and rows of other periods are untouched.
func TestTransactions_CheckinFormTouchesOnlyItsPeriod(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	c.create(t, c.ck("2026-11-05"))
	keep := c.spend(t, "2026-11-20", 8000)
	gone := c.spend(t, "2026-11-25", 1000)
	dec := c.create(t, c.ck("2026-12-05"))
	later := c.spend(t, "2026-12-20", 500)
	in := c.ck("2026-12-05")
	in.RemovedTransactions = []models.ID{gone.ID}
	in.Transactions = []models.Transaction{keep, {FromAccountID: c.acc["hdfc"], FromAmount: rupees(2000), CategoryID: c.cat["rent"]}}
	if _, err := c.svc.Edit(ctx, dec.ID, in); err != nil {
		t.Fatal(err)
	}
	all, _ := c.svc.Transactions(ctx, mustScope(c.sir.ID))
	got := map[models.ID]string{}
	for _, x := range all {
		got[x.ID] = x.OccurredOn
	}
	if got[keep.ID] != "2026-11-20" || got[gone.ID] != "" || got[later.ID] != "2026-12-20" || len(all) != 3 {
		t.Fatalf("after edit: %v", got)
	}
	if v := c.tracked(t, dec.ID); v != inrMoney(rupees(10000)) {
		t.Fatalf("tracked = %v", v)
	}
}
