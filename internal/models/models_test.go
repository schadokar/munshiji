package models

import (
	"errors"
	"math"
	"testing"
)

func TestNewID_T1_01(t *testing.T) {
	a, b := NewID(), NewID()
	if len(a) != 26 || len(b) != 26 {
		t.Fatalf("len = %d, %d", len(a), len(b))
	}
	if !(a < b) {
		t.Fatalf("%s should sort before %s", a, b)
	}
}

func inr(minor int64) Money { return Money{Minor: minor, Currency: "INR"} }
func usd(minor int64) Money { return Money{Minor: minor, Currency: "USD"} }

func TestMoneyAddSub_T1_02(t *testing.T) {
	got, err := inr(10000).Add(inr(5000))
	if err != nil || got != inr(15000) {
		t.Fatalf("add = %v, %v", got, err)
	}
	got, err = inr(10000).Sub(inr(15000))
	if err != nil || got != inr(-5000) {
		t.Fatalf("sub = %v, %v", got, err)
	}
	if _, err := inr(100).Add(usd(100)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mixed add err = %v", err)
	}
	if _, err := inr(100).Sub(usd(100)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("mixed sub err = %v", err)
	}
	if _, err := inr(math.MaxInt64).Add(inr(1)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("overflow add err = %v", err)
	}
	if _, err := inr(math.MinInt64).Sub(inr(1)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("overflow sub err = %v", err)
	}
}

func TestConvert_T1_03(t *testing.T) {
	// USD 1,000.00 at 83.5 = INR 83,500.00
	got, err := usd(100000).Convert("INR", 83_500_000)
	if err != nil || got != inr(8_350_000) {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Odd values on purpose (C-9 exception): these test the rounding rule itself.
func TestConvert_T1_04_HalfAwayFromZero(t *testing.T) {
	// USD 0.01 at 83.5 = 83.5 paise -> 84
	got, _ := usd(1).Convert("INR", 83_500_000)
	if got != inr(84) {
		t.Fatalf("got %v", got)
	}
	got, _ = usd(-1).Convert("INR", 83_500_000)
	if got != inr(-84) {
		t.Fatalf("got %v", got)
	}
}

// Odd value on purpose (C-9 exception): rounding down below the half.
func TestConvert_T1_05_RoundsDown(t *testing.T) {
	got, _ := usd(1).Convert("INR", 83_400_000)
	if got != inr(83) {
		t.Fatalf("got %v", got)
	}
}

func TestConvert_T1_06_BadRateAndOverflow(t *testing.T) {
	for _, r := range []int64{0, -1} {
		if _, err := usd(100).Convert("INR", r); !errors.Is(err, ErrInvalid) {
			t.Fatalf("rate %d err = %v", r, err)
		}
	}
	if _, err := usd(math.MaxInt64).Convert("INR", 83_500_000); !errors.Is(err, ErrInvalid) {
		t.Fatalf("overflow err = %v", err)
	}
}

func TestScope_T1_07(t *testing.T) {
	if _, err := NewScope(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty err = %v", err)
	}
	if _, err := NewScope(""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("blank id err = %v", err)
	}
	s, err := NewScope("a", "b", "a")
	if err != nil {
		t.Fatal(err)
	}
	if ids := s.IDs(); len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestFormatINR_T1_08(t *testing.T) {
	// Fixtures are amounts in paise. 1234567 rupees is not a multiple of 100 on purpose:
	// it exercises every grouping position.
	cases := []struct {
		paise int64
		full  string
		short string
	}{
		{123_456_700, "₹12,34,567", "₹12.3 L"},
		{1_200_000_000, "₹1,20,00,000", "₹1.2 Cr"},
		{-1_200_000_000, "-₹1,20,00,000", "-₹1.2 Cr"},
		{123_000_000, "₹12,30,000", "₹12.3 L"},
		{10_000, "₹100", "₹100"},
		{0, "₹0", "₹0"},
		{12_345_650, "₹1,23,456.50", "₹1.2 L"},
		{4_999_950, "₹49,999.50", "₹50,000"},
		{-5, "-₹0.05", "₹0"},
		{999_600_000, "₹99,96,000", "₹1.0 Cr"}, // 99.96 L rounds up into crore
	}
	for _, c := range cases {
		if got := FormatINR(c.paise); got != c.full {
			t.Errorf("FormatINR(%d) = %q, want %q", c.paise, got, c.full)
		}
		if got := FormatINRShort(c.paise); got != c.short {
			t.Errorf("FormatINRShort(%d) = %q, want %q", c.paise, got, c.short)
		}
	}
}
