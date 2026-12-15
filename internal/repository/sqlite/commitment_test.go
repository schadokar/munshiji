package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/commitment"
)

func (c *ckEnv) commitments() *commitment.Service {
	return commitment.New(NewCommitmentStore(c.db), NewLedgerStore(c.db), NewProfileStore(c.db), c.clk)
}

func (c *ckEnv) sip() commitment.Input {
	return commitment.Input{ProfileID: c.sir.ID, Name: "PPFAS SIP", Amount: rupees(5000), AccountID: c.acc["ppfas"], DueDay: 5, Payment: "fixed", Frequency: "monthly", Autopay: true, Type: "sip", Active: true}
}

func scopeOf(t *testing.T, ids ...models.ID) models.Scope {
	t.Helper()
	s, err := models.NewScope(ids...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCommitment_T32_01_CRUDAndScope(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	m, err := svc.Create(ctx, c.sip())
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.List(ctx, scopeOf(t, c.sir.ID), "")
	if err != nil || len(got) != 1 || got[0] != m {
		t.Fatalf("list = %+v, %v", got, err)
	}
	// another profile cannot see, change or delete it
	maya := scopeOf(t, c.maya.ID)
	if l, _ := svc.List(ctx, maya, ""); len(l) != 0 {
		t.Errorf("maya sees %v", l)
	}
	if _, err := svc.Get(ctx, maya, m.ID); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("get from another scope: %v", err)
	}
	if err := svc.Delete(ctx, maya, m.ID); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("delete from another scope: %v", err)
	}
	in := c.sip()
	in.Amount, in.Active = rupees(6000), false
	if err := svc.Update(ctx, scopeOf(t, c.sir.ID), m.ID, in); err != nil {
		t.Fatal(err)
	}
	if g, _ := svc.Get(ctx, scopeOf(t, c.sir.ID), m.ID); g.Amount != rupees(6000) || g.Active {
		t.Errorf("after edit = %+v", g)
	}
	if err := svc.Delete(ctx, scopeOf(t, c.sir.ID), m.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := svc.List(ctx, scopeOf(t, c.sir.ID), ""); len(l) != 0 {
		t.Errorf("after delete: %v", l)
	}
}

func TestCommitment_T32_02_Validation(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	bad := map[string]func(*commitment.Input){
		"sip on a cash account":     func(i *commitment.Input) { i.AccountID = c.acc["hdfc"] },
		"sip with no account":       func(i *commitment.Input) { i.AccountID = "" },
		"debt on a non-loan":        func(i *commitment.Input) { i.Type, i.AccountID = "debt", c.acc["ppfas"] },
		"another profile's account": func(i *commitment.Input) { i.AccountID = c.acc["sbi"] },
		"amount 0":                  func(i *commitment.Input) { i.Amount = 0 },
		"due day 0":                 func(i *commitment.Input) { i.DueDay = 0 },
		"due day 32":                func(i *commitment.Input) { i.DueDay = 32 },
		"yearly without a month":    func(i *commitment.Input) { i.Frequency = "yearly" },
		"one-time without due_on":   func(i *commitment.Input) { i.Payment = "one-time" },
		"unknown type":              func(i *commitment.Input) { i.Type = "gift" },
	}
	for name, edit := range bad {
		in := c.sip()
		edit(&in)
		if _, err := svc.Create(ctx, in); !errors.Is(err, models.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, in := range []commitment.Input{
		{ProfileID: c.sir.ID, Name: "Netflix", Amount: rupees(800), DueDay: 12, Payment: "fixed", Frequency: "monthly", Type: "subscription", Active: true},
		{ProfileID: c.sir.ID, Name: "Electricity", Amount: rupees(1200), DueDay: 20, Payment: "fixed", Frequency: "monthly", Type: "bills", Active: true},
	} {
		if _, err := svc.Create(ctx, in); err != nil {
			t.Errorf("%s: %v", in.Name, err)
		}
	}
}

func TestCommitment_T32_03_Filter(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	svc.Create(ctx, c.sip())
	svc.Create(ctx, commitment.Input{ProfileID: c.sir.ID, Name: "Netflix", Amount: rupees(800), DueDay: 12, Payment: "fixed", Frequency: "monthly", Type: "subscription", Active: true})
	sir := scopeOf(t, c.sir.ID)
	if l, _ := svc.List(ctx, sir, "sip"); len(l) != 1 || l[0].Name != "PPFAS SIP" {
		t.Errorf("sip filter = %v", l)
	}
	if l, _ := svc.List(ctx, sir, ""); len(l) != 2 {
		t.Errorf("all = %v", l)
	}
}

// T-32.5 to T-32.8 at the usecase: which commitments become contributions in which month.
func TestCommitment_T32_05_to_08_Due(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	must := func(in commitment.Input) models.Commitment {
		m, err := svc.Create(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	must(c.sip())
	must(commitment.Input{ProfileID: c.sir.ID, Name: "Home EMI", Amount: rupees(8000), AccountID: c.acc["loan"], DueDay: 5, Payment: "fixed", Frequency: "monthly", Type: "debt", Active: true})
	// subscription and bills never prefill, even with a linked account
	must(commitment.Input{ProfileID: c.sir.ID, Name: "Netflix", Amount: rupees(800), AccountID: c.acc["hdfc"], DueDay: 12, Payment: "fixed", Frequency: "monthly", Type: "subscription", Active: true})
	must(commitment.Input{ProfileID: c.sir.ID, Name: "Electricity", Amount: rupees(1200), AccountID: c.acc["hdfc"], DueDay: 20, Payment: "fixed", Frequency: "monthly", Type: "bills", Active: true})
	// yearly in June, one-time in 2026-12, and an inactive one
	must(commitment.Input{ProfileID: c.sir.ID, Name: "Yearly", Amount: rupees(12000), AccountID: c.acc["fd1"], DueDay: 1, Payment: "fixed", Frequency: "yearly", DueMonth: 6, Type: "sip", Active: true})
	must(commitment.Input{ProfileID: c.sir.ID, Name: "Once", Amount: rupees(3000), AccountID: c.acc["fd1"], DueDay: 1, Payment: "one-time", Frequency: "monthly", DueOn: "2026-12", Type: "sip", Active: true})
	off := c.sip()
	off.Name, off.AccountID, off.Active = "Off", c.acc["fd1"], false
	must(off)

	amounts := func(month string) map[models.ID]int64 {
		got, err := svc.Due(ctx, c.sir.ID, month+"-28", "")
		if err != nil {
			t.Fatal(err)
		}
		m := map[models.ID]int64{}
		for _, x := range got {
			m[x.AccountID] = x.Amount
		}
		return m
	}
	mar := amounts("2027-03")
	if len(mar) != 2 || mar[c.acc["ppfas"]] != rupees(5000) || mar[c.acc["loan"]] != rupees(8000) {
		t.Errorf("March = %v", mar)
	}
	if jun := amounts("2027-06"); jun[c.acc["fd1"]] != rupees(12000) || len(jun) != 3 {
		t.Errorf("June = %v", jun)
	}
	if dec := amounts("2026-12"); dec[c.acc["fd1"]] != 0 { // one-time never prefills (D-082)
		t.Errorf("Dec 2026 = %v", dec)
	}
	if dec := amounts("2027-12"); dec[c.acc["fd1"]] != 0 {
		t.Errorf("Dec 2027 = %v", dec)
	}
	if got, _ := svc.Due(ctx, c.maya.ID, "2027-03-28", ""); len(got) != 0 {
		t.Errorf("maya = %v", got)
	}
}

// T-46.5: each prefilled entry is dated by its commitment's due day, the latest such day on or before the
// check-in date, clamped to the month end; the entry carries its own amount (one per commitment).
func TestCommitment_T46_05_DueDates(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	for _, day := range []int{10, 31} {
		in := c.sip()
		in.DueDay = day
		if _, err := svc.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ checkedOn, due10, due31 string }{
		{"2027-01-05", "2026-12-10", "2026-12-31"},
		{"2027-01-15", "2027-01-10", "2026-12-31"},
		{"2026-12-05", "2026-11-10", "2026-11-30"}, // 31 clamps to November's last day
		{"2027-03-05", "2027-02-10", "2027-02-28"}, // and to February's
		{"2027-03-31", "2027-03-10", "2027-03-31"},
	} {
		got, err := svc.Due(ctx, c.sir.ID, tc.checkedOn, "")
		if err != nil || len(got) != 2 {
			t.Fatalf("%s: %v, %v", tc.checkedOn, got, err)
		}
		dates := map[string]bool{got[0].PaidOn: true, got[1].PaidOn: true}
		if !dates[tc.due10] || !dates[tc.due31] || got[0].Amount != rupees(5000) {
			t.Errorf("%s: dates %v, want %s and %s", tc.checkedOn, dates, tc.due10, tc.due31)
		}
	}
}

// A yearly commitment prefills only in the check-in whose period (after the previous check-in, up to its own
// date) holds its latest occurrence; with no previous check-in, the month before the date is the period.
func TestCommitment_T46_YearlyPeriod(t *testing.T) {
	c := newCkEnv(t)
	ctx := context.Background()
	svc := c.commitments()
	yearly := func(day, month int) {
		in := c.sip()
		in.Frequency, in.DueDay, in.DueMonth = "yearly", day, month
		if _, err := svc.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	paid := func(checkedOn, prevOn string) string {
		got, err := svc.Due(ctx, c.sir.ID, checkedOn, prevOn)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) > 1 {
			t.Fatalf("%s: %v", checkedOn, got)
		}
		if len(got) == 0 {
			return ""
		}
		return got[0].PaidOn
	}
	yearly(10, 1) // 10 Jan
	for _, tc := range []struct{ checkedOn, prevOn, want string }{
		{"2027-01-05", "2026-12-05", ""}, // 10 Jan has not come yet
		{"2027-02-05", "2027-01-05", "2027-01-10"},
		{"2027-03-05", "2027-02-05", ""}, // already prefilled a month ago
		{"2027-02-05", "", "2027-01-10"}, // no previous check-in: within the month before
		{"2027-04-05", "", ""},
	} {
		if got := paid(tc.checkedOn, tc.prevOn); got != tc.want {
			t.Errorf("10 Jan, check-in %s after %q = %q, want %q", tc.checkedOn, tc.prevOn, got, tc.want)
		}
	}
	// replace with a 31 Dec one
	if _, err := c.db.Exec(`DELETE FROM commitments`); err != nil {
		t.Fatal(err)
	}
	yearly(31, 12)
	if got := paid("2027-01-05", "2026-12-05"); got != "2026-12-31" {
		t.Errorf("31 Dec, check-in 5 Jan after 5 Dec = %q", got)
	}
}

func TestBackup_T32_12_RestoreKeepsCommitments(t *testing.T) {
	e := newBackupEnv(t)
	ctx := context.Background()
	svc := e.commitments()
	if _, err := svc.Create(ctx, e.sip()); err != nil {
		t.Fatal(err)
	}
	path, err := e.svc.BackupNow(ctx, e.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`DELETE FROM commitments`); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Minute)
	if err := e.svc.Restore(ctx, e.owner.ID, path); err != nil {
		t.Fatal(err)
	}
	if l, _ := svc.List(ctx, scopeOf(t, e.sir.ID), ""); len(l) != 1 || l[0].Amount != rupees(5000) {
		t.Errorf("after restore = %v", l)
	}
}
