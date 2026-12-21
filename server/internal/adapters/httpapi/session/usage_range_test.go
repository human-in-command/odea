package session

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResolveUsageRangePresetsAndCustom(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	now := time.Date(2026, 12, 14, 10, 45, 22, 0, time.UTC)

	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/usage?window=30d", nil)
	since, until, win, custom, err := h.resolveUsageRange(req, now)
	if err != nil || custom || win.Name != "30d" || win.Bars() != 60 || until.Sub(since) != 30*24*time.Hour {
		t.Fatalf("30d range = since=%v until=%v win=%+v custom=%v err=%v", since, until, win, custom, err)
	}

	reqCustom := httptest.NewRequest(http.MethodGet, "/api/v3/ui/usage?from=2026-12-13T22:00:00Z&to=2026-12-14T10:00:00Z", nil)
	since, until, win, custom, err = h.resolveUsageRange(reqCustom, now)
	if err != nil || !custom || win.Name != "custom" || until.Sub(since) != 12*time.Hour {
		t.Fatalf("custom range = since=%v until=%v win=%+v custom=%v err=%v", since, until, win, custom, err)
	}

	reqBad := httptest.NewRequest(http.MethodGet, "/api/v3/ui/usage?from=2026-12-14T10:00:00Z&to=2026-12-13T22:00:00Z", nil)
	if _, _, _, _, err = h.resolveUsageRange(reqBad, now); err == nil {
		t.Fatalf("expected error when from >= to")
	}
}
