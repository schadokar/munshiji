package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func get(t *testing.T, path string) (*http.Response, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	newHandler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	res := rec.Result()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestStaticServed(t *testing.T) { // UT-0.2
	cases := map[string]string{
		"/static/css/app.css": "text/css",
		"/static/fonts/jetbrains-mono-latin-400-normal.woff2": "font/woff2",
		"/static/fonts/jetbrains-mono-latin-700-normal.woff2": "font/woff2",
		"/static/vendor/htmx.min.js":                          "javascript",
		"/static/vendor/echarts.min.js":                       "javascript",
	}
	for path, ct := range cases {
		res, body := get(t, path)
		if res.StatusCode != 200 || len(body) == 0 {
			t.Errorf("%s: status %d, %d bytes", path, res.StatusCode, len(body))
		}
		if !strings.Contains(res.Header.Get("Content-Type"), ct) {
			t.Errorf("%s: content-type %q, want %q", path, res.Header.Get("Content-Type"), ct)
		}
	}
}

func TestBaseLayout(t *testing.T) { // UT-0.3
	res, body := get(t, "/")
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	for _, want := range []string{`data-testid="sample-card"`, "₹12,34,567", "₹12.3 L", "28 Feb 2027"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	for _, u := range regexp.MustCompile(`https?://[^"'\s)]+`).FindAllString(body, -1) {
		if !strings.HasPrefix(u, "http://127.0.0.1") {
			t.Errorf("external URL %s", u)
		}
	}
}
