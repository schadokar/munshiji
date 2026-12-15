package handlers

import (
	"regexp"
	"strings"
	"testing"
)

// T-39.1: the sprite has one 24x24 symbol per D-075 icon, is served as SVG and stays small.
func TestIcons_T39_01_Sprite(t *testing.T) {
	e := newSeeded(t)
	resp, body := e.get("/static/icons.svg")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/svg+xml") || len(body) > 16*1024 {
		t.Errorf("sprite: %d %q, %d bytes", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}
	if n := len(regexp.MustCompile(`<symbol id="i-[a-z0-9-]+" viewBox="0 0 24 24"`).FindAllString(body, -1)); n != 36 || strings.Count(body, "<symbol") != 36 {
		t.Errorf("symbols = %d, want 36", n)
	}
}

// T-39.2: every pack category has an icon in the sprite; anything else gets tag.
func TestIcons_T39_02_IconOf(t *testing.T) {
	_, sprite := newSeeded(t).get("/static/icons.svg")
	for name, want := range map[string]string{"Travel": "plane", "Dining out": "utensils", "Salary": "briefcase", "Holiday": "tag", "": "tag"} {
		if got := iconOf(name); got != want {
			t.Errorf("iconOf(%q) = %q, want %q", name, got, want)
		}
	}
	if len(categoryIcons) != 20 {
		t.Errorf("pack categories with an icon = %d, want 20", len(categoryIcons))
	}
	for name, id := range categoryIcons {
		if !strings.Contains(sprite, `id="i-`+id+`"`) {
			t.Errorf("%s: no symbol i-%s", name, id)
		}
	}
}

// T-39.3: Transactions rows draw the icon before the category name.
func TestIcons_T39_03_TransactionRows(t *testing.T) {
	d, _ := newSeeded(t).page("/transactions")
	for _, row := range d.Find(`[data-testid=tx-row]`).EachIter() {
		cat := row.Find(".cat")
		want := map[string]string{"Groceries": "shopping-basket", "Dining out": "utensils"}[strings.TrimSpace(cat.Text())]
		if href, _ := cat.Find("svg.ic use").Attr("href"); want == "" || href != "/static/icons.svg#i-"+want {
			t.Errorf("row %q icon = %q", cat.Text(), href)
		}
	}
}

// T-39.4: Settings > Categories shows each icon before the name, tag for a user-added one.
func TestIcons_T39_04_SettingsRows(t *testing.T) {
	e := newSeeded(t)
	e.post("/settings/categories", map[string][]string{"name": {"Holiday"}, "type": {"expense"}})
	d, _ := e.page("/settings/categories")
	got := map[string]string{}
	for _, row := range d.Find(`[data-testid=set-row]`).EachIter() {
		got[row.Find("b").Text()], _ = row.Find("svg.ic use").Attr("href")
	}
	if got["Travel"] != "/static/icons.svg#i-plane" || got["Holiday"] != "/static/icons.svg#i-tag" {
		t.Errorf("expense icons = %v", got)
	}
	d, _ = e.page("/settings/categories?type=income")
	if href, _ := d.Find(`[data-testid=set-row] svg.ic use`).First().Attr("href"); !strings.HasPrefix(href, "/static/icons.svg#i-") {
		t.Errorf("income icon = %q", href)
	}
	d, _ = e.page("/settings/tags")
	if d.Find(`svg.ic`).Length() != 0 {
		t.Error("tags rows must have no icon")
	}
}

// T-40.2: every India pack kind has an icon in the sprite, picked by kind id; anything else gets tag.
func TestIcons_T40_02_KindIconOf(t *testing.T) {
	e := newSeeded(t)
	_, sprite := e.get("/static/icons.svg")
	for id, want := range map[string]string{"savings": "landmark", "credit_card": "credit-card", "home_loan": "house", "money_lent": "hand-coins", "future_kind": "tag", "": "tag"} {
		if got := kindIconOf(id); got != want {
			t.Errorf("kindIconOf(%q) = %q, want %q", id, got, want)
		}
	}
	kinds := e.deps.Market.Pack().Kinds
	if len(kinds) != 18 {
		t.Errorf("pack kinds = %d, want 18", len(kinds))
	}
	for _, k := range kinds {
		id, ok := kindIcons[k.ID]
		if !ok || !strings.Contains(sprite, `id="i-`+id+`"`) {
			t.Errorf("kind %s: icon %q missing from sprite", k.ID, id)
		}
	}
}

// T-40.3: Accounts rows (active, child, archived) draw the kind icon before the kind label.
func TestIcons_T40_03_AccountRows(t *testing.T) {
	e := newSeeded(t)
	e.post("/accounts/"+string(e.acc["Lent to Ramesh"])+"/archive", nil)
	d, _ := e.page("/accounts?archived=1")
	got := map[string]string{}
	for _, row := range d.Find(`[data-testid=acct-row], [data-testid=archived-row]`).EachIter() {
		href, _ := row.Find(".kind svg.ic use").Attr("href")
		got[strings.TrimSpace(row.Find(".kind").Text())] = href
	}
	for label, id := range map[string]string{"Savings account": "landmark", "Credit card": "credit-card", "Mutual fund": "chart-pie", "Money lent": "hand-coins"} {
		if got[label] != "/static/icons.svg#i-"+id {
			t.Errorf("%s icon = %q, want %s (all %v)", label, got[label], id, got)
		}
	}
}

// T-40.4 (server part): check-in account rows show the kind icon before the kind label.
func TestIcons_T40_04_CheckinRows(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	n := 0
	for _, row := range d.Find(`.row:has(input[name^="acc."]) .name`).EachIter() {
		tag := row.Find("span.tag").First()
		if href, _ := tag.Find("svg.ic use").Attr("href"); !strings.HasPrefix(href, "/static/icons.svg#i-") {
			t.Errorf("%q: icon = %q", row.Find("b").Text(), href)
		}
		if strings.TrimSpace(row.Find("b").Text()) == "HDFC Salary" {
			if href, _ := tag.Find("svg.ic use").Attr("href"); href != "/static/icons.svg#i-landmark" {
				t.Errorf("HDFC Salary icon = %q", href)
			}
		}
		n++
	}
	if n == 0 {
		t.Error("no check-in rows")
	}
}
