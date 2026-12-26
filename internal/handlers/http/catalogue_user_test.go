package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// T-87.6: a stock is added from the empty search, picked and saved under a brokerage.
func TestCatalogue_T87_6_AddStock(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	_, body := e.get("/catalogue/search?type=stock&q=Tata+Motors")
	if !strings.Contains(body, `+ Add "Tata Motors"`) {
		t.Fatalf("empty state = %s", body)
	}
	resp, body := e.post("/catalogue/items", url.Values{"type": {"stock"}, "name": {"Tata Motors"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `id="catalogue_id"`) || !strings.Contains(body, "✓ Tata Motors") {
		t.Fatalf("add = %d %s", resp.StatusCode, body)
	}
	id := doc(t, body).Find("#catalogue_id").AttrOr("value", "")
	if !strings.HasPrefix(id, "in:stock:u-") {
		t.Fatalf("id = %q", id)
	}
	resp, body = e.post("/catalogue/items", url.Values{"type": {"stock"}, "name": {"tata motors"}})
	if resp.StatusCode != 422 || !strings.Contains(body, "already in the list") {
		t.Errorf("duplicate = %d %s", resp.StatusCode, body)
	}
	resp, _ = e.post("/accounts", url.Values{"kind": {"stock"}, "owner": {sir}, "parent": {string(e.acc["Zerodha Coin"])},
		"catalogue_id": {id}, "current": {"50,000"}, "invested": {"40,000"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	rows, _ := e.deps.Ledger.ListAccounts(t.Context(), e.sirScope(), false)
	found := false
	for _, r := range rows {
		if r.Name == "Tata Motors" && r.CatalogueItemID == id {
			found = !r.Unlinked
		}
	}
	if !found {
		t.Error("stock account not saved as a linked Tata Motors")
	}
	if resp, _ = e.post("/accounts", url.Values{"kind": {"savings"}, "owner": {sir}, "current": {"1,000"}}); resp.StatusCode != 422 {
		t.Errorf("no name and no pick = %d", resp.StatusCode)
	}
}

// T-87.7: no Name field for catalogue kinds; search and Nickname instead.
func TestAccountDrawer_T87_7_NoNameForCatalogueKinds(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	for _, kind := range []string{"savings", "brokerage", "mutual_fund", "stock"} {
		d, _ := e.page("/accounts/drawer?kind=" + kind + "&owner=" + sir)
		if d.Find(`input[name=q]`).Length() != 1 || d.Find(`input[name=name]`).Length() != 1 || d.Find(`input#name`).Length() != 0 ||
			!strings.Contains(d.Find(`input[name=name]`).Parent().Text(), "Nickname") {
			t.Errorf("%s add: want search + Nickname only", kind)
		}
	}
	for _, kind := range []string{"fixed_deposit", "home_loan"} {
		d, _ := e.page("/accounts/drawer?kind=" + kind + "&owner=" + sir)
		if d.Find(`input#name`).Length() != 1 || d.Find(`input[name=q]`).Length() != 0 {
			t.Errorf("%s: want Name and no search", kind)
		}
	}
	// edit a linked account: search prefilled with the item, nickname empty when it equals the item name
	resp, _ := e.post("/accounts", url.Values{"kind": {"savings"}, "owner": {sir}, "catalogue_id": {"in:bank:HDFC"}, "current": {"8,000"}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	rows, _ := e.deps.Ledger.ListAccounts(t.Context(), e.sirScope(), false)
	var id string
	for _, r := range rows {
		if r.CatalogueItemID == "in:bank:HDFC" {
			id = string(r.ID)
		}
	}
	d, _ := e.page("/accounts/" + id + "/edit")
	if d.Find(`input[name=q]`).AttrOr("value", "") != "HDFC Bank" || d.Find(`#catalogue_id`).AttrOr("value", "") != "in:bank:HDFC" ||
		d.Find(`input[name=name]`).AttrOr("value", "x") != "" || d.Find(`input#name`).Length() != 0 {
		t.Error("linked edit not prefilled as expected")
	}
	// an old unlinked account keeps its Name field, and saves unchanged
	d, _ = e.page("/accounts/" + string(e.acc["HDFC Salary"]) + "/edit")
	if d.Find(`input#name`).AttrOr("value", "") != "HDFC Salary" {
		t.Error("unlinked edit lost its Name")
	}
}

// The drawer (pick=1) needs a pick; a plain post with a name (importer path) stays unlinked.
func TestAccountSave_T87_PickRequiredFromDrawer(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	count := func(name string) (n int) {
		rows, _ := e.deps.Ledger.ListAccounts(t.Context(), e.sirScope(), false)
		for _, r := range rows {
			if r.Name == name {
				n++
			}
		}
		return n
	}
	resp, body := e.post("/accounts", url.Values{"kind": {"savings"}, "owner": {sir}, "name": {"Zeta Salary"}, "pick": {"1"}, "current": {"8,000"}})
	if resp.StatusCode != 422 || doc(t, body).Find(`[data-testid=err-catalogue_id]`).Length() != 1 || count("Zeta Salary") != 0 {
		t.Errorf("drawer without a pick = %d", resp.StatusCode)
	}
	resp, _ = e.post("/accounts", url.Values{"kind": {"savings"}, "owner": {sir}, "name": {"Zeta Salary"}, "current": {"8,000"}})
	if resp.StatusCode != http.StatusSeeOther || count("Zeta Salary") != 1 {
		t.Errorf("name without pick = %d", resp.StatusCode)
	}
}
