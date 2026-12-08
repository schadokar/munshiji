package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T) string {
	t.Helper()
	amfi, err := os.Open("testdata/amfi_sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer amfi.Close()
	out := t.TempDir()
	if err := build(amfi, "testdata/src", out, "2026.12.08"); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBuild_T2b_01_Golden(t *testing.T) {
	out := run(t)
	for _, f := range []string{"banks.csv", "brokerages.csv", "mf.csv", "VERSION"} {
		got, err := os.ReadFile(filepath.Join(out, f))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata/golden", f))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s differs from golden:\n%s", f, got)
		}
	}
}

func TestBuild_T2b_02_OnlyDirectGrowth(t *testing.T) {
	out := run(t)
	b, _ := os.ReadFile(filepath.Join(out, "mf.csv"))
	for _, bad := range []string{"Regular", "IDCW", "Dividend", "Bonus", "No Code"} {
		if strings.Contains(string(b), bad) {
			t.Errorf("mf.csv contains %q", bad)
		}
	}
	// header + PPFAS + HDFC + 2 Axis
	if n := strings.Count(string(b), "\n"); n != 5 {
		t.Errorf("lines = %d, want 5:\n%s", n, b)
	}
}

// Older AMFI layout: plan and option are part of the scheme name.
func TestBuild_OldLayout(t *testing.T) {
	src := "Scheme Code;ISIN Div Payout/ISIN Growth;ISIN Div Reinvestment;Scheme Name;NAV;Date\n\nSBI Mutual Fund\n\n" +
		"1;INF1;-;SBI Bluechip Fund - Direct Plan - Growth;10;01-Jan-2026\n" +
		"2;INF2;-;SBI Bluechip Fund - Regular Plan - Growth;10;01-Jan-2026\n"
	out := t.TempDir()
	if err := build(strings.NewReader(src), "testdata/src", out, "2026.12.08"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "mf.csv"))
	if !strings.Contains(string(b), "SBI Bluechip Fund - Direct Plan - Growth") || strings.Contains(string(b), "Regular") {
		t.Fatalf("mf.csv:\n%s", b)
	}
}
