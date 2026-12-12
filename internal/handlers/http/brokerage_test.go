package handlers

import (
	"strings"
	"testing"
)

// Step 23 (D-065): a brokerage with holdings is a closed <details>.

func TestBrokerage_T23_Collapse(t *testing.T) {
	e := newSeeded(t)
	e.editFeb(map[string]string{"acc." + string(e.acc["PPFAS Flexi Cap"]): "1,56,000", inv(e, "PPFAS Flexi Cap"): "1,20,000"})
	d, _ := e.page("/accounts")
	det := d.Find(`details[data-testid=brk]`).First()
	if det.Length() != 1 || det.AttrOr("open", "x") != "x" {
		t.Fatal("want one closed details")
	}
	sum := det.Find("summary")
	if !strings.Contains(sum.Find(".nm").Text(), "Zerodha Coin") {
		t.Errorf("summary = %q", sum.Text())
	}
	// T-23.1 and T-23.3: Zerodha cash and the other holdings have no invested figure
	if got := sum.Find(".basis").Text(); got != "₹1,20,000" {
		t.Errorf("invested = %q", got)
	}
	if !strings.Contains(sum.Find(".metric").Text(), "+₹36,000 (30%)") {
		t.Errorf("gain = %q", sum.Find(".metric").Text())
	}
	// T-23.2: "Unused funds" line (kind shown as Cash in hand) plus every holding, each editable
	rows := det.Find(`[data-testid=acct-row]`)
	if rows.First().Find("b").Text() != "Unused funds" || rows.First().Find(".kind").Text() != "Cash in hand" || rows.First().AttrOr("data-id", "") != string(e.acc["Zerodha Coin"]) {
		t.Errorf("cash line = %q", rows.First().Text())
	}
	if rowOf(d, "PPFAS").AttrOr("data-id", "") != string(e.acc["PPFAS Flexi Cap"]) || !strings.Contains(det.Text(), "PPFAS") {
		t.Error("holding row missing or not inside the details")
	}
	// T-23.4: header and summary have the same cells; plain rows stay plain
	if h, r := d.Find(".arow.h").First().Children().Length(), sum.Children().Length(); h != r {
		t.Errorf("cells: header %d, summary %d", h, r)
	}
	if rowOf(d, "FD1").ParentsFiltered("details").Length() != 0 {
		t.Error("FD1 is inside a details")
	}
}
