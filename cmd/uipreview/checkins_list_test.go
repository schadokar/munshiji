package main

import (
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func ciRows(d *goquery.Document) *goquery.Selection { return d.Find(`[data-testid="ci-row"]`) }

func TestCheckinsList(t *testing.T) {
	e := newEnv(t, true)
	d := page(e, "/accounts?tab=history", signedIn(e, "shubham"))
	rows := ciRows(d)
	if rows.Length() != 18 || strings.Contains(d.Text(), "Coming in") {
		t.Fatalf("%d rows, or still a placeholder", rows.Length())
	}
	// newest first, Self before Spouse on the same month
	if got := strings.Join(cells(rows.First()), "|"); !strings.HasPrefix(got, "Nov 2026|Self|30 Nov|₹1,05,059|32%") {
		t.Errorf("first row %q", got)
	}
	if got := cells(rows.Eq(1)); got[1] != "Spouse" || got[2] != "28 Nov" || got[3] != "₹62,100" || got[4] != "58%" {
		t.Errorf("second row %v", got)
	}
	if got := rows.First().Find(`a[data-testid="edit"]`).AttrOr("href", ""); got != "/checkins/ci-self-nov" {
		t.Errorf("edit link %q", got)
	}
	// the May check-in came out negative: flagged, with its amount shown as −
	may := rows.Last()
	if !strings.HasPrefix(txt(may), "May 2026") || may.Find(`[data-testid="warn"]`).Length() != 1 || !strings.Contains(txt(may), "−₹50,000") {
		t.Errorf("May row %q", txt(may))
	}
	if rows.First().Find(`[data-testid="warn"]`).Length() != 0 {
		t.Error("a normal check-in must not be flagged")
	}
	if d.Find(`[data-testid="ci-row"]:contains("Dad")`).Length() != 0 {
		t.Error("archived profile in the list")
	}
}

func TestCheckinsDue(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	due := func(d *goquery.Document) string {
		var out []string
		d.Find(`[data-testid="ci-due"]`).Each(func(_ int, s *goquery.Selection) {
			out = append(out, txt(s.Find("span").First())+"→"+s.Find("a").AttrOr("href", ""))
		})
		return strings.Join(out, ",")
	}
	// December: nobody has checked in yet
	if got := due(page(e, "/accounts?tab=history", c)); got != "Snapshot due · Self→/checkins/new?profile=self,Snapshot due · Spouse→/checkins/new?profile=spouse,Snapshot due · Mom→/checkins/new?profile=mom" {
		t.Errorf("due in Dec: %s", got)
	}
	// in November Self and Spouse have checked in, Mom has not
	e.now = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	if got := due(page(e, "/accounts?tab=history", c)); got != "Snapshot due · Mom→/checkins/new?profile=mom" {
		t.Errorf("due in Nov: %s", got)
	}
	d := page(e, "/accounts?tab=history", c, scopeCookie("self"))
	if due(d) != "" || ciRows(d).Length() != 7 {
		t.Errorf("Self scope: due %q, %d rows", due(d), ciRows(d).Length())
	}
	for _, r := range ciRows(d).Nodes {
		if tx := goquery.NewDocumentFromNode(r).Text(); strings.Contains(tx, "Self") || strings.Contains(tx, "Mom") || strings.Contains(tx, "Spouse") { // no Profile column in a single-profile Scope
			t.Error("another profile's row in Self scope")
		}
	}
	if d := page(e, "/accounts?tab=history", c, scopeCookie("mom")); ciRows(d).Length() != 5 || due(d) == "" {
		t.Errorf("Mom scope: %d rows, due %q", ciRows(d).Length(), due(d))
	}
}
