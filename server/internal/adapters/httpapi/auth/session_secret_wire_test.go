package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	authports "odea/server/internal/ports/auth"
	"odea/server/internal/testhttp"
	"odea/shared/apiv3"
)

type secretWireMachines struct{ authports.MachineTokenStore }

func (secretWireMachines) GetMachineByTokenHash(context.Context, string) (domain.Machine, domain.MachineToken, domain.User, error) {
	return domain.Machine{ID: 3, Name: "workstation"}, domain.MachineToken{ID: 4}, domain.User{ID: 5, State: "active"}, nil
}

func (secretWireMachines) TouchMachineToken(context.Context, int64, string, time.Time) error {
	return nil
}

type secretWireSessions struct {
	authports.SessionLookup
	session domain.SessionDetail
}

func (s secretWireSessions) GetSessionByCode(_ context.Context, code string) (domain.SessionDetail, error) {
	if code != s.session.Code {
		return domain.SessionDetail{}, domain.ErrNotFound
	}
	return s.session, nil
}

func (secretWireSessions) TouchSession(context.Context, int64, time.Time) error { return nil }

// secretWire is the whole router over one protected session of one machine.
type secretWire struct {
	handler http.Handler
	metrics *httpx.Metrics
	logs    *bytes.Buffer
	secret  apiv3.SessionSecret
}

func newSecretWire(t *testing.T) secretWire {
	t.Helper()
	secret, err := apiv3.GenerateSessionSecret(bytes.NewReader(bytes.Repeat([]byte{1}, apiv3.SessionSecretBytes)))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifest := `{"format": 1, "version": "1.4.2", "published_at": "2026-12-01T10:00:00Z", "key_id": "0123456789abcdef", "machines": ["workstation"],
		"targets": {"linux-amd64": {"file": "odea-linux-amd64", "sha256": "` + strings.Repeat("0", 64) + `", "size": 1, "signature": "c2lnbmF0dXJl"}}}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	clk := ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	w := secretWire{metrics: httpx.NewMetrics(nil), logs: &bytes.Buffer{}, secret: secret}
	w.handler = httpapi.NewRouter(httpapi.Dependencies{
		Auth: authapp.NewService(testhttp.NoopTxManager{}, authapp.Stores{
			Machines: secretWireMachines{},
			SessionsLookup: secretWireSessions{session: domain.SessionDetail{MachineID: 3, Session: domain.Session{
				ID: 72, Code: "guard", SecretHash: domain.HashSessionSecret(secret),
			}}},
		}, clk),
		Clock:       clk,
		Logger:      slog.New(slog.NewTextHandler(w.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Metrics:     w.metrics,
		BinariesDir: dir,
	})
	return w
}

func (w secretWire) get(path, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "https://odea.example.com"+path, nil)
	req.Header.Set("X-Odea-Token", "machine-value")
	req.Header.Set("X-Odea-Session", "guard")
	if secret != "" {
		req.Header.Set("X-Odea-Session-Secret", secret)
	}
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, req)
	return rec
}

// The header of a real request reaches the rule through the middleware.
func TestSessionSecretHeaderThroughMiddleware(t *testing.T) {
	t.Parallel()
	w := newSecretWire(t)

	rec := w.get("/api/v3/me", w.secret.Reveal())
	var me apiv3.CallerMeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil || rec.Code != http.StatusOK || me.SessionID != 72 {
		t.Fatalf("with its secret: %d %s (%v)", rec.Code, rec.Body, err)
	}
	if strings.Contains(w.logs.String(), "request refused") {
		t.Fatalf("an accepted call must log no refusal:\n%s", w.logs)
	}

	wrong := strings.Repeat("A", apiv3.SessionSecretLength)
	for _, tc := range []struct {
		secret string
		code   apiv3.RefusalCode
	}{{"", apiv3.CodeSessionSecretRequired}, {wrong, apiv3.CodeSessionSecretInvalid}} {
		w.logs.Reset()
		rec := w.get("/api/v3/me", tc.secret)
		var refusal apiv3.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || rec.Code != http.StatusUnauthorized || refusal.Error != tc.code {
			t.Fatalf("want 401 %s, got %d %s (%v)", tc.code, rec.Code, rec.Body, err)
		}
		refused := 0
		for _, line := range strings.Split(w.logs.String(), "\n") {
			if strings.Contains(line, `msg="request refused"`) {
				refused++
				if !strings.Contains(line, "error_code="+string(tc.code)) || !strings.Contains(line, "session_ref=guard") {
					t.Errorf("the refusal line misses the code or the session: %s", line)
				}
			}
		}
		if refused != 1 {
			t.Errorf("%s: want one refusal line, got %d:\n%s", tc.code, refused, w.logs)
		}
		exposition := httptest.NewRecorder()
		w.metrics.ServeHTTP(exposition, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if want := `odea_session_secret_refusals_total{code="` + string(tc.code) + `"} 1`; !strings.Contains(exposition.Body.String(), want) {
			t.Errorf("/metrics misses %s", want)
		}
		for place, text := range map[string]string{"response": rec.Body.String(), "log": w.logs.String(), "metrics": exposition.Body.String()} {
			for _, value := range []string{wrong, w.secret.Reveal(), w.secret.Hash(), "machine-value"} {
				if strings.Contains(text, value) {
					t.Errorf("%s: the %s shows a secret, a hash or a token", tc.code, place)
				}
			}
		}
	}
}

// The connector manifest resolves its reader on its own, outside the
// middleware, and never refuses it.
func TestSessionSecretHeaderThroughConnectorManifest(t *testing.T) {
	t.Parallel()
	w := newSecretWire(t)
	for _, tc := range []struct{ name, secret, machine string }{
		{"its secret", w.secret.Reveal(), "workstation"},
		{"no secret", "", "other machines"},
	} {
		rec := w.get("/api/v3/onboarding/agora/versions", tc.secret)
		var out struct {
			Machines []string `json:"machines"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s (%v)", tc.name, rec.Code, rec.Body, err)
		}
		if len(out.Machines) != 1 || out.Machines[0] != tc.machine {
			t.Errorf("%s: machines = %q, want %q", tc.name, out.Machines, tc.machine)
		}
	}
}
