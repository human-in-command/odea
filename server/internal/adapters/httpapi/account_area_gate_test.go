package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	authapp "odea/server/internal/app/auth"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
	"odea/server/internal/webcontract"
	"odea/shared/apiv3"
)

// routesWithoutSignIn answer before any account is known: the gate does not
// apply to them.
var routesWithoutSignIn = []string{
	"GET /api/v3/capabilities.md",
	"GET /api/v3/health",
	"GET /api/v3/installer",
	"GET /api/v3/onboarding/agora/versions",
	"GET /api/v3/onboarding/odea/downloads/{filename}",
	"GET /api/v3/onboarding/odea/{version}/{target}",
	"GET /api/v3/ui/session",
	"GET /api/v3/ui/sw.js",
	"GET /api/v3/ui/version",
	"POST /api/v3/enroll",
	"POST /api/v3/enroll/installation",
	"POST /api/v3/enroll/installation/verify",
	"POST /api/v3/enroll/token",
	"POST /api/v3/gateway/activate",
	"POST /api/v3/ui/invitations/accept",
	"POST /api/v3/ui/invitations/preview",
	"POST /api/v3/ui/login",
	"POST /api/v3/ui/login/passkey/options",
	"POST /api/v3/ui/login/passkey/verify",
	"POST /api/v3/ui/logout",
	"POST /api/v3/ui/setup",
}

var pathVariable = regexp.MustCompile(`\{[^}]+\}`)

// gatedStubRouter puts every registered route behind the real authentication
// and the real gate, with a handler that only answers 204.
func gatedStubRouter(patterns []string, kinds map[string]domain.AccountKind) http.Handler {
	clk := ports.NewFakeClock(time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	accounts := &testhttp.FakeAuthRepo{Sessions: map[string]struct {
		Session domain.UISession
		Account domain.User
	}{}}
	for cookie, kind := range kinds {
		accounts.Sessions[shared.SHA256Hex(cookie)] = struct {
			Session domain.UISession
			Account domain.User
		}{
			Session: domain.UISession{UserID: 1, ExpiresAt: clk.Now().Add(time.Hour)},
			Account: domain.User{ID: 1, Login: "a", PlatformAdmin: true, State: "active", Kind: kind},
		}
	}
	authSvc := authapp.NewService(testhttp.NoopTxManager{}, authapp.Stores{Sessions: accounts}, clk)
	rt := &Router{deps: Dependencies{Logger: logger}, mux: http.NewServeMux()}
	for _, pattern := range patterns {
		rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	return authenticate(authSvc, logger)(http.HandlerFunc(rt.serveMuxWithJSONErrors))
}

func callPattern(h http.Handler, pattern, cookie string) *httptest.ResponseRecorder {
	method, path, _ := strings.Cut(pattern, " ")
	req := httptest.NewRequest(method, pathVariable.ReplaceAllString(path, "1"), nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookie})
		req.Header.Set("X-Odea-Interface", "1")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func registeredPatterns(t *testing.T) []string {
	t.Helper()
	pkg, err := webcontract.Load(".")
	if err != nil {
		t.Fatalf("load httpapi: %v", err)
	}
	routes, err := webcontract.Routes(pkg, "/api/v3")
	if err != nil {
		t.Fatalf("list routes: %v", err)
	}
	patterns := make([]string, 0, len(routes))
	for _, route := range routes {
		patterns = append(patterns, route.Pattern)
	}
	slices.Sort(patterns)
	return slices.Compact(patterns)
}

func TestAdministrationAccountOpensOnlyTheListedRoutes(t *testing.T) {
	t.Parallel()
	patterns := registeredPatterns(t)
	h := gatedStubRouter(patterns, map[string]domain.AccountKind{
		"administration-cookie": domain.AccountKindAdministration,
		"person-cookie":         domain.AccountKindPerson,
	})
	for _, pattern := range patterns {
		// The router answers this one ahead of authentication.
		if pattern == "GET /api/v3/onboarding" {
			continue
		}
		public := callPattern(h, pattern, "").Code == http.StatusNoContent
		if public != slices.Contains(routesWithoutSignIn, pattern) {
			t.Errorf("%s: answers without sign-in = %v, want %v", pattern, public, !public)
		}
		if public {
			continue
		}
		if rec := callPattern(h, pattern, "person-cookie"); rec.Code != http.StatusNoContent {
			t.Errorf("%s: a person gets %d %s", pattern, rec.Code, rec.Body)
		}
		rec := callPattern(h, pattern, "administration-cookie")
		if _, listed := accountAreaByRoute[pattern]; listed {
			if rec.Code != http.StatusNoContent {
				t.Errorf("%s: listed, but an administration account gets %d %s", pattern, rec.Code, rec.Body)
			}
			continue
		}
		if rec.Code != http.StatusForbidden || testhttp.ErrCode(rec.Body.Bytes()) != string(apiv3.CodeAdministrationAccount) {
			t.Errorf("%s: an administration account gets %d %s", pattern, rec.Code, rec.Body)
		}
	}
	for pattern := range accountAreaByRoute {
		if !slices.Contains(patterns, pattern) {
			t.Errorf("%s is listed but no route is registered under it", pattern)
		}
	}
}
