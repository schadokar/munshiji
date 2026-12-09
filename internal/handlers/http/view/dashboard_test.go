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

func TestSankeyCentreLabelWithWithdrawals(t *testing.T) { // the centre is what flows through: income, plus withdrawals when there are any
	sinks := []FlowLine{{"Rent", 7500000, "spending"}, {"Invested", 7500000, "invested"}}
	with, _ := BuildSankey([]Line{{"Salary", 10000000}, {WithdrawalsSource, 5000000}}, sinks)
	if got := with.Nodes[0].Label; got != "Income + withdrawals ₹1.5 L" {
		t.Errorf("centre label %q", got)
	}
	for _, n := range with.Nodes {
		if n.Name == "Rent" && !strings.Contains(n.Label, "· 50%") {
			t.Errorf("shares are against the whole centre: %q", n.Label)
		}
	}
	without, _ := BuildSankey([]Line{{"Salary", 15000000}}, sinks)
	if got := without.Nodes[0].Label; got != "Income ₹1.5 L" {
		t.Errorf("centre label %q", got)
	}
}
