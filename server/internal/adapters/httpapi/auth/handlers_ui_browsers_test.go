package auth

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestHandleUIBrowsers_Refusals(t *testing.T) {
	quiet := &handler{deps: Deps{Logger: slog.New(slog.DiscardHandler)}}
	routes := map[string]http.HandlerFunc{
		"list":            quiet.handleUIListBrowsers,
		"sign out one":    quiet.handleUISignOutBrowser,
		"sign out others": quiet.handleUISignOutOtherBrowsers,
	}
	actors := map[int]domain.Actor{
		http.StatusUnauthorized: {Kind: domain.ActorAnonymous},
		http.StatusForbidden:    {Kind: domain.ActorMachine, UserID: 1},
	}
	for name, route := range routes {
		for want, actor := range actors {
			req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/account/browsers", nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
			rec := httptest.NewRecorder()

			route(rec, req)

			if rec.Code != want {
				t.Errorf("%s: status = %d, want %d", name, rec.Code, want)
			}
		}
	}
}

func TestBrowserJSONGivesTheDayAndNoSecret(t *testing.T) {
	day := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	out := browserJSON(domain.BrowserSession{ID: 3, LastUsedOn: &day})
	if out.LastUsedOn == nil || *out.LastUsedOn != "2026-12-30" {
		t.Fatalf("last used = %v", out.LastUsedOn)
	}
	rec := httptest.NewRecorder()
	httpx.WriteJSON(rec, http.StatusOK, out)
	if strings.Contains(rec.Body.String(), "token") || strings.Contains(rec.Body.String(), "hash") {
		t.Fatalf("answer = %s", rec.Body.String())
	}
}
