package messaging

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The screen routes of team announcements are gone (#1789): nothing under /ui/ answers them.
func TestNoUIRouteTakesOrReleasesAnAnnouncement(t *testing.T) {
	mux := http.NewServeMux()
	(&Handler{}).registerRoutes(mux)
	for _, path := range []string{"/api/v3/ui/requests/1/take", "/api/v3/ui/requests/1/release"} {
		if _, pattern := mux.Handler(httptest.NewRequest(http.MethodPost, path, nil)); pattern != "" {
			t.Errorf("POST %s answers through %q, want no route", path, pattern)
		}
	}
}
