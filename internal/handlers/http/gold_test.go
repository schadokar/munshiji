package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Step 68 (D-126): Physical gold and Digital gold.

func TestGold_T68_01_Drawer(t *testing.T) {
	e := newSeeded(t)
	sir := string(e.sir.ID)
	d, _ := e.page("/accounts/drawer?kind=savings&owner=" + sir)
	opts := d.Find(`select[name=kind] option`)
	var phys, dig, plain bool
	opts.Each(func(_ int, o *goquery.Selection) {
		switch strings.TrimSpace(o.Text()) {
		case "Physical gold":
			phys = true
		case "Digital gold":
			dig = true
		case "Gold":
			plain = true
		}
	})
	if !phys || !dig || plain {
		t.Errorf("kind list: physical=%v digital=%v plain=%v", phys, dig, plain)
	}
	resp, body := e.post("/accounts", url.Values{"current": {"5,000"}, "invested": {"4,000"}, "name": {"SafeGold"}, "kind": {"digital_gold"}, "owner": {sir}})
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("save digital gold = %d\n%s", resp.StatusCode, body)
	}
	d, _ = e.page("/accounts")
	grp := d.Find(".arow.grp").FilterFunction(func(_ int, s *goquery.Selection) bool { return strings.Contains(s.Text(), "Investments") })
	if grp.Length() == 0 || !strings.Contains(rowOf(d, "SafeGold").Text(), "Digital gold") {
		t.Errorf("digital gold row = %q", rowOf(d, "SafeGold").Text())
	}
}

func TestGold_T68_02_Snapshot(t *testing.T) {
	e := newSeeded(t)
	sir := e.sir.ID
	e.addAccount("Coin gold", "gold", sir, "", "INR")
	dg := e.addAccount("SafeGold", "digital_gold", sir, "", "INR")
	e.editFeb(map[string]string{"acc." + string(dg): "60,000", "inv." + string(dg): "50,000"})
	d, _ := e.page("/accounts")
	if r := rowOf(d, "Coin gold"); !strings.Contains(r.Text(), "Physical gold") {
		t.Errorf("gold row = %q", r.Text())
	}
	if r := rowOf(d, "SafeGold"); !strings.Contains(r.Text(), "+₹10,000 (20%)") {
		t.Errorf("digital gold gain = %q", r.Text())
	}
}
