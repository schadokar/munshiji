package main

import (
	"strings"
	"testing"
)

// One fixture source: for each profile and month, the Dashboard, Reports, Transactions and (where
// there is a form) the check-in's Live panel show the same Spent figure.
func TestOneFixtureSource(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	mon := map[string]string{"2026-09": "Sep", "2026-10": "Oct", "2026-11": "Nov"}
	label := map[string]string{"2026-09": "Sep 2026", "2026-10": "Oct 2026", "2026-11": "Nov 2026"}
	cases := []struct{ slug, name, key string }{
		{"self", "Self", "2026-09"}, {"self", "Self", "2026-10"}, {"self", "Self", "2026-11"},
		{"spouse", "Spouse", "2026-09"}, {"spouse", "Spouse", "2026-10"}, {"spouse", "Spouse", "2026-11"},
		{"mom", "Mom", "2026-09"}, {"mom", "Mom", "2026-10"},
	}
	for _, tc := range cases {
		sc := scopeCookie(tc.slug)
		dashSpent := page(e, "/?month="+tc.key, c, sc).Find(`[data-testid="kpi-spent"]`).AttrOr("title", "")
		rep := page(e, "/reports?from="+tc.key+"&to="+tc.key, c, sc)
		repSpent := strings.Fields(txt(sumRow(rep, label[tc.key]).Find(`[data-col="spent"]`)))[0]
		tx := page(e, "/transactions?from="+tc.key+"&to="+tc.key, c, sc)
		txSpent := txt(tx.Find(`[data-testid="tx-block"] .txfoot b`).First())
		if dashSpent == "" || dashSpent != repSpent || dashSpent != txSpent {
			t.Errorf("%s %s: dashboard %q, reports %q, transactions %q", tc.name, tc.key, dashSpent, repSpent, txSpent)
		}
		id := "ci-" + tc.slug + "-" + strings.ToLower(mon[tc.key])
		if (tc.slug != "mom" || tc.key == "2026-10") && e.do("GET", "/checkins/"+id, nil, c).StatusCode != 200 {
			t.Errorf("%s: no check-in page", id)
		}
	}
	// the check-in forms that carry full balances agree with the other pages too
	for id, want := range map[string]string{"ci-self-nov": "₹1,05,059", "ci-spouse-nov": "₹62,100", "ci-mom-oct": "₹21,000"} {
		d := page(e, "/checkins/"+id, c)
		if got := live(d, "spent"); got != want {
			t.Errorf("%s: Live panel spent %q, want %q", id, got, want)
		}
	}
	// and the tracked / untracked split of Spouse and Mom, not only Self
	for id, want := range map[string][2]string{"ci-spouse-nov": {"₹26,000", "₹36,100 · 58%"}, "ci-mom-oct": {"₹12,400", "₹8,600 · 41%"}} {
		d := page(e, "/checkins/"+id, c)
		if live(d, "tracked") != want[0] || live(d, "untracked") != want[1] {
			t.Errorf("%s: tracked %q untracked %q", id, live(d, "tracked"), live(d, "untracked"))
		}
	}
}
