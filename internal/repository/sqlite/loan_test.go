package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/loan"
)

func newLoanEnv(t *testing.T) (*ckEnv, *loan.Service) {
	t.Helper()
	c := newCkEnv(t)
	return c, loan.New(NewLoanStore(c.db), c.svc, NewProfileStore(c.db), c.clk)
}

func TestLoan_T8_01_T8_02_DetailsAndFirstRate(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	l, err := svc.GetLoan(ctx, c.acc["loan"])
	if err != nil {
		t.Fatal(err)
	}
	if l.Principal != rupees(3000000) || l.EMI != rupees(30000) || l.TenureMonths != 180 || l.StartOn != "2027-01-05" {
		t.Fatalf("terms = %+v", l.Loan)
	}
	if len(l.Rates) != 1 || l.Rates[0].EffectiveFrom != "2027-01-05" || l.Rates[0].AnnualRatePPM != 85_000 || l.CurrentRatePPM != 85_000 {
		t.Fatalf("rates = %+v current=%d", l.Rates, l.CurrentRatePPM)
	}
	// only loan accounts have loan details
	if _, err := svc.GetLoan(ctx, c.acc["hdfc"]); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("savings account: %v", err)
	}
}

func TestLoan_T8_03_ChangeRate(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	id := c.acc["loan"]
	if err := svc.ChangeRate(ctx, id, "2027-04-05", 90_000); err != nil {
		t.Fatal(err)
	}
	l, _ := svc.GetLoan(ctx, id)
	if len(l.Rates) != 2 || l.Rates[0].AnnualRatePPM != 85_000 || l.Rates[1].AnnualRatePPM != 90_000 || l.CurrentRatePPM != 90_000 {
		t.Fatalf("rates = %+v", l.Rates)
	}
	if err := svc.ChangeRate(ctx, id, "2027-04-05", 95_000); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("same date twice: %v", err)
	}
	l, _ = svc.GetLoan(ctx, id)
	if l.Rates[1].AnnualRatePPM != 90_000 {
		t.Fatal("a rejected change altered an old row")
	}
	if err := svc.ChangeRate(ctx, id, "05-04-2027", 90_000); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("bad date: %v", err)
	}
	if err := svc.ChangeRate(ctx, id, "2027-05-05", -1); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("negative rate: %v", err)
	}
	if err := svc.ChangeRate(ctx, c.acc["hdfc"], "2027-05-05", 90_000); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("not a loan: %v", err)
	}
}

func TestLoan_T8_06_PerCheckinTable(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	c.create(t, c.feb())
	l, err := svc.GetLoan(ctx, c.acc["loan"])
	if err != nil || len(l.Rows) != 2 {
		t.Fatalf("rows = %+v, %v", l.Rows, err)
	}
	jan, feb := l.Rows[0], l.Rows[1]
	if !jan.Baseline || jan.Outstanding != rupees(3000000) {
		t.Errorf("january = %+v", jan)
	}
	if feb.Baseline || feb.EMIPaid != rupees(30000) || feb.Interest != rupees(25000) || feb.Principal != rupees(5000) ||
		feb.Outstanding != rupees(2995000) || feb.RatePPM != 85_000 {
		t.Errorf("february = %+v", feb)
	}
}

func TestLoan_RateInEffectPerRow(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	c.create(t, c.feb())
	svc.ChangeRate(ctx, c.acc["loan"], "2027-02-01", 90_000)
	l, _ := svc.GetLoan(ctx, c.acc["loan"])
	if l.Rows[0].RatePPM != 85_000 || l.Rows[1].RatePPM != 90_000 {
		t.Fatalf("rates per row = %d, %d", l.Rows[0].RatePPM, l.Rows[1].RatePPM)
	}
}

func TestLoan_T8_07_Projection(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	if l, _ := svc.GetLoan(ctx, c.acc["loan"]); l.Projection != nil || l.HasOutstanding {
		t.Fatal("projection without any check-in")
	}
	c.create(t, c.jan())
	c.create(t, c.feb())
	l, _ := svc.GetLoan(ctx, c.acc["loan"])
	if !l.HasOutstanding || l.Outstanding != rupees(2995000) || l.Projection == nil {
		t.Fatalf("loan = %+v", l)
	}
	p := l.Projection
	if p.Gap != p.ExpectedOutstanding-l.Outstanding || p.EMIsLeft <= 0 || p.RemainingInterest <= 0 {
		t.Fatalf("projection = %+v", p)
	}
}

func TestLoan_ProjectionErrorKeepsTheRest(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	if err := svc.EditTerms(ctx, c.acc["loan"], loan.TermsInput{Principal: rupees(3000000), TenureMonths: 180, StartOn: "2027-01-05", EMI: rupees(1000)}); err != nil {
		t.Fatal(err)
	}
	l, err := svc.GetLoan(ctx, c.acc["loan"])
	if err != nil || l.Projection != nil || !errors.Is(l.ProjectionErr, models.ErrInvalid) || len(l.Rows) != 1 {
		t.Fatalf("loan = %+v, %v", l, err)
	}
}

func TestLoan_ListLoans(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	c.create(t, c.jan())
	c.create(t, c.feb())
	all, _ := c.hh.Household(ctx)
	rows, err := svc.ListLoans(ctx, all)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	r := rows[0]
	// repaid = (30,00,000 - 29,95,000) / 30,00,000 = 0.1666%, i.e. 16 basis points
	if r.Name != "loan" || r.OwnerName != "Sir" || !r.HasOutstanding || r.Outstanding != rupees(2995000) || r.RepaidBP != 16 {
		t.Fatalf("row = %+v", r)
	}
	mine, _ := c.hh.Profile(ctx, c.maya.ID)
	if rows, _ := svc.ListLoans(ctx, mine); len(rows) != 0 {
		t.Fatalf("maya's loans = %d", len(rows))
	}
}

func TestLoan_EditTerms(t *testing.T) {
	c, svc := newLoanEnv(t)
	ctx := context.Background()
	id := c.acc["loan"]
	if err := svc.EditTerms(ctx, id, loan.TermsInput{Principal: rupees(3500000), TenureMonths: 200, StartOn: "2027-02-05", EMI: rupees(31000)}); err != nil {
		t.Fatal(err)
	}
	l, _ := svc.GetLoan(ctx, id)
	if l.Principal != rupees(3500000) || l.EMI != rupees(31000) || l.TenureMonths != 200 || l.StartOn != "2027-02-05" || len(l.Rates) != 1 || l.Rates[0].AnnualRatePPM != 85_000 {
		t.Fatalf("loan = %+v", l.Loan)
	}
	bad := []loan.TermsInput{
		{Principal: 0, TenureMonths: 1, StartOn: "2027-02-05", EMI: 1},
		{Principal: 1, TenureMonths: 0, StartOn: "2027-02-05", EMI: 1},
		{Principal: 1, TenureMonths: 1, StartOn: "2027-02-05", EMI: 0},
		{Principal: 1, TenureMonths: 1, StartOn: "soon", EMI: 1},
	}
	for _, b := range bad {
		if err := svc.EditTerms(ctx, id, b); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%+v: %v", b, err)
		}
	}
	if err := svc.EditTerms(ctx, c.acc["hdfc"], loan.TermsInput{Principal: 1, TenureMonths: 1, StartOn: "2027-02-05", EMI: 1}); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("not a loan: %v", err)
	}
}
