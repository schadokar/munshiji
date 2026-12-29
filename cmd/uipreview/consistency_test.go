package main

import (
	"strconv"
	"strings"
	"testing"
)

// rupeesOf reads the amount of a panel cell like "₹1,29,400 · 61%" as paise.
func rupeesOf(s string) int64 {
	s, _, _ = strings.Cut(s, " ·")
	neg := strings.HasPrefix(s, "−")
	n, _ := strconv.ParseInt(strings.NewReplacer("−", "", "₹", "", ",", "").Replace(s), 10, 64)
	if neg {
		n = -n
	}
	return n * 100
}

// One fixture source: for each profile and month that has a check-in form, the Dashboard (Money in,
// Money out, and the Invested and Cash left bands) and the check-in's Live panel show the same figures.
func TestOneFixtureSource(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	mon := map[string]string{"2026-09": "Sep", "2026-10": "Oct", "2026-11": "Nov"}
	cases := []struct{ slug, name, key string }{
		{"self", "Self", "2026-09"}, {"self", "Self", "2026-10"}, {"self", "Self", "2026-11"},
		{"spouse", "Spouse", "2026-09"}, {"spouse", "Spouse", "2026-10"}, {"spouse", "Spouse", "2026-11"},
		{"mom", "Mom", "2026-09"}, {"mom", "Mom", "2026-10"},
	}
	for _, tc := range cases {
		id := "ci-" + tc.slug + "-" + strings.ToLower(mon[tc.key])
		if (tc.slug != "mom" || tc.key == "2026-10") && e.do("GET", "/checkins/"+id, nil, c).StatusCode != 200 {
			t.Errorf("%s: no check-in page", id)
		}
	}
	for id, tc := range map[string]struct{ slug, key string }{"ci-self-nov": {"self", "2026-11"}, "ci-spouse-nov": {"spouse", "2026-11"}, "ci-mom-oct": {"mom", "2026-10"}} {
		d := page(e, "/?month="+tc.key, c, scopeCookie(tc.slug))
		var s sankey
		chart(t, d, "sankey-data", &s)
		_, out := flows(s)
		p := page(e, "/checkins/"+id, c)
		for name, got := range map[string][2]int64{
			"money in":  {paise(t, d, "kpi-money-in"), rupeesOf(live(p, "moneyin"))},
			"money out": {paise(t, d, "kpi-money-out"), rupeesOf(live(p, "moneyout"))},
			"invested":  {out["Invested"], rupeesOf(live(p, "invested"))},
			"cash left": {out["Cash left"], rupeesOf(live(p, "cashleft"))},
		} {
			if got[0] != got[1] {
				t.Errorf("%s %s: Dashboard %d, Live panel %d", id, name, got[0], got[1])
			}
		}
	}
}
