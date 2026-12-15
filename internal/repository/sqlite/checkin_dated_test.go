package sqlite

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// febWith is the standard February with its contributions replaced.
func (c *ckEnv) febWith(cs ...models.Contribution) models.Checkin {
	in := c.feb()
	in.Contributions = cs
	return in
}

func (c *ckEnv) entry(acc string, rs int64, paidOn string) models.Contribution {
	return models.Contribution{AccountID: c.acc[acc], Amount: rupees(rs), PaidOn: paidOn}
}

// T-46.1: two entries for one account save and come back; a zero amount or a missing date is refused by the schema.
func TestCheckin_T46_01_Schema(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	feb := c.create(t, c.febWith(c.entry("ppfas", 5000, "2027-02-10"), c.entry("ppfas", 20000, "2027-02-22")))
	v, err := c.svc.Get(context.Background(), feb.ID)
	if err != nil || len(v.Contributions) != 2 || v.Contributions[0].PaidOn != "2027-02-10" || v.Contributions[1].PaidOn != "2027-02-22" {
		t.Fatalf("stored = %+v, %v", v.Contributions, err)
	}
	ins := func(amount, paidOn any) error {
		_, err := c.db.Exec(`INSERT INTO checkin_contributions (id, checkin_id, account_id, amount, paid_on) VALUES ('x', ?, ?, ?, ?)`, feb.ID, c.acc["ppfas"], amount, paidOn)
		return err
	}
	if ins(0, "2027-02-10") == nil {
		t.Error("amount 0 was accepted")
	}
	if ins(1000, nil) == nil {
		t.Error("a missing paid_on was accepted")
	}
}

// T-46.2: a SIP and a lump sum into one fund count as their sum, same as one row of the total.
func TestCheckin_T46_02_InvestedAndSpendingUseTheSum(t *testing.T) {
	split, one := newCkEnv(t), newCkEnv(t)
	split.create(t, split.jan())
	one.create(t, one.jan())
	a := split.create(t, split.febWith(split.entry("ppfas", 5000, "2027-02-10"), split.entry("ppfas", 20000, "2027-02-22")))
	b := one.create(t, one.febWith(one.entry("ppfas", 25000, "2027-02-10")))
	fa, fb := split.figures(t, a.ID), one.figures(t, b.ID)
	if fa.Invested != inrMoney(rupees(25000)) || fa.Spending != fb.Spending || fa.Invested != fb.Invested {
		t.Errorf("split %+v vs one %+v", fa, fb)
	}
}

// T-46.3: an EMI and a prepayment into one loan are one payment for interest and principal (D-033).
func TestCheckin_T46_03_LoanUsesTheSum(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	// outstanding 30,00,000 -> 29,95,000 after paying 80,000: interest = 80,000 - 5,000 = 75,000
	feb := c.create(t, c.febWith(c.entry("loan", 30000, "2027-02-05"), c.entry("loan", 50000, "2027-02-20")))
	l := c.figures(t, feb.ID).Loans[c.acc["loan"]]
	if l.EMIPaid != rupees(80000) || l.Interest != rupees(75000) || l.Principal != rupees(5000) {
		t.Errorf("loan = %+v", l)
	}
}

// T-46.4: a date after the check-in is refused, naming the account; zero entries are dropped, not refused.
func TestCheckin_T46_04_DateAfterCheckin(t *testing.T) {
	c := newCkEnv(t)
	c.create(t, c.jan())
	_, err := c.svc.Preview(context.Background(), c.febWith(c.entry("ppfas", 5000, "2027-03-01")))
	if !errors.Is(err, models.ErrInvalid) || !strings.Contains(err.Error(), "\"ppfas\"") {
		t.Errorf("after the check-in: %v", err)
	}
	if _, err := c.svc.Preview(context.Background(), c.febWith(c.entry("ppfas", 5000, ""))); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("no date: %v", err)
	}
	if _, err := c.svc.Preview(context.Background(), c.febWith(c.entry("ppfas", 0, ""), c.entry("ppfas", 5000, "2027-02-28"))); err != nil {
		t.Errorf("zero entry: %v", err)
	}
}
