package ui

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	uiapp "odea/server/internal/app/ui"
	"odea/shared/apiv3"
)

// An invitation that would create an account is refused over plain http off this machine,
// before the invitation is read: no account is created and no invitation is used.
func TestAcceptInvitationOverPlainHTTPCreatesNoAccount(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name          string
		origin        string
		body          string
		wantHTTPSLock bool
	}{
		{"new account on a domain over http", "http://odea.example.com", `{"code":"x"}`, true},
		{"new account on a LAN address over http", "http://203.0.113.10:7820", `{"code":"x"}`, true},
		{"new account on localhost over http", "http://localhost:7820", `{"code":"x"}`, false},
		{"new account on a domain over https", "https://odea.example.com", `{"code":"x"}`, false},
		{"joining with the signed-in account over http", "http://odea.example.com", `{"code":"x","as_current_user":true}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := NewHandler(Deps{
				Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
				UI:     uiapp.NewService(uiapp.Stores{}, nil, "test"),
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v3/ui/invitations/accept", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Odea-Interface", "1")
			req.Header.Set("Origin", tc.origin)
			rec := httptest.NewRecorder()
			h.handleUIAcceptInvitation(rec, req)
			got := strings.Contains(rec.Body.String(), string(apiv3.CodeSetupRequiresHTTPS))
			if got != tc.wantHTTPSLock {
				t.Fatalf("setup_requires_https = %v, want %v: %d %s", got, tc.wantHTTPSLock, rec.Code, rec.Body)
			}
			if tc.wantHTTPSLock && rec.Code != http.StatusConflict {
				t.Fatalf("status %d, want 409", rec.Code)
			}
		})
	}
}
