package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func txPage(t *testing.T, query string, cs ...*http.Cookie) *goquery.Document {
	t.Helper()
	e := newEnv(t, true)
	return page(e, "/transactions"+query, append([]*http.Cookie{signedIn(e, "shubham")}, cs...)...)
}

// blocks returns "Profile Month" per visible block, in page order.
func blocks(d *goquery.Document) []string {
	var out []string
	d.Find(`[data-testid="tx-block"]`).Each(func(_ int, b *goquery.Selection) {
		out = append(out, strings.TrimSpace(b.Find(".month").Text())+" "+strings.TrimSpace(b.Find(".who").Text()))
	})
	return out
}

func rows(b *goquery.Selection) []string {
	var out []string
	b.Find(`[data-testid="tx-row"]`).Each(func(_ int, r *goquery.Selection) {
		var cells []string
		r.Children().Each(func(_ int, c *goquery.Selection) { cells = append(cells, strings.TrimSpace(c.Text())) })
		out = append(out, strings.Join(cells, " "))
	})
	return out
}

func TestTxBlocksNewestFirst(t *testing.T) { // T-01, X-06
	d := txPage(t, "")
	want := "Nov 2026 Self,Nov 2026 Spouse,Oct 2026 Self,Oct 2026 Mom,Oct 2026 Spouse,Sep 2026 Self,Sep 2026 Mom,Sep 2026 Spouse"
	if got := strings.Join(blocks(d), ","); got != want {
		t.Errorf("blocks %s", got)
	}
	if html, _ := d.Html(); strings.Contains(html, "Dad") {
		t.Error("archived Dad's check-in shown in Household")
	}
	nov := d.Find(`[data-testid="tx-block"]`).First()
	r := rows(nov)
	if len(r) != 4 || !strings.Contains(r[0], "Rent HDFC Savings Nov rent ₹35,000") {
		t.Errorf("Self Nov rows %q", r)
	}
	if got := nov.Find("a.edit").AttrOr("href", ""); got != "/checkins/ci-self-nov" {
		t.Errorf("edit link %q", got)
	}
}

func TestTxFooter(t *testing.T) { // T-02
	d := txPage(t, "")
	foot := strings.Join(strings.Fields(d.Find(`[data-testid="tx-block"]`).First().Find(".txfoot").Text()), " ")
	for _, want := range []string{"Spent ₹1,05,059", "tracked ₹59,500", "loan interest ₹17,759", "untracked ₹27,800 · 32%"} {
		if !strings.Contains(foot, want) {
			t.Errorf("footer %q lacks %q", foot, want)
		}
	}
	if d.Find(`[data-testid="tx-block"] .meter i`).Length() != 24 {
		t.Error("each block needs a bar of three parts")
	}
}

func TestTxNoExpenses(t *testing.T) { // T-03
	d := txPage(t, "")
	sep := d.Find(`[data-testid="tx-block"]`).Eq(6) // Mom, September: nothing listed
	if !strings.Contains(sep.Find(".empty").Text(), "No expenses listed. Everything except loan interest is untracked.") {
		t.Errorf("sep: %q", sep.Text())
	}
	if !strings.Contains(sep.Find(".txfoot").Text(), "untracked ₹21,000 · 100%") {
		t.Errorf("foot %q", sep.Find(".txfoot").Text())
	}
}

func TestTxWithdrawals(t *testing.T) { // T-04 (as H), UT-6.2
	d := txPage(t, "?kind=withdrawals")
	if got := strings.Join(blocks(d), ","); got != "Oct 2026 Self" {
		t.Fatalf("blocks %s", got)
	}
	r := rows(d.Find(`[data-testid="tx-block"]`))
	if len(r) != 1 || !strings.Contains(r[0], "SBI FD 2026 → HDFC Savings") || !strings.Contains(r[0], "₹1,50,000") {
		t.Errorf("rows %q", r)
	}
	if d.Find(`button[name=kind][value=withdrawals]`).HasClass("on") == false {
		t.Error("withdrawals switch not marked on")
	}
}

func TestTxFilters(t *testing.T) { // T-05
	if got := strings.Join(blocks(txPage(t, "?category=Rent")), ","); got != "Nov 2026 Self,Oct 2026 Self,Sep 2026 Self" {
		t.Errorf("category: %s", got)
	}
	d := txPage(t, "?category=Rent")
	for _, b := range d.Find(`[data-testid="tx-block"]`).Nodes {
		r := rows(goquery.NewDocumentFromNode(b).Selection)
		if len(r) != 1 || !strings.Contains(r[0], "Rent") {
			t.Errorf("category filter leaves %q", r)
		}
	}
	if got := strings.Join(blocks(txPage(t, "?account=SBI+Savings")), ","); got != "Oct 2026 Mom" {
		t.Errorf("account: %s", got)
	}
	if got := strings.Join(blocks(txPage(t, "?from=2026-10&to=2026-10")), ","); got != "Oct 2026 Self,Oct 2026 Mom,Oct 2026 Spouse" {
		t.Errorf("range: %s", got)
	}
	// default range is the last 3 months, so a narrower "from" drops Sep
	if got := strings.Join(blocks(txPage(t, "?from=2026-10")), ","); strings.Contains(got, "Sep") {
		t.Errorf("from=Oct still shows Sep: %s", got)
	}
	d = txPage(t, "")
	if d.Find(`input[name=from]`).AttrOr("value", "") != "2026-09" || d.Find(`input[name=to]`).AttrOr("value", "") != "2026-12" {
		t.Error("default range should be Sep 2026 to Dec 2026")
	}
}

func TestTxEmptyState(t *testing.T) {
	d := txPage(t, "?category=Health&account=SBI+Savings&from=2026-11")
	if d.Find(`[data-testid="tx-empty"]`).Length() != 1 || len(blocks(d)) != 0 {
		t.Error("expected the empty state and no blocks")
	}
}

func TestTxScope(t *testing.T) { // T-07
	d := txPage(t, "", scopeCookie("spouse"))
	if got := strings.Join(blocks(d), ","); got != "Nov 2026 Spouse,Oct 2026 Spouse,Sep 2026 Spouse" {
		t.Errorf("blocks %s", got)
	}
}

func TestTxReadOnly(t *testing.T) { // UT-6.3
	d := txPage(t, "")
	if d.Find(`.content form[method=post], .content a[href$="/new"]`).Length() != 0 {
		t.Error("page has create/edit controls")
	}
	if d.Find(`.content form[method=get]`).Length() != 1 {
		t.Error("filters are one GET form")
	}
	d.Find(`.content input, .content select`).Each(func(_ int, s *goquery.Selection) {
		if n := s.AttrOr("name", ""); n != "from" && n != "to" && n != "category" && n != "account" {
			t.Errorf("unexpected field %q", n)
		}
	})
}

func TestTxFootersD058(t *testing.T) { // untracked = spent − loan interest − expenses
	d := txPage(t, "")
	want := map[string]string{
		"Nov 2026 Spouse": "Spent ₹62,100 tracked ₹26,000 loan interest — untracked ₹36,100 · 58%",
		"Oct 2026 Self":   "Spent ₹98,400 tracked ₹60,600 loan interest ₹17,930 untracked ₹19,870 · 25%",
		"Oct 2026 Mom":    "Spent ₹21,000 tracked ₹12,400 loan interest — untracked ₹8,600 · 41%",
		"Sep 2026 Self":   "Spent ₹1,00,200 tracked ₹74,800 loan interest ₹18,100 untracked ₹7,300 · 9%",
		"Sep 2026 Mom":    "Spent ₹21,000 tracked ₹0 loan interest — untracked ₹21,000 · 100%",
	}
	d.Find(`[data-testid="tx-block"]`).Each(func(_ int, b *goquery.Selection) {
		key := strings.TrimSpace(b.Find(".month").Text()) + " " + strings.TrimSpace(b.Find(".who").Text())
		if w, ok := want[key]; ok {
			var cells []string
			b.Find(".txfoot").Children().Each(func(_ int, c *goquery.Selection) { cells = append(cells, strings.TrimSpace(c.Text())) })
			got := strings.Join(strings.Fields(strings.Join(cells, " ")), " ")
			if got != w {
				t.Errorf("%s footer %q, want %q", key, got, w)
			}
			delete(want, key)
		}
	})
	if len(want) != 0 {
		t.Errorf("blocks not found: %v", want)
	}
}
