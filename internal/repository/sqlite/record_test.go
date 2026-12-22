package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
	"github.com/schadokar/munshiji/internal/usecase/record"
)

// Step 69 (D-127): optional account records.

func newRecordEnv(t *testing.T) (*ckEnv, *record.Service) {
	t.Helper()
	c := newCkEnv(t)
	return c, record.New(NewRecordStore(c.db), NewLedgerStore(c.db), c.clk)
}

func TestRecord_T69_01_AddListDelete(t *testing.T) {
	c, svc := newRecordEnv(t)
	ctx := context.Background()
	sir := scopeOf(t, c.sir.ID)
	gold := c.add(t, ledger.CreateAccountInput{ProfileID: c.sir.ID, Name: "Coin gold", Kind: "gold"}).ID

	later := record.Input{Type: "buy", OnDate: "2024-05-01", Amount: rupees(12000)}
	first := record.Input{Type: "buy", OnDate: "2024-03-10", Amount: rupees(60000), Quantity: 10000, UnitPrice: rupees(6000)}
	for _, in := range []record.Input{later, first} {
		if err := svc.Add(ctx, sir, gold, in); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.List(ctx, sir, gold)
	if err != nil || len(got) != 2 || got[0].OnDate != "2024-03-10" || got[0].Quantity != 10000 || got[0].UnitPrice != rupees(6000) || got[1].Quantity != 0 {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if err := svc.Delete(ctx, sir, gold, got[0].ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = svc.List(ctx, sir, gold); len(got) != 1 || got[0].OnDate != "2024-05-01" {
		t.Fatalf("after delete = %+v", got)
	}
	if err := svc.Delete(ctx, sir, gold, got[0].ID+"x"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("delete missing: %v", err)
	}

	bad := map[string]record.Input{
		"no date":        {Type: "buy", Amount: rupees(100)},
		"no amount":      {Type: "buy", OnDate: "2024-03-10"},
		"sell on gold":   {Type: "sell", OnDate: "2024-03-10", Amount: rupees(100)},
		"down on gold":   {Type: "down_payment", OnDate: "2024-03-10", Amount: rupees(100)},
		"negative price": {Type: "buy", OnDate: "2024-03-10", Amount: rupees(100), UnitPrice: -1},
	}
	for name, in := range bad {
		if err := svc.Add(ctx, sir, gold, in); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := svc.Add(ctx, sir, c.acc["loan"], record.Input{Type: "buy", OnDate: "2024-03-10", Amount: rupees(100)}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("buy on a loan: %v", err)
	}
	// a fund takes sells too; Maya's Scope cannot see Sir's account
	if err := svc.Add(ctx, sir, c.acc["ppfas"], record.Input{Type: "sell", OnDate: "2024-03-10", Amount: rupees(5000)}); err != nil {
		t.Errorf("sell on a fund: %v", err)
	}
	maya := scopeOf(t, c.maya.ID)
	if _, err := svc.List(ctx, maya, gold); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("list outside the Scope: %v", err)
	}
	if err := svc.Add(ctx, maya, gold, first); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("add outside the Scope: %v", err)
	}
}

func TestRecord_T69_02_LoanFields(t *testing.T) {
	c, svc := newRecordEnv(t)
	ctx := context.Background()
	sir, loan := scopeOf(t, c.sir.ID), c.acc["loan"]
	f := record.LoanFields{AssetPrice: rupees(5000000), DownPayment: rupees(1000000), DownPaymentOn: "2023-06-01", Fee: rupees(10000)}
	for range 2 { // saving twice keeps one row per type
		if err := svc.SetLoanFields(ctx, sir, loan, f); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := svc.List(ctx, sir, loan); len(got) != 3 {
		t.Fatalf("rows = %+v", got)
	}
	f.Fee = 0
	if err := svc.SetLoanFields(ctx, sir, loan, f); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.List(ctx, sir, loan)
	if len(got) != 2 {
		t.Fatalf("after clearing the fee = %+v", got)
	}
	for _, e := range got {
		if e.Type == "fee" || e.Type == "down_payment" && e.OnDate != "2023-06-01" {
			t.Errorf("row = %+v", e)
		}
	}
	f.DownPaymentOn = ""
	if err := svc.SetLoanFields(ctx, sir, loan, f); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("down payment without a date: %v", err)
	}
	if err := svc.SetLoanFields(ctx, sir, c.acc["hdfc"], record.LoanFields{Fee: rupees(100)}); !errors.Is(err, models.ErrInvalid) {
		t.Errorf("fee on a savings account: %v", err)
	}
}
