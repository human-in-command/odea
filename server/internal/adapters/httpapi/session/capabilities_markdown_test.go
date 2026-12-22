package session_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi"
)

func TestCapabilitiesMarkdownRoutesRegistered(t *testing.T) {
	router := httpapi.NewRouter(httpapi.Dependencies{})

	req := httptest.NewRequest(http.MethodGet, "/api/v3/capabilities.md", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/capabilities.md status = %d, want 200", rec.Code)
	}

	routeRe := regexp.MustCompile("`(GET|POST|PUT|PATCH|DELETE) (/api/v3/[^`]+)`")
	paramRe := regexp.MustCompile(`\{[^}]+\}`)
	matches := routeRe.FindAllStringSubmatch(rec.Body.String(), -1)
	if len(matches) == 0 {
		t.Fatal("no routes found in capabilities.md")
	}

	for _, m := range matches {
		method, rawPath := m[1], m[2]
		path := paramRe.ReplaceAllString(rawPath, "1")
		r := httptest.NewRequest(method, path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code == http.StatusNotFound || w.Code == http.StatusMethodNotAllowed {
			t.Errorf("route %s %s (probed as %s) returned %d, want registered handler", method, rawPath, path, w.Code)
		}
		if strings.Contains(rawPath, "search") {
			t.Errorf("unexpected search route in capabilities.md: %s %s", method, rawPath)
		}
	}
}
