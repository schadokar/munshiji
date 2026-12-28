package main

import "testing"

// Step 98: the preview mirrors the Asset mix card and the Reports chart.
func TestPreview_AssetMix(t *testing.T) {
	e := newEnv(t, true)
	c := signedIn(e, "shubham")
	d := page(e, "/", c)
	if n := d.Find(`[data-testid=asset-mix] [data-testid=mix-row]`).Length(); n != 6 {
		t.Errorf("mix rows = %d, want 6", n)
	}
	if d.Find(`[data-testid=set-class]`).Length() != 2 || d.Find(`[data-testid=mix-leftout]`).Length() != 1 {
		t.Error("Set class links or left-out note missing")
	}
	var mix []struct{ Class string }
	chart(t, d, "mix-data", &mix)
	if len(mix) != 6 {
		t.Errorf("donut = %v", mix)
	}
	var ch struct {
		Labels []string
		Series []struct{ Data []int64 }
	}
	chart(t, page(e, "/reports?tab=summary&from=2026-06&to=2026-11", c), "mixbars-data", &ch)
	if len(ch.Labels) != 6 || len(ch.Series) != 6 || len(ch.Series[0].Data) != 6 {
		t.Errorf("chart = %+v", ch)
	}
}
