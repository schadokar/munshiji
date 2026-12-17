package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// T-45.8 (server side): "+ Add transaction" saves a dated expense that shows as Pending; the check-in
// form picks it up, keeps its date, and adds new rows dated the check-in date.
func TestTransactions_T45_08_AddPendingAndCheckinForm(t *testing.T) {
	e := newSeeded(t)
	ctx := t.Context()
	hdfc := string(e.acc["HDFC Salary"])

	d, _ := e.page("/transactions/drawer")
	if d.Find(`input[name=on]`).AttrOr("value", "") != "2027-03-10" || d.Find(`input[name=on]`).AttrOr("data-pick", "") != "date" {
		t.Errorf("drawer date = %q", d.Find(`input[name=on]`).AttrOr("value", ""))
	}
	add := url.Values{"owner": {string(e.sir.ID)}, "kind": {"expense"}, "on": {"2027-03-10"}, "from": {hdfc}, "cat": {"Groceries"}, "amount": {"1,200"}, "note": {"milk"}}
	resp, _ := e.post("/transactions", add)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/transactions?saved=tx" {
		t.Fatalf("add = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	d, _ = e.page("/transactions?saved=tx")
	if !strings.Contains(text(d, `[data-testid=flash]`), "Transaction saved") || text(d, `[data-testid=pending]`) != "Pending" {
		t.Errorf("page: flash %q, marker %q", text(d, `[data-testid=flash]`), text(d, `[data-testid=pending]`))
	}
	if row := d.Find(`[data-testid=tx-row]`).First(); !strings.Contains(row.Text(), "₹1,200") || !strings.Contains(row.Text(), "10 Mar") {
		t.Errorf("first row = %q", row.Text())
	}
	// a rule broken in the drawer comes back as a message, not a save
	add.Set("cat", "Salary")
	if resp, body := e.post("/transactions", add); resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "expense category") {
		t.Errorf("bad category = %d", resp.StatusCode)
	}

	// the new check-in form lists it, dated; a typed row is dated the check-in date
	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	id := d.Find(`input[name="exp.0.id"]`).AttrOr("value", "")
	if id == "" || d.Find(`input[name="exp.0.on"]`).AttrOr("value", "") != "2027-03-10" || d.Find(`input[name=tx_shown]`).AttrOr("value", "") != id {
		t.Fatalf("form rows: id %q", id)
	}
	f := e.febForm()
	f.Set("date", "2027-03-31")
	f.Set("tx_shown", id)
	for k, v := range map[string]string{"exp.0.id": id, "exp.0.on": "2027-03-10", "exp.0.acc": hdfc, "exp.0.cat": "Groceries", "exp.0.val": "1,200",
		"exp.1.acc": hdfc, "exp.1.cat": "Rent", "exp.1.val": "8,000"} {
		f.Set(k, v)
	}
	if resp, _ := e.post("/checkins", f); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save = %d", resp.StatusCode)
	}
	list, _ := e.deps.Checkins.List(ctx, e.sirScope(), "2027-03-01", "2027-03-31")
	if len(list) != 1 || len(list[0].Transactions) != 2 || list[0].Figures.Tracked.Minor != rupees(9200) {
		t.Fatalf("march = %+v", list)
	}
	dates := map[string]bool{}
	for _, tx := range list[0].Transactions {
		dates[tx.OccurredOn] = true
	}
	if !dates["2027-03-10"] || !dates["2027-03-31"] {
		t.Errorf("dates = %v", dates)
	}

	// editing it: the stored row is listed with its id; dropping the row (still in tx_shown) deletes only that one
	d, _ = e.page("/checkins/" + string(list[0].ID))
	if d.Find(`input[name=tx_shown]`).AttrOr("value", "") == "" || d.Find(`input[name$=".id"]`).Length() != 2 {
		t.Fatalf("edit form lacks the stored rows")
	}
	shown := d.Find(`input[name=tx_shown]`).AttrOr("value", "")
	edit := e.febForm()
	edit.Set("date", "2027-03-31")
	edit.Set("edit", string(list[0].ID))
	edit.Set("tx_shown", shown)
	for _, tx := range list[0].Transactions {
		if tx.OccurredOn == "2027-03-10" {
			edit.Set("exp.0.id", string(tx.ID))
			edit.Set("exp.0.on", tx.OccurredOn)
			edit.Set("exp.0.acc", hdfc)
			edit.Set("exp.0.cat", "Groceries")
			edit.Set("exp.0.val", "1,200")
		}
	}
	edit.Del("exp.1.acc")
	edit.Del("exp.1.cat")
	edit.Del("exp.1.val")
	if resp, _ := e.post("/checkins", edit); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("edit = %d", resp.StatusCode)
	}
	all, _ := e.deps.Checkins.Transactions(ctx, e.sirScope())
	var march int
	for _, tx := range all {
		if tx.OccurredOn >= "2027-03-01" {
			march++
		}
	}
	if march != 1 {
		t.Errorf("transactions in March after removing one row = %d", march)
	}
}

// Final touches: the top-bar "+ Add transaction" is on every page, the drawer lives in the shell,
// and a save returns to the page it was opened from (only to a local path).
func TestTopBarAddTransaction(t *testing.T) {
	e := newSeeded(t)
	for _, path := range []string{"/", "/accounts", "/loans", "/goals", "/reports", "/checkins", "/settings"} {
		d, _ := e.page(path)
		if got := d.Find(`[data-testid=add-tx-btn]`).AttrOr("hx-get", ""); !strings.HasPrefix(got, "/transactions/drawer?next="+url.QueryEscape(path)) {
			t.Errorf("%s: add button hx-get = %q", path, got)
		}
		if d.Find(`#drawer #drawer-body`).Length() != 1 || d.Find(`#scrim`).Length() != 1 {
			t.Errorf("%s: no drawer in the shell", path)
		}
	}
	if d, _ := e.page("/transactions/drawer?next=/loans"); d.Find(`input[name=next]`).AttrOr("value", "") != "/loans" {
		t.Error("drawer drops next")
	}
	add := url.Values{"owner": {string(e.sir.ID)}, "kind": {"expense"}, "on": {"2027-03-10"}, "from": {string(e.acc["HDFC Salary"])}, "cat": {"Groceries"}, "amount": {"1,200"}}
	for next, want := range map[string]string{"/accounts": "/accounts?saved=tx", "/loans?x=1": "/loans?x=1&saved=tx", "//evil.com": "/transactions?saved=tx", `/\\evil.com`: "/transactions?saved=tx", "https://evil.com": "/transactions?saved=tx", "/\t/evil.com": "/transactions?saved=tx", "": "/transactions?saved=tx"} {
		add.Set("next", next)
		if resp, _ := e.post("/transactions", add); resp.Header.Get("Location") != want {
			t.Errorf("next %q -> %q, want %q", next, resp.Header.Get("Location"), want)
		}
	}
	if d, _ := e.page("/accounts?saved=tx"); text(d, `[data-testid=flash]`) != "Transaction saved." {
		t.Error("no flash on the page the save returned to")
	}
}
