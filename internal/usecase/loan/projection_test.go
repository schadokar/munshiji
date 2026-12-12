package loan

import (
	"errors"
	"math"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// C-9 exception: amortisation needs odd values. These use the textbook example
// 30,00,000 at 8.5% over 240 months, checked against a closed-form float reference.
const (
	principal = 300_000_000 // paise
	emi240    = 2_603_500   // the bank's figure, rounded from 26,034.70
	start     = "2027-01-05"
)

var terms240 = Terms{Principal: principal, EMI: emi240, TenureMonths: 240, StartOn: start}

// reference is the balance after k EMIs at a fixed annual rate: P(1+r)^k - EMI((1+r)^k - 1)/r, in paise.
func reference(balance float64, annual float64, k int) float64 {
	r := annual / 12
	g := math.Pow(1+r, float64(k))
	return balance*g - float64(emi240)*(g-1)/r
}

func within(t *testing.T, name string, got int64, want float64) {
	t.Helper()
	if math.Abs(float64(got)-want) > 100 { // within Rs 1
		t.Errorf("%s = %d, want %.2f (within 100 paise)", name, got, want)
	}
}

func TestExpected_T8_04_TwelveEMIs(t *testing.T) {
	rates := []RatePoint{{From: start, PPM: 85_000}}
	got, err := ExpectedOutstanding(terms240, rates, "2027-12-05") // EMI 12 falls due on 2027-12-05
	if err != nil {
		t.Fatal(err)
	}
	within(t, "after 12 EMIs", got, reference(principal, 0.085, 12))
	within(t, "after 0 EMIs", mustExpected(t, terms240, rates, "2027-01-04"), principal)
}

func mustExpected(t *testing.T, tm Terms, r []RatePoint, on string) int64 {
	t.Helper()
	v, err := ExpectedOutstanding(tm, r, on)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExpected_T8_05_RateChangeFromMonth4(t *testing.T) {
	// EMI 4 is due 2027-04-05: months 1-3 use 8.5%, month 4 on uses 9%.
	rates := []RatePoint{{From: start, PPM: 85_000}, {From: "2027-04-05", PPM: 90_000}}
	b3 := mustExpected(t, terms240, rates, "2027-03-05")
	within(t, "after 3 EMIs (old rate only)", b3, reference(principal, 0.085, 3))

	b4 := mustExpected(t, terms240, rates, "2027-04-05")
	r := 0.09 / 12
	within(t, "after 4 EMIs", b4, float64(b3)*(1+r)-float64(emi240))
	if allOld := reference(principal, 0.085, 4); math.Abs(float64(b4)-allOld) < 1000 {
		t.Errorf("month 4 still used the old rate: %d vs %.0f", b4, allOld)
	}
	// a rate effective between due dates starts at the next EMI
	mid := []RatePoint{{From: start, PPM: 85_000}, {From: "2027-03-20", PPM: 90_000}}
	if got := mustExpected(t, terms240, mid, "2027-03-05"); got != b3 {
		t.Errorf("rate effective 03-20 changed EMI 3: %d vs %d", got, b3)
	}
}

func TestProject_T8_07_Gap(t *testing.T) {
	rates := []RatePoint{{From: start, PPM: 85_000}}
	exp := mustExpected(t, terms240, rates, "2027-12-05")
	p, err := Project(terms240, rates, exp-5_000_000, "2027-12-05") // Rs 50,000 ahead of schedule
	if err != nil {
		t.Fatal(err)
	}
	if p.ExpectedOutstanding != exp || p.Gap != 5_000_000 {
		t.Fatalf("expected=%d gap=%d", p.ExpectedOutstanding, p.Gap)
	}
	p, _ = Project(terms240, rates, exp+1_000_000, "2027-12-05") // behind schedule: negative gap
	if p.Gap != -1_000_000 {
		t.Fatalf("gap = %d", p.Gap)
	}
}

func TestProject_T8_08_PrepaymentMovesPayoffEarlier(t *testing.T) {
	rates := []RatePoint{{From: start, PPM: 85_000}}
	exp := mustExpected(t, terms240, rates, "2027-12-05")
	onTrack, err := Project(terms240, rates, exp, "2027-12-05")
	if err != nil {
		t.Fatal(err)
	}
	prepaid, _ := Project(terms240, rates, exp-50_000_000, "2027-12-05") // Rs 5,00,000 prepayment
	if prepaid.EMIsLeft >= onTrack.EMIsLeft || prepaid.RemainingInterest >= onTrack.RemainingInterest || prepaid.PayoffMonth >= onTrack.PayoffMonth {
		t.Fatalf("on track %+v, prepaid %+v", onTrack, prepaid)
	}
	// on track, the 240-month loan ends about 228 EMIs after the 12th (EMI is rounded up, so maybe one fewer)
	if onTrack.EMIsLeft < 226 || onTrack.EMIsLeft > 228 {
		t.Errorf("EMIs left = %d", onTrack.EMIsLeft)
	}
}

func TestProject_NoInterest(t *testing.T) {
	tm := Terms{Principal: 3_000_000, EMI: 1_000_000, TenureMonths: 3, StartOn: start}
	p, err := Project(tm, []RatePoint{{From: start, PPM: 0}}, 3_000_000, "2027-01-31") // EMI 1 (01-05) is paid
	if err != nil {
		t.Fatal(err)
	}
	// EMI 1 (01-05) is paid; 30,000 left at 10,000 an EMI: Feb, Mar, Apr
	if p.EMIsLeft != 3 || p.RemainingInterest != 0 || p.PayoffMonth != "2027-04" {
		t.Fatalf("projection = %+v", p)
	}
	paid, _ := Project(tm, []RatePoint{{From: start, PPM: 0}}, 0, "2027-01-31")
	if paid.EMIsLeft != 0 || paid.PayoffMonth != "" {
		t.Fatalf("paid-off loan = %+v", paid)
	}
}

func TestProject_Guards(t *testing.T) {
	rates := []RatePoint{{From: start, PPM: 85_000}}
	// monthly interest on 3,00,00,000 at 8.5% is about 2,12,500 > EMI of 1,000
	weak := Terms{Principal: 3_000_000_000, EMI: 100_000, TenureMonths: 240, StartOn: start}
	if _, err := Project(weak, rates, 3_000_000_000, "2027-01-04"); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("EMI below interest: %v", err)
	}
	// barely covers interest: would take far more than 600 months
	slow := Terms{Principal: 300_000_000, EMI: 2_125_000 + 100, TenureMonths: 240, StartOn: start}
	if _, err := Project(slow, rates, 300_000_000, "2027-01-04"); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("600-month cap: %v", err)
	}
	if _, err := Project(terms240, nil, 1, "2027-02-01"); !errors.Is(err, models.ErrInvalid) {
		t.Fatalf("no rates: %v", err)
	}
}

func TestDueDate_ClampsToMonthEnd(t *testing.T) {
	cases := map[[2]any]string{{"2027-01-31", 1}: "2027-01-31", {"2027-01-31", 2}: "2027-02-28", {"2027-01-31", 3}: "2027-03-31", {"2027-01-05", 13}: "2028-01-05", {"2028-01-31", 2}: "2028-02-29"}
	for in, want := range cases {
		if got := dueDate(in[0].(string), in[1].(int)); got != want {
			t.Errorf("dueDate(%v) = %s, want %s", in, got, want)
		}
	}
}
