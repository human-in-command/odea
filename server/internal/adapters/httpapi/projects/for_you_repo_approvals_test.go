package projects_test

import (
	"context"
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
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testui"
)

func TestForYouRepoApprovals(t *testing.T) {
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	tx := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	gwRepo := postgres.NewGatewayRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	uiRepo := postgres.NewUIRepo(pool)
	eph := postgres.NewEphemeralStore(pool, clk)

	authSvc := authapp.NewService(tx, authapp.Stores{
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
	enrSvc := machinesapp.NewEnrollmentService(tx, authRepo, machinesapp.EnrollmentStores{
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
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-repo-approvals")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	orchSvc.SetEphemeralStore(eph)
	uiSvc := testui.New(uiRepo, clk, "test-repo-approvals")

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:       "test-repo-approvals",
		Clock:         clk,
		Logger:        logger,
		DBReady:       true,
		Auth:          authSvc,
		Enrollment:    enrSvc,
		Machines:      machSvc,
		Sessions:      sessSvc,
		Messaging:     msgSvc,
		Orchestration: orchSvc,
		UI:            uiSvc,
		EventBus:      bus,
		Ephemeral:     eph,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	// 1. Setup owner user and enroll machine.
	setupResp, setupBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner",
		"email":             "owner@example.test",
		"display_name":      "Owner",
		"organization_name": "Org Repo",
		"personal_code":     "owner-secret-code-1234",
	}, map[string]string{"X-Odea-Interface": "1"})
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d body=%s", setupResp.StatusCode, string(setupBody))
	}
	var cookieHeader string
	for _, c := range setupResp.Cookies() {
		if c.Name == "__Host-odea_interface" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}
	opHeaders := map[string]string{
		"Cookie":           cookieHeader,
		"X-Odea-Interface": "1",
	}

	var ownerUserID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'owner'`).Scan(&ownerUserID); err != nil {
		t.Fatalf("lookup owner user id: %v", err)
	}

	enrResp, enrBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll", map[string]any{
		"machine": "workstation-1",
		"account": "owner",
		"kind":    "machine",
	}, nil)
	if enrResp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", enrResp.StatusCode, string(enrBody))
	}
	var enrOut struct {
		UserCode   string `json:"user_code"`
		DeviceCode string `json:"device_code"`
	}
	_ = json.Unmarshal(enrBody, &enrOut)
	appResp, appBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/admin/enrollments/"+enrOut.UserCode+"/approve", map[string]any{}, opHeaders)
	if appResp.StatusCode != http.StatusOK {
		t.Fatalf("approve enrollment status=%d body=%s", appResp.StatusCode, string(appBody))
	}
	_, tokBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{
		"device_code": enrOut.DeviceCode,
	}, nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokBody, &tokOut)
	machHeaders := map[string]string{"X-Odea-Token": tokOut.Token}

	var machineID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM machines WHERE name = 'workstation-1'`).Scan(&machineID); err != nil {
		t.Fatalf("lookup machine id: %v", err)
	}

	// Register an agent session so we can trigger an agent spawn refusal (403 repository_not_approved).
	sessResp, sessBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions", map[string]any{
		"name":        "coordinator",
		"agent_type":  "claude-code",
		"repo":        "agora",
		"adapter":     "claude-code",
		"session_key": "repo-approval-test-sess-1",
	}, machHeaders)
	if sessResp.StatusCode != http.StatusCreated && sessResp.StatusCode != http.StatusOK {
		t.Fatalf("create session status=%d body=%s", sessResp.StatusCode, string(sessBody))
	}
	var sessOut struct {
		SessionID int64 `json:"session_id"`
	}
	_ = json.Unmarshal(sessBody, &sessOut)
	agentHeaders := map[string]string{
		"X-Odea-Token":   tokOut.Token,
		"X-Odea-Session": fmt.Sprintf("%d", sessOut.SessionID),
	}

	fetchForYou := func() (int, []map[string]any) {
		t.Helper()
		resp, raw := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/for-you", nil, opHeaders)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/v3/ui/for-you status=%d body=%s", resp.StatusCode, string(raw))
		}
		var out struct {
			Badge                  int              `json:"badge"`
			UnapprovedRepositories []map[string]any `json:"unapproved_repositories"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode for-you: %v", err)
		}
		return out.Badge, out.UnapprovedRepositories
	}

	// 2. Declare claude-code installation with three repositories:
	//    - /srv/work/alpha (unapproved -> must surface)
	//    - /srv/trusted/beta (under confirmed trusted_root -> must NOT surface)
	//    - /srv/work/ignored-repo (in ignored_repositories -> must NOT surface)
	resp, raw := testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/installations", map[string]any{
		"installations": []map[string]any{
			{
				"tool":        "claude-code",
				"provider":    "anthropic",
				"account_key": "anthropic:foryou-test",
				"capabilities": map[string]any{
					"state": "confirmed",
					"repositories": []map[string]any{
						{"name": "alpha", "path": "/srv/work/alpha"},
						{"name": "beta", "path": "/srv/trusted/beta"},
						{"name": "ignored-repo", "path": "/srv/work/ignored-repo"},
					},
				},
			},
		},
	}, machHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put installations status=%d body=%s", resp.StatusCode, string(raw))
	}

	// Confirm claude-code tool and trusted_root /srv/trusted.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/choices", map[string]any{
		"tools":         map[string]string{"claude-code": "confirmed"},
		"trusted_roots": map[string]string{"/srv/trusted": "confirmed"},
	}, machHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put choices status=%d body=%s", resp.StatusCode, string(raw))
	}

	// Mark /srv/work/ignored-repo as ignored.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/machines/projects/dismiss", map[string]any{
		"machine_id": machineID,
		"key":        "/srv/work/ignored-repo",
		"ignored":    true,
	}, opHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dismiss repo status=%d body=%s", resp.StatusCode, string(raw))
	}

	// Verify GET /api/v3/ui/for-you surfaces only /srv/work/alpha.
	badge, repos := fetchForYou()
	if len(repos) != 1 {
		t.Fatalf("expected 1 unapproved repository, got %d: %+v", len(repos), repos)
	}
	if repos[0]["machine"] != "workstation-1" || repos[0]["key"] != "/srv/work/alpha" || repos[0]["name"] != "alpha" {
		t.Fatalf("unexpected unapproved repository entry: %+v", repos[0])
	}
	if badge < 1 {
		t.Fatalf("expected badge >= 1, got %d", badge)
	}

	// Verify GET /api/v3/machines also surfaces /srv/work/alpha from capabilities["repositories"]
	// with declared=true, checked=false, and repositories_to_check >= 1.
	machResp, machRaw := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/machines", nil, opHeaders)
	if machResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v3/machines status=%d body=%s", machResp.StatusCode, string(machRaw))
	}
	var machList struct {
		Machines []struct {
			Machine             string `json:"machine"`
			RepositoriesToCheck int    `json:"repositories_to_check"`
			Repositories        []struct {
				Key      string `json:"key"`
				Declared bool   `json:"declared"`
				Checked  bool   `json:"checked"`
			} `json:"repositories"`
		} `json:"machines"`
	}
	if err := json.Unmarshal(machRaw, &machList); err != nil {
		t.Fatalf("decode GET /api/v3/machines: %v", err)
	}
	foundAlphaInMachines := false
	for _, m := range machList.Machines {
		if m.Machine != "workstation-1" {
			continue
		}
		if m.RepositoriesToCheck < 1 {
			t.Fatalf("expected repositories_to_check >= 1 on workstation-1, got %d", m.RepositoriesToCheck)
		}
		for _, r := range m.Repositories {
			if r.Key == "/srv/work/alpha" {
				foundAlphaInMachines = true
				if !r.Declared || r.Checked {
					t.Fatalf("expected /srv/work/alpha declared=true checked=false, got declared=%v checked=%v", r.Declared, r.Checked)
				}
			}
		}
	}
	if !foundAlphaInMachines {
		t.Fatalf("expected /srv/work/alpha in GET /api/v3/machines response, got %s", string(machRaw))
	}

	// 3. Subscribe to owner's UI EventBus channel and trigger an agent spawn refusal
	//    (403 repository_not_approved) -> must immediately emit a UI wake and stamp requested_at.
	sub, err := bus.Subscribe(ctx, httpx.UIUserEventChannel(ownerUserID))
	if err != nil {
		t.Fatalf("subscribe user channel: %v", err)
	}
	defer sub.Close()

	clk.Current = clk.Current.Add(2 * time.Minute)
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions/launch", map[string]any{
		"machine":    "workstation-1",
		"tool":       "claude-code",
		"repository": "alpha",
		"role":       "Agent Worker",
		"because":    "test",
	}, agentHeaders)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "repository_not_approved") {
		t.Fatalf("agent spawn refusal status=%d body=%s, want 403 repository_not_approved", resp.StatusCode, string(raw))
	}

	select {
	case ev := <-sub.Events():
		if ev.Type != "repository.approval_requested" {
			t.Fatalf("expected repository.approval_requested event, got %q", ev.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for immediate UI EventBus wake on user_%d", ownerUserID)
	}

	_, reposAfterRefusal := fetchForYou()
	if len(reposAfterRefusal) != 1 || reposAfterRefusal[0]["requested_at"] == nil {
		t.Fatalf("expected requested_at populated after refusal, got %+v", reposAfterRefusal)
	}

	// 4. Approve /srv/work/alpha via POST /api/v3/ui/machines/choices -> disappears immediately.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/machines/choices", map[string]any{
		"machine_id": machineID,
		"kind":       "repository",
		"key":        "/srv/work/alpha",
		"state":      "confirmed",
	}, opHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve repo choice status=%d body=%s", resp.StatusCode, string(raw))
	}

	_, reposAfterApprove := fetchForYou()
	if len(reposAfterApprove) != 0 {
		t.Fatalf("expected 0 unapproved repositories after approval, got %+v", reposAfterApprove)
	}

	// 5. Add a second unapproved repo, exclude it via POST /api/v3/ui/machines/choices,
	//    and verify that a subsequent repository_not_approved refusal does NOT overwrite
	//    'excluded' or re-surface the card.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/installations", map[string]any{
		"installations": []map[string]any{
			{
				"tool":        "claude-code",
				"provider":    "anthropic",
				"account_key": "anthropic:foryou-test",
				"capabilities": map[string]any{
					"state": "confirmed",
					"repositories": []map[string]any{
						{"name": "alpha", "path": "/srv/work/alpha"},
						{"name": "secret", "path": "/srv/work/secret"},
					},
				},
			},
		},
	}, machHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put installations (secret) status=%d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/machines/choices", map[string]any{
		"machine_id": machineID,
		"kind":       "repository",
		"key":        "/srv/work/secret",
		"state":      "excluded",
	}, opHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exclude repo choice status=%d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions/launch", map[string]any{
		"machine":    "workstation-1",
		"tool":       "claude-code",
		"repository": "secret",
		"role":       "Agent Worker",
		"because":    "test",
	}, agentHeaders)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "repository_not_approved") {
		t.Fatalf("excluded repo spawn refusal status=%d body=%s, want 403 repository_not_approved", resp.StatusCode, string(raw))
	}

	var storedState string
	if err := pool.QueryRow(ctx, `
		SELECT state FROM inventory_choices
		WHERE machine_id = $1 AND kind = 'repository' AND key = '/srv/work/secret'
	`, machineID).Scan(&storedState); err != nil {
		t.Fatalf("query excluded choice: %v", err)
	}
	if storedState != "excluded" {
		t.Fatalf("expected inventory_choices state to remain 'excluded', got %q", storedState)
	}

	_, reposAfterExcludedRefusal := fetchForYou()
	if len(reposAfterExcludedRefusal) != 0 {
		t.Fatalf("expected excluded repo NOT to re-surface after refusal, got %+v", reposAfterExcludedRefusal)
	}

	// 6. Propose a plain folder under trusted_root via POST /api/v3/projects/propose:
	//    must persist state='detected', clear ignored_repositories, keep connector config
	//    clean, surface in For You and Machines with requested_name, and remain idempotent
	//    once confirmed.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/choices", map[string]any{
		"roots": map[string]string{"/srv/trusted": "confirmed"},
	}, machHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm root /srv/trusted status=%d body=%s", resp.StatusCode, string(raw))
	}
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/machines/projects/dismiss", map[string]any{
		"machine_id": machineID,
		"key":        "/srv/trusted/deep/plain-proj",
		"ignored":    true,
	}, opHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dismiss plain-proj status=%d body=%s", resp.StatusCode, string(raw))
	}

	clk.Current = clk.Current.Add(2 * time.Minute)
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/projects/propose", map[string]any{
		"path": "/srv/trusted/deep/plain-proj/",
		"name": "Plain Proposal",
	}, agentHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("propose plain-proj status=%d body=%s", resp.StatusCode, string(raw))
	}
	var propResp struct {
		Status string  `json:"status"`
		Key    string  `json:"key"`
		Name   string  `json:"name"`
		State  string  `json:"state"`
		ReqAt  *string `json:"requested_at"`
	}
	if err := json.Unmarshal(raw, &propResp); err != nil {
		t.Fatalf("decode propose response: %v", err)
	}
	if propResp.Status != "pending" || propResp.Key != "/srv/trusted/deep/plain-proj" || propResp.Name != "Plain Proposal" || propResp.State != "detected" || propResp.ReqAt == nil {
		t.Fatalf("unexpected propose response: %+v", propResp)
	}

	select {
	case ev := <-sub.Events():
		if ev.Type != "repository.approval_requested" {
			t.Fatalf("expected repository.approval_requested event, got %q", ev.Type)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for repository.approval_requested after propose")
	}

	// Connector config must not expose 'detected' state.
	cfgResp, cfgRaw := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/connector/config", nil, machHeaders)
	if cfgResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v3/connector/config status=%d body=%s", cfgResp.StatusCode, string(cfgRaw))
	}
	if strings.Contains(string(cfgRaw), `"detected"`) {
		t.Fatalf("connector config leaked 'detected' state: %s", string(cfgRaw))
	}

	// For You must surface the proposed plain folder with requested_name even under trusted_root.
	_, reposAfterPropose := fetchForYou()
	if len(reposAfterPropose) != 1 || reposAfterPropose[0]["key"] != "/srv/trusted/deep/plain-proj" || reposAfterPropose[0]["name"] != "Plain Proposal" {
		t.Fatalf("unexpected For You repos after propose: %+v", reposAfterPropose)
	}

	// Confirming it transitions to already_confirmed idempotently.
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/machines/choices", map[string]any{
		"machine_id": machineID,
		"kind":       "repository",
		"key":        "/srv/trusted/deep/plain-proj",
		"state":      "confirmed",
	}, opHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm proposed repo status=%d body=%s", resp.StatusCode, string(raw))
	}
	resp, raw = testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/projects/propose", map[string]any{
		"path": "/srv/trusted/deep/plain-proj",
	}, agentHeaders)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("idempotent propose status=%d body=%s", resp.StatusCode, string(raw))
	}
	if err := json.Unmarshal(raw, &propResp); err != nil || propResp.Status != "already_confirmed" || propResp.State != "confirmed" {
		t.Fatalf("expected already_confirmed/confirmed, got %+v (err=%v)", propResp, err)
	}
}
