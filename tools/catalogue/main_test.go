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
	// header + PPFAS + HDFC + 2 Axis + 4 from the D-143 blocks
	if n := strings.Count(string(b), "\n"); n != 9 {
		t.Errorf("lines = %d, want 9:\n%s", n, b)
	}
}

// Older AMFI layout: plan and option are part of the scheme name.
func TestBuild_OldLayout(t *testing.T) {
	src := "Scheme Code;ISIN Div Payout/ISIN Growth;ISIN Div Reinvestment;Scheme Name;NAV;Date\n\nOpen Ended Schemes(Equity Scheme - Large Cap Fund)\n\nSBI Mutual Fund\n\n" +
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

// T-95.1: the AMFI header gives scheme_type and category; the AMC still fills extra.
func TestBuild_T95_01_TypeAndCategory(t *testing.T) {
	b, _ := os.ReadFile(filepath.Join(run(t), "mf.csv"))
	for _, want := range []string{
		"HDFC Flexi Cap Fund - Direct Plan - Growth Option,HDFC Mutual Fund,equity,Flexi Cap Fund",
		"Kotak Equity Arbitrage Fund - Direct Plan - Growth,Kotak Mahindra Mutual Fund,hybrid,Arbitrage Fund",
		"Motilal Oswal Nasdaq 100 FoF - Direct Plan - Growth,Motilal Oswal Mutual Fund,other,FoF Overseas",
		"SBI Retirement Benefit Fund - Direct Plan - Growth,SBI Mutual Fund,solution,Retirement Fund",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("mf.csv lacks %q:\n%s", want, b)
		}
	}
}

// T-95.2: no category headers is an error with no CSV written; an unknown header keeps its category.
func TestBuild_T95_02_Headers(t *testing.T) {
	out := t.TempDir()
	src := "Scheme Code;ISIN Div Payout/ISIN Growth;ISIN Div Reinvestment;Scheme Name;NAV;Date\n\nSBI Mutual Fund\n\n" +
		"1;INF1;-;SBI Bluechip Fund - Direct Plan - Growth;10;01-Jan-2026\n"
	if err := build(strings.NewReader(src), "testdata/src", out, "2026.12.08"); err == nil {
		t.Fatal("no category headers accepted")
	}
	if _, err := os.Stat(filepath.Join(out, "mf.csv")); err == nil {
		t.Fatal("mf.csv written despite the error")
	}
	b, _ := os.ReadFile(filepath.Join(run(t), "mf.csv"))
	if !strings.Contains(string(b), "UTI Fixed Interval Fund - Direct Plan - Growth,UTI Mutual Fund,,Income") {
		t.Fatalf("interval header:\n%s", b)
	}
}

// Unknown type words keep the whole header as the category; runs of spaces collapse.
func TestParseCategory(t *testing.T) {
	for in, want := range map[string][2]string{
		"Equity Schemes - Flexi Cap Fund":                {"equity", "Flexi Cap Fund"},
		"Solution Oriented Schemes ** - Retirement Fund": {"solution", "Retirement Fund"},
		"Index Funds - Equity Funds":                     {"", "Index Funds - Equity Funds"},
		"Exchange Traded Funds (ETFs) - Equity ETF":      {"", "Exchange Traded Funds (ETFs) - Equity ETF"},
		"Income":                     {"", "Income"},
		"Other Scheme - Other  ETFs": {"other", "Other ETFs"},
	} {
		if st, c := parseCategory(in); st != want[0] || c != want[1] {
			t.Errorf("%q = (%q, %q), want %q", in, st, c, want)
		}
	}
}
