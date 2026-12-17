package handlers

import (
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// T-39.1: the sprite has one 24x24 symbol per D-075, D-076 and D-077 icon (plus the menu burger), is served as SVG and stays small.
func TestIcons_T39_01_Sprite(t *testing.T) {
	e := newSeeded(t)
	resp, body := e.get("/static/icons.svg")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/svg+xml") || len(body) > 24*1024 {
		t.Errorf("sprite: %d %q, %d bytes", resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
	}
	if n := len(regexp.MustCompile(`<symbol id="i-[a-z0-9-]+" viewBox="0 0 24 24"`).FindAllString(body, -1)); n != 59 || strings.Count(body, "<symbol") != 59 {
		t.Errorf("symbols = %d, want 59", n)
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
	if d.Find(`.srow svg.ic`).Length() != 0 {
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
	if len(kinds) != 19 {
		t.Errorf("pack kinds = %d, want 19", len(kinds))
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

func hrefOf(s *goquery.Selection) string { h, _ := s.Find("svg.ic use").First().Attr("href"); return h }

// T-41.1: every icon id any page uses exists in the sprite.
func TestIcons_T41_01_AllUsedExist(t *testing.T) {
	e := newSeeded(t)
	e.emergencyGoal()
	_, sprite := e.get("/static/icons.svg")
	re := regexp.MustCompile(`/static/icons\.svg#i-([a-z0-9-]+)`)
	used := 0
	for _, p := range []string{"/", "/checkins", "/accounts", "/transactions", "/loans", "/goals", "/commitments", "/reports", "/settings/profiles",
		"/settings/tags", "/settings/categories", "/settings/market", "/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31"} {
		_, body := e.get(p)
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			used++
			if !strings.Contains(sprite, `id="i-`+m[1]+`"`) {
				t.Errorf("%s uses missing icon %s", p, m[1])
			}
		}
	}
	if used < 50 {
		t.Errorf("only %d icon uses found", used)
	}
}

// T-41.2: each sidebar link holds its D-077 icon (plus the menu burger) before the label.
func TestIcons_T41_02_Nav(t *testing.T) {
	d, _ := newSeeded(t).page("/")
	want := map[string]string{"/": "layout-dashboard", "/checkins": "clipboard-check", "/accounts": "landmark", "/transactions": "arrow-left-right",
		"/loans": "badge-indian-rupee", "/goals": "target", "/commitments": "repeat", "/reports": "chart-column", "/settings": "settings"}
	links := d.Find("nav.nav a")
	if links.Length() != 9 {
		t.Fatalf("nav links = %d", links.Length())
	}
	for _, a := range links.EachIter() {
		href := a.AttrOr("href", "")
		if got := hrefOf(a); got != "/static/icons.svg#i-"+want[href] {
			t.Errorf("%s icon = %q, want %s", href, got, want[href])
		}
	}
}

// T-41.3: the six KPI cards keep their colour square and gain an icon; chart cards have title icons.
func TestIcons_T41_03_Dashboard(t *testing.T) {
	e := newSeeded(t)
	e.emergencyGoal()
	d, _ := e.page("/?month=2027-02")
	want := map[string]string{"Net worth": "scale", "Assets": "wallet", "Liabilities": "trending-down", "Income": "arrow-down-to-line",
		"Spent": "arrow-up-from-line", "Savings rate": "piggy-bank"}
	n := 0
	for _, k := range d.Find(".kpi").EachIter() {
		l := k.Find(".label")
		label := strings.TrimSpace(l.Text())
		if label == "" || want[label] == "" {
			continue
		}
		n++
		if l.Find("i.sq").Length() != 1 || hrefOf(l) != "/static/icons.svg#i-"+want[label] {
			t.Errorf("%s: squares %d, icon %q", label, l.Find("i.sq").Length(), hrefOf(l))
		}
	}
	if n != 6 {
		t.Errorf("KPI cards with icons = %d, want 6", n)
	}
	for title, id := range map[string]string{"Where the money went": "funnel", "Net worth trend (12 months)": "chart-line", "Goals": "target"} {
		h := d.Find("h3").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.TrimSpace(s.Text()) == title })
		if hrefOf(h) != "/static/icons.svg#i-"+id {
			t.Errorf("%q title icon = %q, want %s", title, hrefOf(h), id)
		}
	}
	if d.Find(`[data-testid=goal] svg.ic`).Length() != 0 {
		t.Error("dashboard goals must have no icon; only the Goals title has one")
	}
}

// T-41.4: account group headers (Accounts page and check-in) and the six check-in section headers show icons.
func TestIcons_T41_04_Groups(t *testing.T) {
	e := newSeeded(t)
	groups := map[string]string{"Cash & bank": "landmark", "Brokerages": "chart-line", "Investments": "sprout", "Money lent": "hand-coins",
		"Credit cards": "credit-card", "Loans": "badge-indian-rupee"}
	d, _ := e.page("/accounts")
	seen := 0
	for _, g := range d.Find(".arow.grp").EachIter() {
		title := strings.TrimSpace(g.Find("b").Text())
		seen++
		if hrefOf(g) != "/static/icons.svg#i-"+groups[title] {
			t.Errorf("accounts group %q icon = %q", title, hrefOf(g))
		}
	}
	if seen < 5 {
		t.Errorf("account groups = %d", seen)
	}
	d, _ = e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	seen = 0
	for _, g := range d.Find(".group").EachIter() {
		title := strings.TrimSpace(g.Find("b").Text())
		seen++
		if hrefOf(g) != "/static/icons.svg#i-"+groups[title] {
			t.Errorf("check-in group %q icon = %q", title, hrefOf(g))
		}
	}
	if seen < 5 {
		t.Errorf("check-in groups = %d", seen)
	}
	secs := map[string]string{"s1": "wallet", "s2": "trending-down", "s3": "arrow-down-to-line", "s4": "piggy-bank", "s5": "receipt", "s6": "globe"}
	for id, icon := range secs {
		s := d.Find("#" + id + " > header")
		if s.Length() == 0 {
			continue // FX section only appears with a foreign-currency account
		}
		if hrefOf(s) != "/static/icons.svg#i-"+icon || s.Find(".n").Text() != id[1:] {
			t.Errorf("%s: icon %q number %q", id, hrefOf(s), s.Find(".n").Text())
		}
	}
	if d.Find("#s1 > header").Length() != 1 || d.Find("#s5 > header").Length() != 1 {
		t.Error("check-in sections missing")
	}
}

// T-41.5: goals have no icon (only headings do); the Settings menu and the Loans list show their icons.
func TestIcons_T41_05_GoalsSettingsLoans(t *testing.T) {
	e := newSeeded(t)
	g := e.emergencyGoal()
	d, _ := e.page("/goals")
	if d.Find(`[data-testid=goal-card] svg.ic`).Length() != 0 {
		t.Error("goal cards must have no icon")
	}
	e.post("/goals/"+string(g.ID)+"/archive", nil)
	d, _ = e.page("/goals?archived=1")
	if d.Find(`[data-testid=archived-goal] svg.ic`).Length() != 0 {
		t.Error("archived goals must have no icon")
	}
	d, _ = e.page("/settings/profiles")
	want := map[string]string{"mylogin": "user-round", "profiles": "users", "tags": "tag", "categories": "shapes", "logins": "key-round",
		"backup": "database-backup", "market": "globe"}
	for _, a := range d.Find(".setnav a").EachIter() {
		if k := a.AttrOr("data-key", ""); hrefOf(a) != "/static/icons.svg#i-"+want[k] {
			t.Errorf("settings %s icon = %q", k, hrefOf(a))
		}
	}
	d, _ = e.page("/loans")
	if hrefOf(d.Find(`[data-testid=loan-item] .t`)) != "/static/icons.svg#i-house" {
		t.Errorf("Home loan icon = %q", hrefOf(d.Find(`[data-testid=loan-item] .t`)))
	}
}

// T-44.1: the sprite has the info symbol.
func TestInfo_T44_01_Sprite(t *testing.T) {
	_, body := newSeeded(t).get("/static/icons.svg")
	if !strings.Contains(body, `id="i-info"`) {
		t.Error("no i-info symbol")
	}
}

// T-44.2: each section header holds one info button wired to a unique tooltip.
func TestInfo_T44_02_Buttons(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	names := map[string]string{"s1": "Assets", "s2": "Liabilities", "s3": "Income", "s4": "Contributions", "s5": "Expenses", "s6": "FX rates"}
	seen := map[string]bool{}
	for id, name := range names {
		h := d.Find("#" + id + " > header")
		if h.Length() == 0 {
			continue // FX section only with a foreign-currency account
		}
		b := h.Find("button.info")
		tip := b.AttrOr("aria-describedby", "")
		if b.Length() != 1 || b.AttrOr("aria-label", "") != "About "+name || b.AttrOr("aria-expanded", "") != "false" ||
			d.Find("#"+tip+`[role=tooltip]`).Length() != 1 || seen[tip] {
			t.Errorf("%s: buttons %d, label %q, tip %q", id, b.Length(), b.AttrOr("aria-label", ""), tip)
		}
		seen[tip] = true
	}
	if len(seen) < 5 {
		t.Errorf("section infos = %d", len(seen))
	}
}

// T-44.3: the tooltip text follows D-081.
func TestInfo_T44_03_Text(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	tip := func(sec string) string { return d.Find("#" + sec + " > header .tip").Text() }
	for sec, subs := range map[string][]string{
		"s1": {"today", "bank balance"},
		"s2": {"still owe", "positive number"},
		"s3": {"came in this month"},
		"s4": {"flow, not a balance", "₹50,000", "₹8,000", "SIPs, deposits, EMIs"},
		"s5": {"untracked", "Withdrawals"},
	} {
		for _, s := range subs {
			if !strings.Contains(tip(sec), s) {
				t.Errorf("%s tooltip lacks %q: %q", sec, s, tip(sec))
			}
		}
	}
}

// T-44.4: the Live panel has no formula block; Spent carries it in an info; Contributions has no hint.
func TestInfo_T44_04_Live(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/checkins/new?profile=" + string(e.sir.ID) + "&date=2027-03-31")
	if d.Find("#s4 .hint").Length() != 0 {
		t.Error("Contributions still has a hint")
	}
	_, body := e.post("/checkins/preview", e.febForm())
	for name, dd := range map[string]*goquery.Document{"page": d, "preview": doc(t, body)} {
		if dd.Find("p.formula").Length() != 0 {
			t.Errorf("%s: formula block still there", name)
		}
		if dd.Find(`[data-testid=live-identity]`).Length() != 1 {
			t.Errorf("%s: identity line missing", name)
		}
		b := dd.Find("button.info").FilterFunction(func(_ int, s *goquery.Selection) bool { return s.AttrOr("aria-label", "") == "About Spent" })
		tip := dd.Find("#" + b.AttrOr("aria-describedby", "none"))
		if b.Length() != 1 || b.AttrOr("aria-label", "") != "About Spent" || tip.AttrOr("role", "") != "tooltip" ||
			!strings.Contains(tip.Text(), "untracked = spent − loan interest − expenses") || !strings.Contains(tip.Text(), "spent = income") {
			t.Errorf("%s: Spent info = %d buttons, tip %q", name, b.Length(), tip.Text())
		}
	}
}
