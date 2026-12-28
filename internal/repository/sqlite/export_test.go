package sqlite

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/adapters/csvexport"
	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/export"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

type exportEnv struct {
	*ckEnv
	svc *export.Service
}

func newExportEnv(t *testing.T) *exportEnv {
	t.Helper()
	c := newCkEnv(t)
	store := NewLedgerStore(c.db)
	return &exportEnv{c, export.New(c.svc, store, store, NewProfileStore(c.db), c.packs, csvexport.Encoder{})}
}

func (e *exportEnv) scope(t *testing.T, household bool) models.Scope {
	t.Helper()
	var s models.Scope
	var err error
	if household {
		s, err = e.hh.Household(context.Background())
	} else {
		s, err = e.hh.Profile(context.Background(), e.sir.ID)
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (e *exportEnv) transactions(t *testing.T, scope models.Scope, from, to string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := e.svc.WriteTransactions(context.Background(), scope, from, to, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func (e *exportEnv) flows(t *testing.T, scope models.Scope, from, to string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := e.svc.WriteFlows(context.Background(), scope, from, to, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestExport_T12_01_GoldenFebruary(t *testing.T) {
	e := newExportEnv(t)
	e.create(t, e.jan())
	e.create(t, e.feb())
	sir := e.scope(t, false)
	golden(t, "export_transactions.csv", e.transactions(t, sir, "2027-02-01", "2027-02-28"))
	golden(t, "export_checkin_flows.csv", e.flows(t, sir, "2027-02-01", "2027-02-28"))
}

func TestExport_T12_02_ScopeAndRange(t *testing.T) {
	e := newExportEnv(t)
	e.create(t, e.jan())
	e.create(t, e.feb())
	e.create(t, models.Checkin{ProfileID: e.maya.ID, CheckedOn: "2027-02-10", Balances: e.bal("sbi", int64(100000))})
	all := e.scope(t, true)

	flows := e.flows(t, all, "2027-02-01", "2027-02-28")
	if !strings.Contains(flows, ",Sir,") || !strings.Contains(flows, "2027-02-10,Maya,balance,sbi,100000.00,INR") {
		t.Errorf("household flows lack a profile:\n%s", flows)
	}
	if strings.Contains(flows, "2027-01-31") {
		t.Error("January leaked into a February range")
	}
	// inclusive ends
	if got := e.flows(t, all, "2027-02-28", "2027-02-28"); !strings.Contains(got, "2027-02-28,Sir") || strings.Contains(got, "Maya") {
		t.Errorf("single-day range:\n%s", got)
	}
	// Sir's scope leaves Maya out
	if got := e.flows(t, e.scope(t, false), "", ""); strings.Contains(got, "Maya") || !strings.Contains(got, "2027-01-31") {
		t.Errorf("sir's open range:\n%s", got)
	}
	// transactions export by their own date, pending ones included (D-083)
	if _, err := e.ckEnv.svc.AddTransaction(context.Background(), models.Transaction{ProfileID: e.sir.ID, OccurredOn: "2027-03-05",
		FromAccountID: e.acc["hdfc"], FromAmount: rupees(1200), CategoryID: e.cat["groceries"]}); err != nil {
		t.Fatal(err)
	}
	if got := e.transactions(t, all, "2027-03-01", "2027-03-31"); !strings.Contains(got, "2027-03-05,Sir,expense,hdfc,,1200.00,INR") || strings.Contains(got, "2027-02-28") {
		t.Errorf("pending row export:\n%s", got)
	}
	// nothing in range: the header alone
	for name, got := range map[string]string{"transactions": e.transactions(t, all, "2028-01-01", ""), "flows": e.flows(t, all, "2028-01-01", "")} {
		if strings.Count(got, "\n") != 1 || !strings.HasSuffix(strings.SplitN(got, ",", 2)[0], "date") {
			t.Errorf("empty %s = %q", name, got)
		}
	}
	var buf bytes.Buffer
	for _, bad := range [][2]string{{"2027-03-01", "2027-02-01"}, {"soon", ""}, {"", "27-02"}} {
		if err := e.svc.WriteFlows(context.Background(), all, bad[0], bad[1], &buf); err == nil {
			t.Errorf("range %v accepted", bad)
		}
	}
}

func TestExport_T12_03_EscapingAndFormulaGuard(t *testing.T) {
	e := newExportEnv(t)
	ctx := context.Background()
	evil := e.add(t, ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "@evil", Kind: "savings"})
	neg, _ := e.led.CreateCategory(ctx, "-neg", "expense")
	with := func(in models.Checkin) models.Checkin { // every account needs a balance
		in.Balances = append(in.Balances, models.CheckinBalance{AccountID: evil.ID, Amount: rupees(1000)})
		return in
	}
	e.create(t, with(e.jan()))
	feb := with(e.feb())
	feb.Transactions = []models.Transaction{
		{FromAccountID: e.acc["hdfc"], FromAmount: rupees(100), CategoryID: neg.ID, Note: `Dinner, "fancy" =1+1`},
		{FromAccountID: evil.ID, FromAmount: rupees(100), CategoryID: e.cat["rent"], Note: "=1+1"},
	}
	e.create(t, feb)
	e.create(t, with(e.mar(false))) // no withdrawal recorded: money out is negative

	sir := e.scope(t, false)
	raw := e.transactions(t, sir, "", "")
	if !strings.Contains(raw, `"Dinner, ""fancy"" =1+1"`) {
		t.Errorf("quotes and commas not escaped:\n%s", raw)
	}
	rows, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("parse: %v, %d rows", err, len(rows))
	}
	// columns: date, profile, kind, from, to, from_amount, from_cur, to_amount, to_cur, category, note
	if rows[1][9] != "'-neg" || rows[1][10] != `Dinner, "fancy" =1+1` || rows[2][3] != "'@evil" || rows[2][10] != "'=1+1" {
		t.Errorf("guarded cells = %q / %q", rows[1], rows[2])
	}

	flows := e.flows(t, sir, "", "")
	if !strings.Contains(flows, ",balance,'@evil,1000.00,INR") {
		t.Errorf("account name not guarded:\n%s", flows)
	}
	if !strings.Contains(flows, "2027-03-31,Sir,figure,money_out,-45000.00,INR") { // numbers are never prefixed
		t.Errorf("negative amount:\n%s", flows)
	}
	if strings.Contains(flows, "'-45000") || strings.HasPrefix(flows, "\xef\xbb\xbf") {
		t.Error("amount prefixed or BOM written")
	}
}

func TestExport_ZipBoth(t *testing.T) {
	e := newExportEnv(t)
	e.create(t, e.jan())
	e.create(t, e.feb())
	sir := e.scope(t, false)
	var buf bytes.Buffer
	if err := e.svc.ZipBoth(context.Background(), sir, "", "", &buf); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("zip: %v, %d files", err, len(zr.File))
	}
	want := map[string]string{"transactions.csv": e.transactions(t, sir, "", ""), "checkin_flows.csv": e.flows(t, sir, "", "")}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if string(b) != want[f.Name] || want[f.Name] == "" {
			t.Errorf("%s differs from the separate export", f.Name)
		}
	}
}
