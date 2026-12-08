package main

import (
	"errors"
	"testing"
)

func TestBrowserURL(t *testing.T) {
	for in, want := range map[string]string{"127.0.0.1:7070": "http://127.0.0.1:7070", "0.0.0.0:7070": "http://127.0.0.1:7070",
		":7070": "http://127.0.0.1:7070", "localhost:9000": "http://localhost:9000", "[::]:7070": "http://127.0.0.1:7070"} {
		if got := browserURL(in); got != want {
			t.Errorf("browserURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOpenInBrowser(t *testing.T) {
	var opened []string
	fake := func(u string) error { opened = append(opened, u); return nil }
	none := func(string) string { return "" }

	openInBrowser("127.0.0.1:7070", none, fake)
	if len(opened) != 1 || opened[0] != "http://127.0.0.1:7070" {
		t.Fatalf("opened = %v", opened)
	}
	// Docker sets MUNSHIJI_NO_BROWSER=1
	openInBrowser("0.0.0.0:7070", func(k string) string {
		if k == "MUNSHIJI_NO_BROWSER" {
			return "1"
		}
		return ""
	}, fake)
	if len(opened) != 1 {
		t.Fatalf("opened despite MUNSHIJI_NO_BROWSER: %v", opened)
	}
	// a failing opener is only logged
	openInBrowser("127.0.0.1:7070", none, func(string) error { return errors.New("no display") })
}
