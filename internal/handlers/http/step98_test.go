package handlers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Step 98 (D-143): Asset mix on the Dashboard and Reports. The seeded household's latest check-ins (Feb):
// HDFC Salary ₹2,90,000 (cash), FD1 ₹1,00,000 (debt), PPFAS Flexi Cap ₹61,000 (no catalogue link: Unclassified).

func mixRows(d *goquery.Document) (rows []string) {
	d.Find(`[data-testid=asset-mix] [data-testid=mix-row]`).Each(func(_ int, s *goquery.Selection) {
		rows = append(rows, strings.Join(strings.Fields(s.Text()), " "))
	})
	return
}

// T-98.1: slices in fixed order with ₹ and %; zero slices are left out; the donut JSON matches.
func TestAssetMix_T98_01_Card(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	want := []string{"Debt · ₹1,00,000 · 22%", "Cash · ₹2,90,000 · 64%", "Unclassified · ₹61,000 · 14%"}
	got := mixRows(d)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("legend = %q, want %q", got, want)
	}
	var pts []struct{ Name, Class, Colour string }
	if err := json.Unmarshal([]byte(d.Find("#mix-data").Text()), &pts); err != nil || len(pts) != 3 || pts[0].Class != "debt" || pts[2].Colour == "" {
		t.Errorf("donut data = %+v %v", pts, err)
	}
	if d.Find(`[data-testid=mix-leftout]`).Length() != 0 {
		t.Error("left-out note without a left-out account")
	}
}

// T-98.2: a slice lists its accounts; Unclassified funds link to their drawer, others have no link.
func TestAssetMix_T98_02_SliceList(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/")
	debt := d.Find(`details[data-class=debt] [data-testid=mix-acct]`)
	if debt.Length() != 1 || !strings.Contains(debt.Text(), "FD1") || !strings.Contains(debt.Text(), "₹1,00,000") || debt.Find("a").Length() != 0 {
		t.Errorf("debt list = %q", debt.Text())
	}
	un := d.Find(`details[data-class=unclassified] [data-testid=mix-acct]`)
	link := un.Find(`a[data-testid=set-class]`)
	if un.Length() != 1 || !strings.Contains(un.Text(), "PPFAS Flexi Cap") || link.Text() != "Set class" ||
		link.AttrOr("hx-get", "") != "/accounts/"+string(e.acc["PPFAS Flexi Cap"])+"/edit" || link.AttrOr("hx-target", "") != "#drawer-body" {
		t.Errorf("unclassified list = %q %v", un.Text(), link.AttrOr("hx-get", ""))
	}
}

// T-98.3: no counted value in the Scope → no card (Priya has no check-in).
func TestAssetMix_T98_03_NoCard(t *testing.T) {
	e := newSeeded(t)
	e.get("/scope?to=" + string(e.priya.ID))
	d, _ := e.page("/")
	if d.Find(`[data-testid=asset-mix]`).Length() != 0 {
		t.Error("card shown with nothing counted")
	}
}

// T-98.4: Reports chart over the range's months, one series per class, with the ⓘ tip.
func TestAssetMix_T98_04_ReportsChart(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/reports?from=2027-01&to=2027-03")
	var ch struct {
		Labels []string
		Series []struct {
			Name string
			Data []int64
		}
	}
	if err := json.Unmarshal([]byte(d.Find("#mixbars-data").Text()), &ch); err != nil {
		t.Fatal(err)
	}
	if strings.Join(ch.Labels, ",") != "Jan 27,Feb 27,Mar 27" || d.Find(`[data-testid=sum-row]`).Length() != 3 {
		t.Errorf("labels = %v", ch.Labels)
	}
	names := []string{}
	for _, s := range ch.Series {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "Equity,International equity,Debt,Gold,Cash,Unclassified" {
		t.Errorf("series = %v", names)
	}
	if tip := text(d, `[data-testid=asset-mix] .tip`); tip != "Uses today's class for every month." {
		t.Errorf("tip = %q", tip)
	}
	// Mar carries Feb forward; Jan (cash ₹2,00,000, FD ₹1,00,000, fund ₹50,000) differs
	cash := ch.Series[4].Data
	if cash[0] != rupees(200000) || cash[1] != rupees(290000) || cash[2] != rupees(290000) {
		t.Errorf("cash = %v", cash)
	}
}

// T-98.5: every month's series add up to that month's counted total (assets less money lent).
func TestAssetMix_T98_05_SumsToTotal(t *testing.T) {
	e := newSeeded(t)
	d, _ := e.page("/reports?from=2027-01&to=2027-02")
	var ch struct{ Series []struct{ Data []int64 } }
	json.Unmarshal([]byte(d.Find("#mixbars-data").Text()), &ch)
	for i, want := range []int64{rupees(350000), rupees(451000)} {
		var sum int64
		for _, s := range ch.Series {
			sum += s.Data[i]
		}
		if sum != want {
			t.Errorf("month %d sum = %d, want %d", i, sum, want)
		}
	}
}
