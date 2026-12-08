package csvexport

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestWrite_HeaderAlwaysEscapesAndNoBOM(t *testing.T) {
	var buf bytes.Buffer
	if err := (Encoder{}).Write(&buf, []string{"a", "b"}, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "a,b\n" {
		t.Fatalf("empty export = %q", buf.String())
	}

	buf.Reset()
	rows := [][]string{{`Dinner, "fancy"`, "line1\nline2"}, {"plain", "ünï"}}
	if err := (Encoder{}).Write(&buf, []string{"a", "b"}, rows); err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(buf.String(), "\xef\xbb\xbf") {
		t.Fatal("BOM written")
	}
	if !strings.Contains(buf.String(), `"Dinner, ""fancy"""`) {
		t.Fatalf("not escaped: %q", buf.String())
	}
	back, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(back) != 3 || back[1][0] != `Dinner, "fancy"` || back[1][1] != "line1\nline2" || back[2][1] != "ünï" {
		t.Fatalf("round trip = %q, %v", back, err)
	}
}
