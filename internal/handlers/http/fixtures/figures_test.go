package fixtures

import "testing"

// The expense rows of every check-in must add up to its tracked figure, whichever page shows them.
func TestExpenseRowsAddUp(t *testing.T) {
	for key, m := range figures {
		for slug, f := range m {
			var sum int64
			for _, r := range expenseRows(slug, key, f.tr) {
				sum += r.rupees
			}
			if sum != f.tr {
				t.Errorf("%s %s: rows add up to %d, tracked is %d", slug, key, sum, f.tr)
			}
		}
	}
}

// Household figures of design/ui-07-reports.html are the sum of the profiles present.
func TestHouseholdRowsMatchDesign(t *testing.T) {
	want := map[string]fig{
		"2026-06": {318000, 98000, 78000, 0, 0, 72500, 0},
		"2026-08": {326000, 112000, 48900, 19676, 222424, 72500, 0},
		"2026-10": {339000, 121400, 63800, 17930, 24170, 72500, 150000},
		"2026-11": {331200, 85500, 63900, 17759, 24341, 87500, 0},
	}
	for key, w := range want {
		var h fig
		for _, f := range figures[key] {
			h = fig{h.inc + f.inc, h.tr + f.tr, h.un + f.un, h.li + f.li, h.pr + f.pr, h.inv + f.inv, h.wd + f.wd}
		}
		if h != w {
			t.Errorf("%s: household %+v, want %+v", key, h, w)
		}
	}
}
