package view

import (
	"strings"
	"testing"
)

func TestBuildSankey(t *testing.T) { // UT-3.1, UT-3.4
	src := []Line{{"Salary", 100}, {"Interest & dividends", 20}}
	ok := []FlowLine{{"Rent", 60, "spending"}, {"Invested", 40, "invested"}, {"Added to cash", 20, "cash"}}
	s, warn := BuildSankey(src, ok)
	if warn != "" || len(s.Nodes) != 6 || len(s.Links) != 5 {
		t.Fatalf("ok case: warn %q, %d nodes, %d links", warn, len(s.Nodes), len(s.Links))
	}
	// outflows must equal inflows
	if _, warn := BuildSankey(src, ok[:2]); !strings.Contains(warn, "do not add up") {
		t.Errorf("mismatch: warn %q", warn)
	}
	// a negative stream cannot be drawn as a band
	neg := []FlowLine{{"Rent", 60, "spending"}, {"Untracked", -10, "untracked"}, {"Added to cash", 70, "cash"}}
	if s, warn := BuildSankey(src, neg); s != nil || !strings.Contains(warn, "negative") {
		t.Errorf("negative: %v %q", s, warn)
	}
}

func TestDelta(t *testing.T) {
	cases := []struct {
		cur, prev int64
		good      bool
		text, cls string
	}{
		{33120000, 33900000, true, "▼ 2.3% vs Oct", "bad"},
		{16715900, 20310000, false, "▼ 17.7% vs Oct", "good"},
		{8750000, 7250000, true, "▲ 20.7% vs Oct", "good"},
		{100, 0, true, "", ""},
	}
	for _, c := range cases {
		text, cls := Delta(c.cur, c.prev, c.good, "Oct")
		if text != c.text || cls != c.cls {
			t.Errorf("Delta(%d,%d) = %q %q, want %q %q", c.cur, c.prev, text, cls, c.text, c.cls)
		}
	}
}

func TestSankeyCentreLabel(t *testing.T) { // the centre is Money in, whatever the sources (D-139)
	sinks := []FlowLine{{"EMI", 7500000, "loans"}, {"Invested", 7500000, "invested"}}
	d, _ := BuildSankey([]Line{{"Salary", 10000000}, {"Withdrawals", 5000000}}, sinks)
	if got := d.Nodes[0].Label; got != "Money in ₹1.5 L" {
		t.Errorf("centre label %q", got)
	}
	for _, n := range d.Nodes {
		if n.Name == "EMI" && !strings.Contains(n.Label, "· 50%") {
			t.Errorf("shares are against the whole centre: %q", n.Label)
		}
	}
}

// T-37.2, T-37.3: balance KPIs come from the last two points of the series; falling liabilities are good.
func TestBalanceKPIs(t *testing.T) {
	r := func(x int64) int64 { return x * 100 }
	s := NetWorthSeries{
		Assets:      []int64{r(3800000), r(4000000)},
		Liabilities: []int64{r(3020000), r(3000000)}, // down ₹20,000
		Values:      []int64{r(780000), r(1000000)},
	}
	k := BalanceKPIs(s, "incl. new Car loan")
	if k[0].Label != "Net worth" || k[1].Label != "Assets" || k[2].Label != "Liabilities" {
		t.Fatalf("order %v", k)
	}
	if k[0].Paise != r(1000000) || k[1].Paise != r(4000000) || k[2].Paise != r(3000000) {
		t.Errorf("values %d %d %d", k[0].Paise, k[1].Paise, k[2].Paise)
	}
	for i, c := range []string{"good", "good", "good"} { // net worth up, assets up, liabilities down
		if k[i].DeltaClass != c {
			t.Errorf("%s delta class %q", k[i].Label, k[i].DeltaClass)
		}
	}
	if k[2].Delta != "▼ ₹20,000 this month" || k[0].Note != "incl. new Car loan" || k[1].Note != "" {
		t.Errorf("delta %q note %q", k[2].Delta, k[0].Note)
	}
	if k[0].Tone != "pos" || k[1].Tone != "" {
		t.Errorf("tones %q %q", k[0].Tone, k[1].Tone)
	}
	s.Values[1] = r(-700000) // net worth falls below zero
	if BalanceKPIs(s, "")[0].Tone != "neg" {
		t.Error("negative net worth should be tone neg")
	}
	s.Values[1] = r(700000) // net worth falls
	if BalanceKPIs(s, "")[0].DeltaClass != "bad" {
		t.Error("a fall in net worth should be bad")
	}
}

func TestBalanceDelta(t *testing.T) {
	for _, c := range []struct {
		cur, prev int64
		up        bool
		text, cls string
	}{
		{-1500000, -12500000, true, "▲ ₹1.1 L this month", "good"}, // −₹15,000 vs −₹1,25,000: less negative, still a delta
		{3000000, 3020000, false, "▼ ₹200 this month", "good"},
		{3020000, 3000000, false, "▲ ₹200 this month", "bad"},
		{1000000, 1000000, true, "No change this month", "muted"},
	} {
		if got, cls := BalanceDelta(c.cur, c.prev, c.up); got != c.text || cls != c.cls {
			t.Errorf("BalanceDelta(%d,%d) = %q %q, want %q %q", c.cur, c.prev, got, cls, c.text, c.cls)
		}
	}
}

// T-92.21: the centre node is grey, not black; flow colours stay.
func TestSankeyCentreColour(t *testing.T) {
	d, _ := BuildSankey([]Line{{"Salary", 100}}, []FlowLine{{"Invested", 100, "invested"}})
	if got := d.Nodes[0].Colour; got != "#71717a" {
		t.Errorf("centre colour %q", got)
	}
	if d.Nodes[1].Colour != "#34d399" || d.Nodes[2].Colour != "#818cf8" {
		t.Errorf("flow colours changed: %q %q", d.Nodes[1].Colour, d.Nodes[2].Colour)
	}
}
