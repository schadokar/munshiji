package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/schadokar/munshiji/internal/models"
)

// Step 69 (D-127): optional account records.

func (e *env) loanForm(extra url.Values) url.Values {
	f := url.Values{"current": {"5,000"}, "name": {"Home loan"}, "principal": {"30,00,000"}, "rate": {"8.5"}, "tenure": {"180"}, "start": {"2027-01-05"}, "emi": {"30,000"}}
	for k, v := range extra {
		f[k] = v
	}
	return f
}

func (e *env) entries(name string) []models.Entry {
	e.t.Helper()
	got, err := e.deps.Records.List(e.t.Context(), e.sirScope(), e.acc[name])
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

func TestRecords_T69_02_LoanDrawer(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	// create: collapsed section with the four fields
	d, _ := e.page("/accounts/drawer?kind=home_loan&owner=" + sir)
	x := d.Find(`#acctform details[data-testid=extra]`)
	if x.Length() != 1 || x.AttrOr("open", "x") != "x" || !strings.Contains(text(d, `details[data-testid=extra] summary`), "Additional details (optional)") {
		t.Fatalf("create drawer section: %d", x.Length())
	}
	for _, n := range []string{"asset_price", "down_payment", "down_date", "fee"} {
		if x.Find(`[name=`+n+`]`).Length() != 1 {
			t.Errorf("missing field %s", n)
		}
	}
	f := e.loanForm(url.Values{"name": {"Flat loan"}, "kind": {"home_loan"}, "owner": {sir}, "asset_price": {"50,00,000"}, "down_payment": {"10,00,000"}, "down_date": {"2023-06-01"}, "fee": {"10,000"}})
	if resp, body := e.post("/accounts", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("create = %d\n%s", resp.StatusCode, body)
	}
	e.acc["Flat loan"] = e.accountID("Flat loan")
	if got := e.entries("Flat loan"); len(got) != 3 {
		t.Fatalf("rows = %+v", got)
	}
	// edit: values come back, the header counts them; clearing the fee removes that row
	d, _ = e.page("/accounts/" + string(e.acc["Flat loan"]) + "/edit")
	if d.Find(`input[name=down_date]`).AttrOr("value", "") != "2023-06-01" || d.Find(`input[name=fee]`).AttrOr("value", "") != "10,000" ||
		!strings.Contains(text(d, `details[data-testid=extra] summary`), "· 3 records") {
		t.Errorf("edit drawer: %q", text(d, `details[data-testid=extra] summary`))
	}
	f = e.loanForm(url.Values{"edit": {string(e.acc["Flat loan"])}, "name": {"Flat loan"}, "asset_price": {"50,00,000"}, "down_payment": {"10,00,000"}, "down_date": {"2023-06-01"}, "fee": {""}})
	if resp, body := e.post("/accounts", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit = %d\n%s", resp.StatusCode, body)
	}
	if got := e.entries("Flat loan"); len(got) != 2 {
		t.Fatalf("rows after clearing the fee = %+v", got)
	}
	// errors show next to the field and keep the section open
	f.Set("down_date", "")
	f.Set("fee", "abc")
	resp, body := e.post("/accounts", f)
	d = doc(t, body)
	if resp.StatusCode != 422 || d.Find(`[data-testid=err-down_date]`).Length() != 1 || d.Find(`[data-testid=err-fee]`).Length() != 1 || d.Find(`details[data-testid=extra][open]`).Length() != 1 {
		t.Errorf("errors: %d", resp.StatusCode)
	}
}

func (e *env) accountID(name string) models.ID {
	e.t.Helper()
	rows, err := e.deps.Ledger.ListAccounts(e.t.Context(), e.sirScope(), false)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range rows {
		if r.Name == name {
			return r.ID
		}
	}
	e.t.Fatalf("no account %q", name)
	return ""
}

func TestRecords_T69_03_BuyList(t *testing.T) {
	e := newSeeded(t)
	sir := e.sir.ID
	gold := e.addAccount("Coin gold", "gold", sir, "", "INR")
	e.addAccount("SafeGold", "digital_gold", sir, "", "INR")
	e.addAccount("Reliance", "stock", sir, "Zerodha Coin", "INR")
	d, _ := e.page("/accounts/" + string(gold) + "/edit")
	if x := d.Find(`details[data-testid=extra]`); x.Length() != 1 || x.AttrOr("open", "x") != "x" || text(d, `details[data-testid=extra] summary`) != "Additional details (optional)" {
		t.Fatalf("section: %q", text(d, `details[data-testid=extra] summary`))
	}
	if d.Find(`#acctform details[data-testid=extra]`).Length() != 0 || d.Find(`#acctform form`).Length() != 0 {
		t.Error("the add form must sit outside #acctform")
	}
	if d.Find(`select[name=type]`).Length() != 0 || !strings.Contains(d.Find(`.rec .rh`).Text(), "₹/gm") {
		t.Error("gold: no type select, price per gram label")
	}
	add := url.Values{"date": {"2024-03-10"}, "amount": {"60,000"}, "qty": {"10"}, "price": {"6,000"}}
	resp, body := e.post("/accounts/"+string(gold)+"/entries", add)
	d = doc(t, body)
	if resp.StatusCode != 200 || d.Find(`[data-testid=entry-row]`).Length() != 1 || d.Find(`details[open]`).Length() != 1 ||
		!strings.Contains(text(d, `[data-testid=entry-row]`), "60k") || !strings.Contains(text(d, `[data-testid=entry-row]`), "10-Mar-24") || !strings.Contains(text(d, "summary"), "· 1 record") {
		t.Fatalf("after add: %d %q", resp.StatusCode, text(d, "details"))
	}
	if got := e.entries("Coin gold"); len(got) != 1 || got[0].Quantity != 10000 || got[0].UnitPrice != 600000 {
		t.Fatalf("stored = %+v", got)
	}
	d, _ = e.page("/accounts/" + string(gold) + "/edit")
	if !strings.Contains(text(d, `details[data-testid=extra] summary`), "· 1 record") || strings.Contains(text(d, `details[data-testid=extra] summary`), "records") {
		t.Errorf("header: %q", text(d, `details[data-testid=extra] summary`))
	}
	// a bad amount comes back as an error with what was typed
	resp, body = e.post("/accounts/"+string(gold)+"/entries", url.Values{"date": {"2024-03-10"}, "amount": {""}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-amount]`).Length() != 1 {
		t.Errorf("empty amount = %d", resp.StatusCode)
	}
	resp, body = e.post("/accounts/"+string(gold)+"/entries/"+string(e.entries("Coin gold")[0].ID)+"/delete", url.Values{})
	if resp.StatusCode != 200 || doc(t, body).Find(`[data-testid=entry-row]`).Length() != 0 || len(e.entries("Coin gold")) != 0 {
		t.Errorf("delete = %d", resp.StatusCode)
	}
	// stocks and funds pick buy or sell; labels follow
	d, _ = e.page("/accounts/" + string(e.acc["Reliance"]) + "/edit")
	if d.Find(`select[name=type] option`).Length() != 2 || !strings.Contains(d.Find(`.rec .rh`).Text(), "NAV ₹") {
		t.Error("stock add form")
	}
	d, _ = e.page("/accounts/" + string(e.acc["PPFAS Flexi Cap"]) + "/edit")
	if d.Find(`select[name=type] option`).Length() != 2 {
		t.Error("fund add form")
	}
	// no section for other kinds, nor on create
	for _, n := range []string{"HDFC Salary", "FD1", "Lent to Ramesh"} {
		if d, _ = e.page("/accounts/" + string(e.acc[n]) + "/edit"); d.Find(`details[data-testid=extra]`).Length() != 0 {
			t.Errorf("%s has a section", n)
		}
	}
	for _, k := range []string{"gold", "mutual_fund"} {
		if d, _ = e.page("/accounts/drawer?kind=" + k + "&owner=" + string(sir)); d.Find(`details[data-testid=extra]`).Length() != 0 {
			t.Errorf("create %s has a section", k)
		}
	}
	// the add route is closed to a login's other profiles
	if resp, _ := e.post("/accounts/"+string(e.acc["Home loan"])+"/entries", url.Values{"type": {"buy"}, "date": {"2024-03-10"}, "amount": {"100"}}); resp.StatusCode == 200 {
		t.Error("buy on a loan accepted")
	}
}

func TestRecords_T69_04_NothingElseChanges(t *testing.T) {
	e := newSeeded(t)
	gold := e.addAccount("Coin gold", "gold", e.sir.ID, "", "INR")
	pages := []string{"/", "/accounts", "/reports"} // the Loans page gains its Terms lines, tested in T-69.5
	before := map[string]string{}
	for _, p := range pages {
		_, before[p] = e.page(p)
	}
	e.post("/accounts/"+string(gold)+"/entries", url.Values{"date": {"2024-03-10"}, "amount": {"60,000"}, "qty": {"10"}, "price": {"6,000"}})
	e.post("/accounts", e.loanForm(url.Values{"current": {"29,95,000"}, "edit": {string(e.acc["Home loan"])}, "asset_price": {"50,00,000"}}))
	for _, p := range pages {
		_, after := e.page(p)
		if after != before[p] {
			t.Errorf("%s changed after adding records", p)
		}
	}
}

func TestRecords_T69_05_LoansTerms(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/loans")
	for _, id := range []string{"terms-asset-price", "terms-down-payment", "terms-fee"} {
		if d.Find(`[data-testid=`+id+`]`).Length() != 0 {
			t.Errorf("%s shown without records", id)
		}
	}
	e.post("/accounts", e.loanForm(url.Values{"current": {"29,95,000"}, "edit": {string(e.acc["Home loan"])}, "asset_price": {"50,00,000"}, "down_payment": {"10,00,000"}, "down_date": {"2023-06-01"}, "fee": {"10,000"}}))
	d, _ = e.page("/loans")
	for id, want := range map[string]string{"terms-asset-price": "₹50,00,000", "terms-down-payment": "₹10,00,000 · Jun 2023", "terms-fee": "₹10,000"} {
		if got := text(d, `[data-testid=`+id+`]`); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}
