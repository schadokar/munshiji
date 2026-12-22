package main

import (
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// The switch ships off (D-121); the suite runs with it on and this test turns it off.
func TestMain(m *testing.M) {
	transactionsEnabled = true
	os.Exit(m.Run())
}

func TestSwitchOff_NoTransactions(t *testing.T) {
	transactionsEnabled = false
	t.Cleanup(func() { transactionsEnabled = true })
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/accounts?saved=1", c)
	d.Find("nav a").Each(func(_ int, a *goquery.Selection) {
		if a.AttrOr("href", "") == "/transactions" {
			t.Error("nav still links to /transactions")
		}
	})
	if d.Find("[data-testid=add-tx-btn]").Length() != 0 || !strings.Contains(d.Find("[data-testid=flash]").Text(), "Snapshot saved") {
		t.Error("add-tx button shown or Snapshot saved flash missing")
	}
	if res := e.do("GET", "/transactions", nil, c); res.StatusCode != 404 {
		t.Errorf("/transactions = %d", res.StatusCode)
	}
}
