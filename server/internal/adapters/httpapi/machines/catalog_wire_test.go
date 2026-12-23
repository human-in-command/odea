package machines_test

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/shared/apiv3"
)

type catalogStubSessionStore struct {
	authports.Sessions
	byHash map[string]struct {
		sess domain.UISession
		user domain.User
	}
}

func (s *catalogStubSessionStore) GetUISessionByTokenHash(_ context.Context, tokenHash string) (domain.UISession, domain.User, error) {
	entry, ok := s.byHash[tokenHash]
	if !ok {
		return domain.UISession{}, domain.User{}, domain.ErrNotFound
	}
	return entry.sess, entry.user, nil
}

type catalogStubMachineStore struct {
	authports.MachineTokenStore
	byHash map[string]struct {
		machine domain.Machine
		tok     domain.MachineToken
		owner   domain.User
	}
}

func (m *catalogStubMachineStore) GetMachineByTokenHash(_ context.Context, tokenHash string) (domain.Machine, domain.MachineToken, domain.User, error) {
	entry, ok := m.byHash[tokenHash]
	if !ok {
		return domain.Machine{}, domain.MachineToken{}, domain.User{}, domain.ErrNotFound
	}
	return entry.machine, entry.tok, entry.owner, nil
}

func (m *catalogStubMachineStore) TouchMachineToken(_ context.Context, _ int64, _ string, _ time.Time) error {
	return nil
}

type catalogStubGatewayStore struct {
	authports.GatewayLookup
	byHash map[string]domain.Gateway
}

func (g *catalogStubGatewayStore) GetGatewayByTokenHash(_ context.Context, tokenHash string) (domain.Gateway, error) {
	gw, ok := g.byHash[tokenHash]
	if !ok {
		return domain.Gateway{}, domain.ErrNotFound
	}
	return gw, nil
}

func sha256HexForTest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newCatalogWireRouter(t *testing.T) http.Handler {
	t.Helper()
	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	user := domain.User{ID: 7, Login: "alice", DisplayName: "Alice", State: "active"}
	sessStore := &catalogStubSessionStore{
		byHash: map[string]struct {
			sess domain.UISession
			user domain.User
		}{
			sha256HexForTest("ui-secret"): {
				sess: domain.UISession{TokenHash: sha256HexForTest("ui-secret"), UserID: user.ID, ExpiresAt: now.Add(time.Hour)},
				user: user,
			},
		},
	}
	machStore := &catalogStubMachineStore{
		byHash: map[string]struct {
			machine domain.Machine
			tok     domain.MachineToken
			owner   domain.User
		}{
			sha256HexForTest("mach-secret"): {
				machine: domain.Machine{ID: 11, Name: "workstation", OwnerUserID: user.ID},
				tok:     domain.MachineToken{ID: 21, MachineID: 11},
				owner:   user,
			},
		},
	}
	gwStore := &catalogStubGatewayStore{
		byHash: map[string]domain.Gateway{
			sha256HexForTest("gw-secret"): {
				ID:        31,
				ThreadID:  100,
				AgentID:   200,
				ExpiresAt: now.Add(time.Hour),
			},
		},
	}

	authSvc := authapp.NewService(nil, authapp.Stores{
		Sessions: sessStore,
		Machines: machStore,
		Gateways: gwStore,
	}, clk)

	return httpapi.NewRouter(httpapi.Dependencies{
		Auth:   authSvc,
		Clock:  clk,
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
	})
}

func doCatalogReq(handler http.Handler, path string, applyAuth func(*http.Request), headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "https://odea.example.com"+path, nil)
	if applyAuth != nil {
		applyAuth(req)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func withUICookie(req *http.Request) {
	req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: "ui-secret"})
	req.Header.Set("X-Odea-Interface", "1")
}

func withMachineToken(req *http.Request) {
	req.Header.Set("X-Odea-Token", "mach-secret")
}

func withGatewayToken(req *http.Request) {
	req.Header.Set("X-Odea-Gateway", "gw-secret")
}

func assertRefusalStatus(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode apiv3.RefusalCode) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	var errResp apiv3.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal error response: %v; body=%s", err, rec.Body.String())
	}
	if errResp.Error != wantCode {
		t.Fatalf("error code = %q, want %q; body=%s", errResp.Error, wantCode, rec.Body.String())
	}
}

func TestCatalogEndpointsAuthBoundaries(t *testing.T) {
	t.Parallel()
	router := newCatalogWireRouter(t)

	// Unauthenticated requests are rejected with 401 on both endpoints.
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/ui/catalog", nil, nil), http.StatusUnauthorized, apiv3.CodeMissingToken)
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/connector/catalog", nil, nil), http.StatusUnauthorized, apiv3.CodeMissingToken)

	// Cross-auth requests are rejected with 403.
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/ui/catalog", withMachineToken, nil), http.StatusForbidden, apiv3.CodeNotOperator)
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/connector/catalog", withUICookie, nil), http.StatusForbidden, apiv3.CodeAccessDenied)

	// Gateway tokens are restricted to /api/v3/gateway/* routes.
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/ui/catalog", withGatewayToken, nil), http.StatusUnauthorized, apiv3.CodeAccessDenied)
	assertRefusalStatus(t, doCatalogReq(router, "/api/v3/connector/catalog", withGatewayToken, nil), http.StatusUnauthorized, apiv3.CodeAccessDenied)
}

func TestCatalogEndpointsETagAndConditionalRequests(t *testing.T) {
	t.Parallel()
	router := newCatalogWireRouter(t)
	cat := domain.ActiveModelCatalog()
	wantETag := httpx.CatalogETag(cat)

	endpoints := []struct {
		name     string
		path     string
		auth     func(*http.Request)
		gzipResp bool
	}{
		{name: "ui", path: "/api/v3/ui/catalog", auth: withUICookie, gzipResp: true},
		{name: "connector", path: "/api/v3/connector/catalog", auth: withMachineToken, gzipResp: false},
	}

	for _, ep := range endpoints {
		t.Run(ep.name, func(t *testing.T) {
			t.Parallel()

			// 1. Unconditional 200 OK.
			rec := doCatalogReq(router, ep.path, ep.auth, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("ETag"); got != wantETag {
				t.Fatalf("ETag = %q, want %q", got, wantETag)
			}
			if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
				t.Fatalf("Cache-Control = %q, want %q", got, "private, no-cache")
			}
			var body apiv3.ModelCatalogResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal 200 catalog: %v", err)
			}
			if body.Version != cat.Version || len(body.WindowSuffixes) == 0 || len(body.Providers) == 0 || len(body.Tools) == 0 || len(body.Families) == 0 || len(body.Models) == 0 {
				t.Fatalf("unexpected catalog response: version=%q counts=(%d,%d,%d,%d,%d)",
					body.Version, len(body.WindowSuffixes), len(body.Providers), len(body.Tools), len(body.Families), len(body.Models))
			}

			// 2. Accept-Encoding: gzip compresses UI (weak ETag W/"...") while connector keeps exact bytes (strong ETag).
			gzRec := doCatalogReq(router, ep.path, ep.auth, map[string]string{"Accept-Encoding": "gzip"})
			if gzRec.Code != http.StatusOK {
				t.Fatalf("gzip status = %d, want 200", gzRec.Code)
			}
			var gzBody apiv3.ModelCatalogResponse
			if ep.gzipResp {
				if got := gzRec.Header().Get("ETag"); got != "W/"+wantETag {
					t.Fatalf("gzip ETag = %q, want %q", got, "W/"+wantETag)
				}
				gr, err := gzip.NewReader(gzRec.Body)
				if err != nil {
					t.Fatalf("gzip reader: %v", err)
				}
				if err := json.NewDecoder(gr).Decode(&gzBody); err != nil {
					_ = gr.Close()
					t.Fatalf("decode gzip body: %v", err)
				}
				_ = gr.Close()
			} else {
				if got := gzRec.Header().Get("Content-Encoding"); got != "" {
					t.Fatalf("connector Content-Encoding = %q, want empty", got)
				}
				if got := gzRec.Header().Get("ETag"); got != wantETag {
					t.Fatalf("connector ETag = %q, want %q", got, wantETag)
				}
				if err := json.Unmarshal(gzRec.Body.Bytes(), &gzBody); err != nil {
					t.Fatalf("decode connector body: %v", err)
				}
			}
			if gzBody.Version != cat.Version {
				t.Fatalf("Accept-Encoding body version = %q, want %q", gzBody.Version, cat.Version)
			}

			// 3. Conditional strong If-None-Match -> 304 Not Modified with ETag + Cache-Control.
			strong304 := doCatalogReq(router, ep.path, ep.auth, map[string]string{"If-None-Match": wantETag})
			if strong304.Code != http.StatusNotModified {
				t.Fatalf("strong If-None-Match status = %d, want 304", strong304.Code)
			}
			if strong304.Body.Len() != 0 {
				t.Fatalf("304 body must be empty, got %d bytes", strong304.Body.Len())
			}
			if got := strong304.Header().Get("ETag"); got != wantETag {
				t.Fatalf("304 ETag = %q, want %q", got, wantETag)
			}
			if got := strong304.Header().Get("Cache-Control"); got != "private, no-cache" {
				t.Fatalf("304 Cache-Control = %q, want %q", got, "private, no-cache")
			}

			// 4. Conditional weak If-None-Match -> 304 Not Modified with ETag + Cache-Control.
			weak304 := doCatalogReq(router, ep.path, ep.auth, map[string]string{"If-None-Match": "W/" + wantETag})
			if weak304.Code != http.StatusNotModified {
				t.Fatalf("weak If-None-Match status = %d, want 304", weak304.Code)
			}
			if weak304.Body.Len() != 0 {
				t.Fatalf("weak 304 body must be empty, got %d bytes", weak304.Body.Len())
			}
			if got := weak304.Header().Get("ETag"); got != wantETag {
				t.Fatalf("weak 304 ETag = %q, want %q", got, wantETag)
			}
			if got := weak304.Header().Get("Cache-Control"); got != "private, no-cache" {
				t.Fatalf("weak 304 Cache-Control = %q, want %q", got, "private, no-cache")
			}

			// 5. Mismatched If-None-Match -> 200 OK.
			mismatch := doCatalogReq(router, ep.path, ep.auth, map[string]string{"If-None-Match": `"stale-version"`})
			if mismatch.Code != http.StatusOK {
				t.Fatalf("mismatched If-None-Match status = %d, want 200", mismatch.Code)
			}
			if got := mismatch.Header().Get("ETag"); got != wantETag {
				t.Fatalf("mismatched 200 ETag = %q, want %q", got, wantETag)
			}
		})
	}
}

func TestCatalogEndpointsReflectActiveCatalogReload(t *testing.T) {
	// Mutates process-wide ActiveModelCatalog(); keep sequential.
	t.Cleanup(func() {
		_ = domain.LoadInstanceCatalog(nil)
	})

	router := newCatalogWireRouter(t)
	shippedVer := domain.ShippedModelCatalog().Version
	shippedETag := `"` + shippedVer + `"`

	overrideFS := fstest.MapFS{
		"catalog/providers.json": &fstest.MapFile{
			Data: []byte(`{"schema_version":1,"providers":{"customprov":{"display_name":"Custom Prov"}}}`),
		},
	}
	if errs := domain.LoadInstanceCatalog(overrideFS); len(errs) != 0 {
		t.Fatalf("LoadInstanceCatalog returned unexpected errors: %v", errs)
	}
	newVer := domain.ActiveModelCatalog().Version
	if newVer == shippedVer {
		t.Fatal("expected ActiveModelCatalog().Version to change after override")
	}

	// Old shipped ETag must now miss (200) and return the new ETag + provider.
	rec := doCatalogReq(router, "/api/v3/connector/catalog", withMachineToken, map[string]string{"If-None-Match": shippedETag})
	if rec.Code != http.StatusOK {
		t.Fatalf("reloaded catalog status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("ETag"); got != `"`+newVer+`"` {
		t.Fatalf("reloaded ETag = %q, want %q", got, `"`+newVer+`"`)
	}
	var body apiv3.ModelCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal reloaded catalog: %v", err)
	}
	if body.Providers["customprov"].DisplayName != "Custom Prov" {
		t.Fatalf("missing custom provider in reloaded response: %+v", body.Providers["customprov"])
	}
}
