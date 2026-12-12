package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthz_T0_01_ReturnsVersion(t *testing.T) {
	rec := httptest.NewRecorder()
	New("v9.9.9").ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"version":"v9.9.9"`) {
		t.Fatalf("body = %s", rec.Body)
	}
}
