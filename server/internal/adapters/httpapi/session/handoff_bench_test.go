package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testui"
	"odea/shared/apiv3"
)

type handoffBench struct {
	pool          *pgxpool.Pool
	srv           *httptest.Server
	token         string
	opHeaders     map[string]string
	declare       func(actionID int64, sessionKey string, extra map[string]any) (int64, string)
	handoffAction func(predecessorID int64, note string, secret apiv3.SessionSecret) int64
}

func newHandoffBench(t *testing.T) handoffBench {
	t.Helper()
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)}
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
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-golden")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	handoffSvc := testorchestration.NewHandoff(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc)
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)
	handoffSvc.SetEphemeralStore(eph)
	uiSvc := testui.New(uiRepo, clk, "test-golden")

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:    "test-golden",
		Clock:      clk,
		Logger:     logger,
		DBReady:    true,
		Auth:       authSvc,
		Enrollment: enrSvc,
		Machines:   machSvc,
		Sessions:   sessSvc,
		Messaging:  msgSvc,
		Launches:   orchSvc,
		Handoffs:   handoffSvc,
		UI:         uiSvc,
		EventBus:   bus,
		Ephemeral:  eph,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	// Setup owner, machine, installations and quotas (same shape as the
	// model-selection levels test, so arbitration has measured candidates).
	setupResp, _ := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner",
		"email":             "owner@example.test",
		"display_name":      "Owner",
		"organization_name": "Org Golden",
		"personal_code":     "golden-secret-code-9999",
	}, map[string]string{"X-Odea-Interface": "1"})
	if setupResp.StatusCode != http.StatusCreated {
		t.Fatalf("setup status=%d", setupResp.StatusCode)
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

	enrResp, enrBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll", map[string]any{
		"machine": "workstation-golden",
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
		t.Fatalf("approve status=%d body=%s", appResp.StatusCode, string(appBody))
	}
	_, tokBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{
		"device_code": enrOut.DeviceCode,
	}, nil)
	var tokOut struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokBody, &tokOut)
	machHeaders := map[string]string{"X-Odea-Token": tokOut.Token}

	instResp, instBody := testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/installations", map[string]any{
		"installations": []map[string]any{
			{
				"tool":        "claude-code",
				"version":     "2.1.0",
				"provider":    "anthropic",
				"account_key": "anthropic:golden-test",
				"capabilities": map[string]any{
					"models": []string{"claude-haiku-5-5", "claude-sonnet-5-5", "claude-opus-5-5", "claude-fable-5-2"},
				},
			},
			{
				"tool":        "gemini",
				"version":     "1.5.0",
				"provider":    "google",
				"account_key": "google:golden-test",
				"capabilities": map[string]any{
					"models": []string{"gemini-4-hydrogen-medium", "gemini-4-neon-medium", "gemini-4-neon-high", "gemini-4-neon-xhigh"},
				},
			},
		},
	}, machHeaders)
	if instResp.StatusCode != http.StatusOK {
		t.Fatalf("put installations status=%d body=%s", instResp.StatusCode, string(instBody))
	}

	u15, u40 := 15.0, 40.0
	resetsAt := clk.Current.Add(3 * time.Hour).UTC().Format(time.RFC3339)
	qResp, qBody := testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/quotas", map[string]any{
		"quotas": []map[string]any{
			{"provider": "anthropic", "account_key": "anthropic:golden-test", "scope": "", "window_name": "5h", "utilization": u15, "resets_at": resetsAt},
			{"provider": "google", "account_key": "google:golden-test", "scope": "gemini", "window_name": "5h", "utilization": u40, "resets_at": resetsAt},
		},
	}, machHeaders)
	if qResp.StatusCode != http.StatusOK {
		t.Fatalf("put quotas status=%d body=%s", qResp.StatusCode, string(qBody))
	}

	declare := func(actionID int64, sessionKey string, extra map[string]any) (int64, string) {
		t.Helper()
		claimResp, claimBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/connector/actions?wait=0", nil, machHeaders)
		if claimResp.StatusCode != http.StatusOK {
			t.Fatalf("claim actions status=%d body=%s", claimResp.StatusCode, string(claimBody))
		}
		resResp, resBody := testhttp.RtJSON(t, srv, http.MethodPost, fmt.Sprintf("/api/v3/connector/actions/%d/result", actionID), map[string]any{
			"status": "done",
			"detail": "job " + sessionKey,
			"data":   map[string]any{"session_key": sessionKey, "job": sessionKey},
		}, machHeaders)
		if resResp.StatusCode != http.StatusOK {
			t.Fatalf("action result %d status=%d body=%s", actionID, resResp.StatusCode, string(resBody))
		}
		var tool string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(parameters->>'tool', '') FROM actions WHERE id = $1`, actionID).Scan(&tool); err != nil {
			t.Fatalf("read action %d tool: %v", actionID, err)
		}
		if tool == "" {
			tool = "gemini"
		}
		declaration := map[string]any{
			"agent_type":  tool,
			"adapter":     tool,
			"name":        "golden-" + tool,
			"repo":        "agora",
			"session_key": sessionKey,
			"action_id":   actionID,
			"wake_mode":   "push",
		}
		maps.Copy(declaration, extra)
		declResp, declBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions", declaration, machHeaders)
		if declResp.StatusCode != http.StatusOK {
			t.Fatalf("declare session %s status=%d body=%s", sessionKey, declResp.StatusCode, string(declBody))
		}
		var declOut struct {
			SessionID int64  `json:"session_id"`
			Code      string `json:"code"`
		}
		_ = json.Unmarshal(declBody, &declOut)
		if declOut.SessionID <= 0 {
			t.Fatalf("declare session %s returned no session id: %s", sessionKey, string(declBody))
		}
		return declOut.SessionID, declOut.Code
	}

	// handoffAction deposits a handoff note for predecessorID and returns the
	// successor spawn action id the deposit created.
	handoffAction := func(predecessorID int64, note string, secret apiv3.SessionSecret) int64 {
		t.Helper()
		headers := map[string]string{
			"X-Odea-Token":   tokOut.Token,
			"X-Odea-Session": fmt.Sprintf("%d", predecessorID),
		}
		if secret != "" {
			headers[apiv3.SessionSecretHeader] = string(secret)
		}
		depResp, depBody := testhttp.RtJSON(t, srv, http.MethodPost, fmt.Sprintf("/api/v3/sessions/%d/handoff-note", predecessorID), map[string]any{
			"note": note,
		}, headers)
		if depResp.StatusCode != http.StatusOK {
			t.Fatalf("deposit handoff note for %d status=%d body=%s", predecessorID, depResp.StatusCode, string(depBody))
		}
		var actionID *int64
		if err := pool.QueryRow(ctx, `
			SELECT action_id FROM handoffs WHERE session_id = $1 ORDER BY id DESC LIMIT 1
		`, predecessorID).Scan(&actionID); err != nil {
			t.Fatalf("read handoff action for %d: %v", predecessorID, err)
		}
		if actionID == nil || *actionID <= 0 {
			t.Fatalf("handoff for %d created no launch action", predecessorID)
		}
		return *actionID
	}

	return handoffBench{pool: pool, srv: srv, token: tokOut.Token, opHeaders: opHeaders, declare: declare, handoffAction: handoffAction}
}
