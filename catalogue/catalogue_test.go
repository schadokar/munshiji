package catalogue

import (
	"strings"
	"testing"
)

func TestEmbedded_Snapshot(t *testing.T) {
	s, err := Embedded{}.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if s.Market != "in" || s.Version == "" || len(s.Items) < 1000 {
		t.Fatalf("market=%q version=%q items=%d", s.Market, s.Version, len(s.Items))
	}
	for _, it := range s.Items {
		for _, bad := range []string{"Regular", "IDCW", "Dividend"} { // T-2b.2 on the shipped file
			if it.Type == "mf" && strings.Contains(it.Name, bad) {
				t.Fatalf("%s contains %s", it.Name, bad)
			}
		}
	}
}
