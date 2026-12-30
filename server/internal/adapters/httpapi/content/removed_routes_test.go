package content

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The screen routes of block change proposals are gone (#1789): nothing under /ui/ answers them.
func TestNoUIRouteReadsOrDecidesAProposal(t *testing.T) {
	mux := http.NewServeMux()
	(&Handler{}).registerDeckAndBlockRoutes(mux)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v3/ui/threads/1/blocks/2/proposals"},
		{http.MethodGet, "/api/v3/ui/threads/1/proposals/3"},
		{http.MethodPost, "/api/v3/ui/threads/1/proposals/3/accept"},
		{http.MethodPost, "/api/v3/ui/threads/1/proposals/3/reject"},
	} {
		if _, pattern := mux.Handler(httptest.NewRequest(route.method, route.path, nil)); pattern != "" {
			t.Errorf("%s %s answers through %q, want no route", route.method, route.path, pattern)
		}
	}
}
