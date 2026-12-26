package handlers

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

// The switch ships off (D-121); the suite runs with it on (T-61.7) and these tests turn it off.
func TestMain(m *testing.M) {
	transactionsEnabled = true
	os.Exit(m.Run())
}

func txOff(t *testing.T) {
	transactionsEnabled = false
	t.Cleanup(func() { transactionsEnabled = true })
}

// T-61.1, T-61.2, T-61.6: nothing of transactions shows or answers.
func TestSwitchOff_T61_1_2_6_NoTransactionsUI(t *testing.T) {
	txOff(t)
	e := newSeeded(t)
	for _, p := range []string{"/", "/accounts", "/reports", "/settings/backup", "/settings/profiles"} {
		d, body := e.page(p)
		if d.Find(`nav a[href="/transactions"]`).Length() != 0 || d.Find(`[data-testid=add-tx-btn]`).Length() != 0 {
			t.Errorf("%s still links to transactions", p)
		}
		if strings.Contains(body, "matched to any transaction") || strings.Contains(body, "tracked / untracked") || strings.Contains(body, "Export CSV") {
			t.Errorf("%s still shows tracked or export", p)
		}
	}
	for _, p := range []string{"/transactions", "/transactions/new", "/transactions/drawer"} {
		if resp, _ := e.get(p); resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, resp.StatusCode)
		}
	}
}

// T-61.3: the check-in form has no Expenses or Withdrawals.
func TestSwitchOff_T61_3_CheckinFormHasNoTx(t *testing.T) {
	txOff(t)
	e := newSeeded(t)
	for _, p := range []string{"/checkins/new?profile=" + string(e.sir.ID), "/checkins/" + string(e.feb.ID)} {
		d, _ := e.page(p)
		if d.Find(`#s5`).Length() != 0 || d.Find(`input[name^="exp."], input[name^="wd."], input[name=tx_shown]`).Length() != 0 {
			t.Errorf("%s has transaction inputs", p)
		}
	}
}

// T-61.4, T-61.5: an edit ignores posted tx fields and keeps the saved rows, then lands on Snapshot saved.
func TestSwitchOff_T61_4_5_EditKeepsRowsAndFlash(t *testing.T) {
	txOff(t)
	e := newSeeded(t)
	f := e.febForm() // still posts exp.* and no tx_shown, as a stale form would
	f.Set("edit", string(e.feb.ID))
	f.Set("exp.2.acc", string(e.acc["HDFC Salary"]))
	f.Set("exp.2.cat", "Rent")
	f.Set("exp.2.val", "8,000")
	resp, _ := e.post("/checkins", f)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/accounts?saved=1" {
		t.Fatalf("save = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	list, _ := e.deps.Checkins.List(t.Context(), e.sirScope(), "2027-02-01", "2027-02-28")
	if len(list) != 1 || len(list[0].Transactions) != 2 || list[0].Figures.Tracked.Minor != rupees(17000) {
		t.Errorf("feb rows after edit = %+v", list)
	}
	if d, _ := e.page("/accounts?saved=1"); text(d, `[data-testid=flash]`) != "Snapshot saved." {
		t.Errorf("flash = %q", text(d, `[data-testid=flash]`))
	}
}

// T-84.2: the scope menu marks exactly one entry, the one in the pill; switching moves the mark.
func TestScopeMenu_T84_2_CurrentTicked(t *testing.T) {
	e := newSeeded(t)
	check := func(want string) {
		t.Helper()
		d, _ := e.page("/")
		cur := d.Find(`[data-testid=scope-menu] a[aria-current]`)
		pill := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(d.Find(`[data-testid=scope-current]`).Text()), "▾"))
		if cur.Length() != 1 || !strings.HasPrefix(strings.TrimSpace(cur.Text()), want) || pill != want || cur.Find(".tick").Text() != "✓" {
			t.Errorf("want one ticked %q matching the pill %q, got %d: %q", want, pill, cur.Length(), cur.Text())
		}
	}
	check("Household")
	e.get("/scope?to=" + string(e.sir.ID))
	check(e.sir.Name)
}
