package machines_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/testhttp"
	"odea/server/internal/testserver"
)

// A version published for some machines first: each of them reads its own name in the
// manifest, and every other reader that the version is for other machines.
func TestManifestMachinesByReader(t *testing.T) {
	h := testserver.SetupLot1APGHarness(t) // "workstation"
	laptop := testhttp.EnrollLaunchScopeMachine(t, h, "laptop")
	_, code := h.DeclareSession(t, "claude-code", "worker", "", "/srv/a", "")
	dir := t.TempDir()
	authRepo := postgres.NewAuthRepo(h.Pool)
	auth := authapp.NewService(postgres.NewTxManager(h.Pool), authapp.Stores{
		Users:           authRepo,
		Provisioning:    authRepo,
		Sessions:        authRepo,
		EmailAuth:       authRepo,
		Passkeys:        authRepo,
		PasskeySecurity: authRepo,
		AdminTelemetry:  authRepo,
		Feedback:        authRepo,
		Console:         authRepo,
		AdminRefusals:   authRepo,
		Machines:        postgres.NewMachineRepo(h.Pool),
		SessionsLookup:  postgres.NewSessionRepo(h.Pool),
		Gateways:        postgres.NewGatewayRepo(h.Pool),
	}, h.Clk)
	handler := httpapi.NewRouter(httpapi.Dependencies{Auth: auth, Clock: h.Clk, BinariesDir: dir})

	publish := func(machines string) {
		t.Helper()
		manifest := fmt.Sprintf(`{"format": 1, "version": "1.4.2", "published_at": "2026-12-01T10:00:00Z", "key_id": "0123456789abcdef"%s,
			"targets": {"linux-amd64": {"file": "odea-linux-amd64", "sha256": "%064d", "size": 1, "signature": "c2lnbmF0dXJl"}}}`, machines, 0)
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string, headers map[string]string) []string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://odea.example.com"+path, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var out struct {
			Version  string   `json:"version"`
			Machines []string `json:"machines"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK || out.Version != "1.4.2" {
			t.Fatalf("GET %s = %d %s (%v)", path, rec.Code, rec.Body.String(), err)
		}
		return out.Machines
	}

	// A connector older than 0.6.0 still sends X-Agora-Token: the header is read
	// nowhere any more, so it is an anonymous reader (the manifest needs no token).
	former := map[string]string{}
	for k, v := range h.MachHeaders {
		former[strings.Replace(k, "X-Odea-", "X-Agora-", 1)] = v
	}

	readers := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"one of the machines", h.MachHeaders, "workstation"},
		{"a session of it", h.SessionHeaders(code), "workstation"},
		{"another machine", laptop, "other machines"},
		{"nobody", nil, "other machines"},
		{"a connector sending the former X-Agora-Token", former, "other machines"},
		{"an unknown token", map[string]string{"X-Odea-Token": "unknown"}, "other machines"},
		{"a person in the interface", h.OpHeaders, "other machines"},
	}
	for _, path := range []string{"/api/v3/onboarding/agora/versions", "/v2/onboarding/agora/versions"} {
		publish(`, "machines": ["workstation", "elsewhere"]`)
		for _, r := range readers {
			if got := read(path, r.headers); len(got) != 1 || got[0] != r.want {
				t.Errorf("%s, %s: machines = %q, want [%q]", path, r.name, got, r.want)
			}
		}
		publish("")
		for _, r := range readers {
			if got := read(path, r.headers); got != nil {
				t.Errorf("%s, %s, open to all: machines = %q, want none", path, r.name, got)
			}
		}
	}
}
