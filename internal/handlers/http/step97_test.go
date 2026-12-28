package handlers

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/schadokar/munshiji/internal/models"
	"github.com/schadokar/munshiji/internal/usecase/ledger"
)

func (e *env) account(id models.ID) models.Account {
	e.t.Helper()
	a, err := e.deps.Ledger.GetAccount(e.t.Context(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// Step 97 (D-143): Class select in the account drawer.

func classOptions(e *env, path string) (opts []string, selected string, found bool) {
	d, _ := e.page(path)
	sel := d.Find(`select[name=asset_class]`)
	sel.Find("option").Each(func(_ int, o *goquery.Selection) {
		opts = append(opts, o.AttrOr("value", "")+"="+strings.TrimSpace(o.Text()))
	})
	return opts, sel.Find("option[selected]").AttrOr("value", ""), sel.Length() == 1
}

// T-97.1: the select shows for fund, stock and NPS only; Auto names the resolved class.
func TestAssetClass_T97_01_Select(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	opts, _, ok := classOptions(e, "/accounts/drawer?kind=nps&owner="+sir)
	if !ok || strings.Join(opts, "|") != "=Auto|equity=Equity|intl_equity=International equity|debt=Debt|gold=Gold|cash=Cash" {
		t.Errorf("add NPS options = %v", opts)
	}
	for _, kind := range []string{"mutual_fund", "stock"} {
		if _, _, ok := classOptions(e, "/accounts/drawer?kind="+kind+"&owner="+sir); !ok {
			t.Errorf("%s drawer has no Class select", kind)
		}
	}
	for _, kind := range []string{"savings", "fixed_deposit", "gold", "home_loan"} {
		if _, _, ok := classOptions(e, "/accounts/drawer?kind="+kind+"&owner="+sir); ok {
			t.Errorf("%s drawer has a Class select", kind)
		}
	}
	nps := e.addAccount("NPS", "nps", e.sir.ID, "", "")
	if opts, _, _ = classOptions(e, "/accounts/"+string(nps)+"/edit"); opts[0] != "=Auto · Unclassified" {
		t.Errorf("NPS auto = %q", opts[0])
	}
	// a fund whose scheme type is debt resolves to Debt
	_, body := e.post("/catalogue/items", url.Values{"type": {"mf"}, "name": {"Liquid Fund"}})
	id := doc(t, body).Find("#catalogue_id").AttrOr("value", "")
	if _, err := e.db.Exec(`UPDATE catalogue_items SET scheme_type = 'debt' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	fund, err := e.deps.Ledger.CreateAccount(t.Context(), ledger.CreateAccountInput{ProfileID: e.sir.ID, Name: "Liquid", Kind: "mutual_fund", ParentID: e.acc["Zerodha Coin"], CatalogueItemID: id})
	if err != nil {
		t.Fatal(err)
	}
	if opts, _, _ = classOptions(e, "/accounts/"+string(fund.ID)+"/edit"); opts[0] != "=Auto · Debt" {
		t.Errorf("fund auto = %q", opts[0])
	}
	for _, name := range []string{"HDFC Salary", "FD1", "Home loan"} {
		if _, _, ok := classOptions(e, "/accounts/"+string(e.acc[name])+"/edit"); ok {
			t.Errorf("%s edit drawer has a Class select", name)
		}
	}
}

// T-97.2: a class saves as one 100% row, Auto clears it, a crafted class on another kind is refused with no row.
func TestAssetClass_T97_02_Save(t *testing.T) {
	e := newSeeded(t)
	nps := e.addAccount("NPS", "nps", e.sir.ID, "", "")
	save := func(id models.ID, class string) *http.Response {
		resp, _ := e.post("/accounts", url.Values{"edit": {string(id)}, "name": {e.account(id).Name}, "current": {"50,000"}, "invested": {"40,000"}, "asset_class": {class}})
		return resp
	}
	if r := save(nps, "equity"); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("set equity = %d", r.StatusCode)
	}
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(nps)); o != "equity" {
		t.Errorf("override = %q", o)
	}
	if _, sel, _ := classOptions(e, "/accounts/"+string(nps)+"/edit"); sel != "equity" {
		t.Errorf("drawer preselects %q", sel)
	}
	if r := save(nps, ""); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("auto = %d", r.StatusCode)
	}
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(nps)); o != "" {
		t.Errorf("override after Auto = %q", o)
	}
	if r := save(e.acc["FD1"], "equity"); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("FD with crafted class = %d", r.StatusCode)
	}
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(e.acc["FD1"])); o != "" {
		t.Errorf("FD got a row: %q", o)
	}
	if r := save(nps, "bonds"); r.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("unknown class = %d", r.StatusCode)
	}
	// add with a class
	resp, _ := e.post("/accounts", url.Values{"kind": {"nps"}, "owner": {string(e.sir.ID)}, "name": {"NPS 2"}, "current": {"10,000"}, "invested": {"8,000"}, "asset_class": {"debt"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("add = %d", resp.StatusCode)
	}
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(e.accountID("NPS 2"))); o != "debt" {
		t.Errorf("added override = %q", o)
	}
}

// T-97.3: changing only the class writes no snapshot value.
func TestAssetClass_T97_03_NoSnapshot(t *testing.T) {
	e := newSeeded(t)
	nps := e.addAccount("NPS", "nps", e.sir.ID, "", "")
	form := url.Values{"edit": {string(nps)}, "name": {"NPS"}, "current": {"50,000"}, "invested": {"40,000"}}
	e.post("/accounts", form)
	before, _ := e.deps.Checkins.LatestCheckin(t.Context(), e.sir.ID)
	e.clk.Advance(48 * time.Hour) // a later day, so a rewrite would show
	form.Set("asset_class", "equity")
	if resp, _ := e.post("/accounts", form); resp.StatusCode != http.StatusSeeOther {
		t.Fatal(resp.StatusCode)
	}
	after, _ := e.deps.Checkins.LatestCheckin(t.Context(), e.sir.ID)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("snapshot changed:\n%+v\n%+v", before, after)
	}
}

// T-97.4 (HTTP level; the e2e on the Dashboard card comes with step 98): NPS set to Equity moves its value from Unclassified.
func TestAssetClass_T97_04_Distribution(t *testing.T) {
	e := newSeeded(t)
	nps := e.addAccount("NPS", "nps", e.sir.ID, "", "")
	form := url.Values{"edit": {string(nps)}, "name": {"NPS"}, "current": {"50,000"}, "invested": {"40,000"}}
	e.post("/accounts", form)
	slices := func() map[string]int64 {
		d, err := e.deps.AssetMix.Distribution(t.Context(), e.sirScope())
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]int64{}
		for _, s := range d.Slices {
			m[s.Class] = s.Total
		}
		return m
	}
	before := slices()
	form.Set("asset_class", "equity")
	e.post("/accounts", form)
	after := slices()
	if after["equity"]-before["equity"] != rupees(50000) || before["unclassified"]-after["unclassified"] != rupees(50000) {
		t.Errorf("before %v after %v", before, after)
	}
}

// Review: an edit that omits asset_class keeps the override; an empty one clears it.
func TestAssetClass_ClearOnlyWhenPosted(t *testing.T) {
	e := newSeeded(t)
	nps := e.addAccount("NPS", "nps", e.sir.ID, "", "")
	form := url.Values{"edit": {string(nps)}, "name": {"NPS"}, "current": {"50,000"}, "invested": {"40,000"}, "asset_class": {"equity"}}
	e.post("/accounts", form)
	form.Del("asset_class")
	e.post("/accounts", form)
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(nps)); o != "equity" {
		t.Errorf("absent field changed the override to %q", o)
	}
	form.Set("asset_class", "")
	e.post("/accounts", form)
	if o, _, _ := e.deps.AssetMix.Class(t.Context(), e.account(nps)); o != "" {
		t.Errorf("empty field left %q", o)
	}
}
