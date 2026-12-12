package loan

import (
	"fmt"
	"math/big"
	"time"

	"github.com/schadokar/munshiji/internal/models"
)

// maxMonths caps a projection so a loan that barely covers its interest cannot loop for ever.
const maxMonths = 600

type Terms struct {
	Principal    int64 // paise
	EMI          int64 // the bank's figure
	TenureMonths int
	StartOn      string // first EMI date, YYYY-MM-DD
}

// RatePoint is a rate in effect from a date. Slices are ordered oldest first.
type RatePoint struct {
	From string
	PPM  int64 // annual rate in parts per million
}

type Projection struct {
	EMIsLeft            int
	PayoffMonth         string // YYYY-MM of the last EMI; "" if nothing is left
	RemainingInterest   int64
	ExpectedOutstanding int64 // by the schedule, at the date of the actual figure
	Gap                 int64 // expected - actual
}

// dueDate is the date of EMI number k (k=1 is start_on), keeping the day of month where the month has it.
func dueDate(start string, k int) string {
	t, err := time.Parse("2006-01-02", start)
	if err != nil {
		return ""
	}
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(k-1), 1, 0, 0, 0, 0, time.UTC) // first of the target month
	if last := first.AddDate(0, 1, -1).Day(); d > last {
		d = last
	}
	return first.AddDate(0, 0, d-1).Format("2006-01-02")
}

// rateAt is the rate in effect on a date: the latest point at or before it (the first one if the date is earlier).
func rateAt(rates []RatePoint, date string) int64 {
	ppm := rates[0].PPM
	for _, r := range rates {
		if r.From <= date {
			ppm = r.PPM
		}
	}
	return ppm
}

// monthlyInterest is balance * annual/12, rounded half away from zero to the paisa each month
// (integer math, so it matches a bank schedule that rounds monthly).
func monthlyInterest(balance, ppm int64) int64 {
	n := new(big.Int).Mul(big.NewInt(balance), big.NewInt(ppm))
	den := big.NewInt(12_000_000)
	q, r := new(big.Int).QuoRem(n, den, new(big.Int))
	if r.Lsh(r, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64()
}

// step applies EMI number k to a balance and returns the new balance and that month's interest.
func step(t Terms, rates []RatePoint, balance int64, k int) (newBalance, interest int64) {
	interest = monthlyInterest(balance, rateAt(rates, dueDate(t.StartOn, k)))
	pay := t.EMI
	if balance+interest < pay {
		pay = balance + interest // the last EMI is smaller
	}
	return balance + interest - pay, interest
}

// ExpectedOutstanding amortises from the principal, EMI by EMI, up to and including every EMI due on or before asOf.
func ExpectedOutstanding(t Terms, rates []RatePoint, asOf string) (int64, error) {
	if len(rates) == 0 || dueDate(t.StartOn, 1) == "" {
		return 0, fmt.Errorf("a loan needs a rate and a start date: %w", models.ErrInvalid)
	}
	balance := t.Principal
	for k := 1; dueDate(t.StartOn, k) <= asOf && balance > 0 && k <= maxMonths; k++ {
		balance, _ = step(t, rates, balance, k)
	}
	return balance, nil
}

// Project looks ahead from the actual outstanding (principal after the latest EMI, D-044) as of
// `on`: how many EMIs remain, the interest still to pay and the payoff month. It also reports
// the scheduled outstanding at the same date and the gap to the actual figure.
func Project(t Terms, rates []RatePoint, actual int64, on string) (Projection, error) {
	expected, err := ExpectedOutstanding(t, rates, on)
	if err != nil {
		return Projection{}, err
	}
	p := Projection{ExpectedOutstanding: expected, Gap: expected - actual}
	k := 1
	for dueDate(t.StartOn, k) <= on { // EMIs already behind us
		k++
	}
	balance := actual
	for ; balance > 0; k++ {
		if p.EMIsLeft >= maxMonths {
			return p, fmt.Errorf("the loan would not be paid off within %d months: %w", maxMonths, models.ErrInvalid)
		}
		if monthlyInterest(balance, rateAt(rates, dueDate(t.StartOn, k))) >= t.EMI {
			return p, fmt.Errorf("EMI does not cover interest: %w", models.ErrInvalid)
		}
		var interest int64
		balance, interest = step(t, rates, balance, k)
		p.RemainingInterest += interest
		p.EMIsLeft++
		p.PayoffMonth = dueDate(t.StartOn, k)[:7]
	}
	return p, nil
}
