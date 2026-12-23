package session_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testpg"
	"odea/server/internal/testui"
)

func TestCapabilitiesMarkdownDocumentsGoalCompass(t *testing.T) {
	router := httpapi.NewRouter(httpapi.Dependencies{})
	req := httptest.NewRequest(http.MethodGet, "/api/v3/capabilities.md", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v3/capabilities.md status=%d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"stable compass", "targeted thread", "ongoing thread"} {
		if !strings.Contains(strings.ToLower(body), want) {
			t.Errorf("capabilities.md missing %q", want)
		}
	}
}

func TestGoalEndpointsReturnNonBlockingHint(t *testing.T) {
	pool := testpg.NewDatabase(t)

	clk := &testhttp.MutableTestClock{Current: time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)}
	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	gwRepo := postgres.NewGatewayRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)
	ephemeral := postgres.NewEphemeralStore(pool, clk)
	bus := &testhttp.RecordingEventBus{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authSvc := authapp.NewService(txMgr, authapp.Stores{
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
		Machines:        machRepo,
		SessionsLookup:  sessRepo,
		Gateways:        gwRepo,
	}, clk)
	enrSvc := machinesapp.NewEnrollmentService(txMgr, authRepo, machinesapp.EnrollmentStores{
		Machines:           machRepo,
		Tokens:             machRepo,
		Lifecycle:          machRepo,
		Enrollments:        machRepo,
		Decisions:          machRepo,
		Codes:              machRepo,
		NameChecks:         machRepo,
		Installed:          machRepo,
		InstallationTokens: machRepo,
	}, clk)
	machSvc := machinesapp.NewService(machinesapp.Stores{
		Machines:          machRepo,
		Overview:          machRepo,
		OverviewInventory: machRepo,
		OverviewAccounts:  machRepo,
		RepoApprovals:     machRepo,
		RepoInventory:     machRepo,
		RepoProposals:     machRepo,
		AdminDetails:      machRepo,
	})
	sessionSvc := testhttp.NewTestSessionService(txMgr, sessRepo, ephemeral, clk, "test-goal-hint")
	msgSvc := testmessaging.New(txMgr, msgRepo, authRepo, bus, clk)
	uiSvc := testui.New(uiRepo, clk, "test-goal-hint")

	router := httpapi.NewRouter(httpapi.Dependencies{
		Version:    "test-goal-hint",
		Logger:     logger,
		DBReady:    true,
		Auth:       authSvc,
		Enrollment: enrSvc,
		Machines:   machSvc,
		Sessions:   sessionSvc,
		Messaging:  msgSvc,
		UI:         uiSvc,
		Clock:      clk,
		EventBus:   bus,
		Ephemeral:  ephemeral,
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	doJSON := func(method, path string, payload any, headers map[string]string, cookies []*http.Cookie) (*http.Response, map[string]any) {
		t.Helper()
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		req, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("do %s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	setupResp, _ := doJSON(http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "operator",
		"email":             "operator@example.test",
		"display_name":      "Operator",
		"organization_name": "Test Org",
		"personal_code":     "secret-pass-1234",
	}, map[string]string{"X-Odea-Interface": "1"}, nil)
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d", setupResp.StatusCode)
	}
	opCookies := setupResp.Cookies()
	opHeaders := map[string]string{"X-Odea-Interface": "1"}

	instResp, instBody := doJSON(http.MethodPost, "/api/v3/ui/installations", map[string]any{}, opHeaders, opCookies)
	if instResp.StatusCode != http.StatusCreated {
		t.Fatalf("create installation code status=%d body=%v", instResp.StatusCode, instBody)
	}
	exchResp, exchBody := doJSON(http.MethodPost, "/api/v3/enroll/installation", map[string]any{
		"code":    instBody["code"],
		"machine": "box-goalhint",
	}, nil, nil)
	if exchResp.StatusCode != http.StatusOK {
		t.Fatalf("exchange code status=%d body=%v", exchResp.StatusCode, exchBody)
	}
	machToken, _ := exchBody["token"].(string)
	sessResp, sessBody := doJSON(http.MethodPost, "/api/v3/sessions", map[string]any{
		"name":        "worker",
		"agent_type":  "claude-code",
		"repo":        "acme/app",
		"role":        "coder",
		"adapter":     "claude-code",
		"session_key": "conv-goalhint-1",
	}, map[string]string{"X-Odea-Token": machToken}, nil)
	if sessResp.StatusCode != http.StatusOK && sessResp.StatusCode != http.StatusCreated {
		t.Fatalf("declare session status=%d body=%v", sessResp.StatusCode, sessBody)
	}
	sessCode, _ := sessBody["code"].(string)
	sessHeaders := map[string]string{
		"X-Odea-Token":   machToken,
		"X-Odea-Session": sessCode,
	}

	peerResp, peerBody := doJSON(http.MethodPost, "/api/v3/sessions", map[string]any{
		"name":        "peer",
		"agent_type":  "claude-code",
		"repo":        "acme/app",
		"role":        "reviewer",
		"adapter":     "claude-code",
		"session_key": "conv-goalhint-2",
	}, map[string]string{"X-Odea-Token": machToken}, nil)
	if peerResp.StatusCode != http.StatusOK && peerResp.StatusCode != http.StatusCreated {
		t.Fatalf("declare peer session status=%d body=%v", peerResp.StatusCode, peerBody)
	}

	// 1. POST /api/v3/threads with volatile goal -> 201 Created + non-blocking hint.
	resp, body := doJSON(http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Volatile create test",
		"goal":         "In progress: ABC-12, ABC-13",
		"participants": []string{"peer@box-goalhint"},
	}, sessHeaders, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v3/threads status=%d want 201 body=%v", resp.StatusCode, body)
	}
	hint, _ := body["hint"].(string)
	if hint == "" {
		t.Fatalf("expected non-empty hint on volatile POST /api/v3/threads, got %v", body)
	}
	threadID := int64(body["id"].(float64))

	// 2. POST /api/v3/threads/{id}/goal with volatile goal -> 200 OK + non-blocking hint.
	resp, body = doJSON(http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/goal", threadID), map[string]any{
		"goal": "Done: login; next: billing",
	}, sessHeaders, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /threads/{id}/goal status=%d want 200 body=%v", resp.StatusCode, body)
	}
	if body["goal"] != "Done: login; next: billing" {
		t.Fatalf("goal not persisted: %v", body["goal"])
	}
	if h, _ := body["hint"].(string); h == "" {
		t.Fatalf("expected non-empty hint on volatile POST /threads/{id}/goal, got %v", body)
	}

	// 3. PATCH /api/v3/threads/{id}/goal with clean goal -> 200 OK, no hint.
	resp, body = doJSON(http.MethodPatch, fmt.Sprintf("/api/v3/threads/%d/goal", threadID), map[string]any{
		"goal": "Implement OAuth login flow",
	}, sessHeaders, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /threads/{id}/goal status=%d want 200 body=%v", resp.StatusCode, body)
	}
	if _, hasHint := body["hint"]; hasHint {
		t.Fatalf("expected no hint on clean goal, got %v", body["hint"])
	}

	// 4. PUT /api/v3/threads/{id}/goal with volatile goal -> 200 OK + non-blocking hint.
	resp, body = doJSON(http.MethodPut, fmt.Sprintf("/api/v3/threads/%d/goal", threadID), map[string]any{
		"goal": "En cours : migration SQL",
	}, sessHeaders, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /threads/{id}/goal status=%d want 200 body=%v", resp.StatusCode, body)
	}
	if h, _ := body["hint"].(string); h == "" {
		t.Fatalf("expected non-empty hint on volatile PUT /threads/{id}/goal, got %v", body)
	}
}
