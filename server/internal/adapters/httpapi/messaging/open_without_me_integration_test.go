package messaging_test

import (
	"context"
	"encoding/json"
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
	"odea/server/internal/testorchestration"
	"odea/server/internal/testui"
)

// TestOpenWithoutMeOverHTTPPG opens a thread over POST /api/v3/threads with
// without_me on real PostgreSQL: the creating session is not entered in the
// thread, and naming one other participant only is refused.
func TestOpenWithoutMeOverHTTPPG(t *testing.T) {
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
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
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-without-me")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)
	uiSvc := testui.New(uiRepo, clk, "test-without-me")

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:    "test-without-me",
		Clock:      clk,
		Logger:     logger,
		DBReady:    true,
		Auth:       authSvc,
		Enrollment: enrSvc,
		Machines:   machSvc,
		Sessions:   sessSvc,
		Messaging:  msgSvc,
		Launches:   orchSvc,
		UI:         uiSvc,
		EventBus:   bus,
		Ephemeral:  eph,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	setupResp, setupBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner",
		"email":             "owner@example.test",
		"display_name":      "Owner",
		"organization_name": "Org Without Me",
		"personal_code":     "owner-secret-code-9999",
	}, map[string]string{"X-Odea-Interface": "1"})
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d body=%s", setupResp.StatusCode, string(setupBody))
	}
	var cookie string
	for _, c := range setupResp.Cookies() {
		if c.Name == "__Host-odea_interface" {
			cookie = c.Name + "=" + c.Value
		}
	}
	opHeaders := map[string]string{"Cookie": cookie, "X-Odea-Interface": "1"}

	// A machine enrolled and approved by the owner, then three agent sessions on it.
	enrResp, enrBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll", map[string]any{
		"machine": "workstation",
		"account": "owner",
		"kind":    "machine",
	}, nil)
	if enrResp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll status=%d body=%s", enrResp.StatusCode, string(enrBody))
	}
	var enr map[string]any
	if err := json.Unmarshal(enrBody, &enr); err != nil {
		t.Fatalf("decode enroll: %v", err)
	}
	approveResp, approveBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/admin/enrollments/"+enr["user_code"].(string)+"/approve", nil, opHeaders)
	if approveResp.StatusCode != http.StatusOK {
		t.Fatalf("approve status=%d body=%s", approveResp.StatusCode, string(approveBody))
	}
	tokResp, tokBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{
		"device_code": enr["device_code"].(string),
	}, nil)
	if tokResp.StatusCode != http.StatusOK {
		t.Fatalf("enroll token status=%d body=%s", tokResp.StatusCode, string(tokBody))
	}
	var tok map[string]any
	if err := json.Unmarshal(tokBody, &tok); err != nil {
		t.Fatalf("decode token: %v", err)
	}
	machHeaders := map[string]string{"X-Odea-Token": tok["token"].(string)}

	openSess := func(name string) map[string]string {
		resp, body := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions", map[string]any{
			"name":       name,
			"agent_type": "claude-code",
			"repo":       "demo",
			"role":       name,
		}, machHeaders)
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
			t.Fatalf("open session %s status=%d body=%s", name, resp.StatusCode, string(body))
		}
		var out map[string]any
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("decode session %s: %v", name, err)
		}
		return map[string]string{
			"X-Odea-Token":   tok["token"].(string),
			"X-Odea-Session": out["code"].(string),
		}
	}
	creatorHeaders := openSess("creator")
	openSess("bob")
	openSess("carol")

	// Opened without the creator: 201, and the creator is in no row of the thread.
	openResp, openBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Opened for others",
		"participants": []string{"bob@workstation", "carol@workstation"},
		"without_me":   true,
	}, creatorHeaders)
	if openResp.StatusCode != http.StatusCreated {
		t.Fatalf("open without_me status=%d body=%s", openResp.StatusCode, string(openBody))
	}
	var opened map[string]any
	if err := json.Unmarshal(openBody, &opened); err != nil {
		t.Fatalf("decode thread: %v", err)
	}
	threadID := int64(opened["id"].(float64))

	var creatorRows, otherRows int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM thread_participants tp JOIN agents a ON a.id = tp.agent_id
		WHERE tp.thread_id = $1 AND a.name = 'creator'`, threadID).Scan(&creatorRows); err != nil {
		t.Fatalf("count creator rows: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM thread_participants WHERE thread_id = $1`, threadID).Scan(&otherRows); err != nil {
		t.Fatalf("count participant rows: %v", err)
	}
	if creatorRows != 0 {
		t.Fatalf("the creator has %d participant row(s) in a thread opened without it", creatorRows)
	}
	if otherRows != 2 {
		t.Fatalf("participant rows = %d, want 2 (bob and carol)", otherRows)
	}

	// One other participant only: refused, nothing opened.
	oneResp, oneBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/threads", map[string]any{
		"subject":      "Too few",
		"participants": []string{"bob@workstation"},
		"without_me":   true,
	}, creatorHeaders)
	if oneResp.StatusCode < 400 || oneResp.StatusCode >= 500 {
		t.Fatalf("one other participant: status=%d body=%s, want a 4xx refusal", oneResp.StatusCode, string(oneBody))
	}
	if !strings.Contains(string(oneBody), "not_enough_participants") {
		t.Fatalf("refusal does not name not_enough_participants: %s", string(oneBody))
	}
}
