package orchestration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

func TestWorkflowsBrainHandoffReturnAndIdleHTTPPG17(t *testing.T) {
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC)}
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
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-wf")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	handoffSvc := testorchestration.NewHandoff(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc)
	orchSvc.SetEphemeralStore(eph)
	handoffSvc.SetEphemeralStore(eph)
	runtimeSvc := testorchestration.NewRuntime(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc, handoffSvc)
	runtimeSvc.SetEphemeralStore(eph)
	uiSvc := testui.New(uiRepo, clk, "test-wf")

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:       "test-wf",
		Clock:         clk,
		Logger:        logger,
		DBReady:       true,
		Auth:          authSvc,
		Enrollment:    enrSvc,
		Machines:      machSvc,
		Sessions:      sessSvc,
		Messaging:     msgSvc,
		Orchestration: orchSvc,
		Handoffs:      handoffSvc,
		Runtime:       runtimeSvc,
		UI:            uiSvc,
		EventBus:      bus,
		Ephemeral:     eph,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	// Setup owner & enroll machine.
	setupResp, setupBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/ui/setup", map[string]any{
		"login":             "owner",
		"email":             "owner@example.test",
		"display_name":      "Owner",
		"organization_name": "Org One",
		"personal_code":     "owner-secret-code-9999",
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
		"machine": "host-one",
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
	decResp, decBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/admin/enrollments/"+enrOut.UserCode+"/approve", map[string]any{}, opHeaders)
	if decResp.StatusCode != http.StatusOK {
		t.Fatalf("approve enrollment status=%d body=%s", decResp.StatusCode, string(decBody))
	}
	tokResp, tokBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/enroll/token", map[string]any{
		"device_code": enrOut.DeviceCode,
	}, nil)
	if tokResp.StatusCode != http.StatusOK {
		t.Fatalf("enroll token status=%d body=%s", tokResp.StatusCode, string(tokBody))
	}
	var tokOut struct {
		Token     string `json:"token"`
		MachineID int64  `json:"machine_id"`
	}
	_ = json.Unmarshal(tokBody, &tokOut)
	machHeaders := map[string]string{"X-Odea-Token": tokOut.Token}

	// Declare two sessions on host-one.
	declResp, declBody := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions", map[string]any{
		"name":        "worker-one",
		"agent_type":  "gemini",
		"adapter":     "gemini",
		"repo":        "agora",
		"session_key": "wf-pred-1",
	}, machHeaders)
	if declResp.StatusCode != http.StatusCreated && declResp.StatusCode != http.StatusOK {
		t.Fatalf("declare pred status=%d body=%s", declResp.StatusCode, string(declBody))
	}
	var predOut struct {
		SessionID int64 `json:"session_id"`
	}
	_ = json.Unmarshal(declBody, &predOut)
	var predAgentID int64
	if err := pool.QueryRow(ctx, `SELECT agent_id FROM sessions WHERE id = $1`, predOut.SessionID).Scan(&predAgentID); err != nil {
		t.Fatalf("lookup pred agent_id: %v", err)
	}

	declResp2, declBody2 := testhttp.RtJSON(t, srv, http.MethodPost, "/api/v3/sessions", map[string]any{
		"name":        "worker-one",
		"agent_type":  "gemini",
		"adapter":     "gemini",
		"repo":        "agora",
		"session_key": "wf-succ-2",
	}, machHeaders)
	if declResp2.StatusCode != http.StatusCreated && declResp2.StatusCode != http.StatusOK {
		t.Fatalf("declare succ status=%d body=%s", declResp2.StatusCode, string(declBody2))
	}
	var succOut struct {
		SessionID int64 `json:"session_id"`
	}
	_ = json.Unmarshal(declBody2, &succOut)

	// 1. P0-01 via HTTP: manual compaction action must never be returned by connector actions poll.
	t.Run("ConnectorActionsPollNeverClaimsCompact", func(t *testing.T) {
		var compactID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, parameters, requested_at)
			VALUES ('odea/session.compact', $1, 'operator', 'owner', 1, 'requested', '{"lane":"human"}'::jsonb, $2)
			RETURNING id
		`, predOut.SessionID, clk.Current).Scan(&compactID); err != nil {
			t.Fatalf("insert compact action: %v", err)
		}

		pollResp, pollBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/connector/actions?wait=1", nil, machHeaders)
		if pollResp.StatusCode != http.StatusOK {
			t.Fatalf("poll actions status=%d body=%s", pollResp.StatusCode, string(pollBody))
		}
		var pollOut struct {
			Actions []map[string]any `json:"actions"`
		}
		_ = json.Unmarshal(pollBody, &pollOut)
		for _, a := range pollOut.Actions {
			if a["type"] == "odea/session.compact" {
				t.Fatalf("connector actions poll claimed compact action: %+v", a)
			}
		}
		var st string
		if err := pool.QueryRow(ctx, `SELECT state FROM actions WHERE id = $1`, compactID).Scan(&st); err != nil {
			t.Fatalf("read compact state: %v", err)
		}
		if st != "requested" {
			t.Fatalf("compact action state = %q, want 'requested'", st)
		}
	})

	// 2. P0-06: handoffToJSON emits feedback (silent), and idle metrics trigger FinishHandoffIfIdle.
	t.Run("HandoffFeedbackAndFinishOnIdleTransition", func(t *testing.T) {
		var handoffID int64
		doneAt := clk.Current.Add(-15 * time.Minute)
		waitAt := clk.Current.Add(-1 * time.Minute)
		if err := pool.QueryRow(ctx, `
			INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id,
			                      successor_session_id, handoff_note, trigger_kind, requested_at, done_at, wait_ends_at)
			VALUES ($1, $2, 'done', 'operator', 'owner', $3, $4, 'handoff note', 'manual', $5, $6, $7)
			RETURNING id
		`, predOut.SessionID, predAgentID, ownerUserID, succOut.SessionID,
			clk.Current.Add(-20*time.Minute), doneAt, waitAt).Scan(&handoffID); err != nil {
			t.Fatalf("insert done pending-end handoff: %v", err)
		}

		// GET /api/v3/ui/handoffs should include feedback.state == "silent".
		listResp, listBody := testhttp.RtJSON(t, srv, http.MethodGet, "/api/v3/ui/handoffs", nil, opHeaders)
		if listResp.StatusCode != http.StatusOK {
			t.Fatalf("list ui handoffs status=%d body=%s", listResp.StatusCode, string(listBody))
		}
		var listOut struct {
			Handoffs []map[string]any `json:"handoffs"`
		}
		_ = json.Unmarshal(listBody, &listOut)
		foundSilent := false
		for _, h := range listOut.Handoffs {
			if int64(h["id"].(float64)) == handoffID {
				fb, _ := h["feedback"].(map[string]any)
				if fb != nil && fb["state"] == "silent" {
					foundSilent = true
				}
			}
		}
		if !foundSilent {
			t.Fatalf("expected handoff %d with feedback.state=silent in %s", handoffID, string(listBody))
		}

		// POST /api/v3/connector/sessions/metrics with in_turn=false triggers FinishHandoffIfIdle.
		inTurnFalse := false
		metResp, metBody := testhttp.RtJSON(t, srv, http.MethodPut, "/api/v3/connector/sessions/metrics", map[string]any{
			"sessions": []map[string]any{
				{
					"session_id": predOut.SessionID,
					"tool":       "gemini",
					"metrics": map[string]any{
						"in_turn": inTurnFalse,
					},
				},
			},
		}, machHeaders)
		if metResp.StatusCode != http.StatusOK {
			t.Fatalf("connector metrics status=%d body=%s", metResp.StatusCode, string(metBody))
		}

		var endMode string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(end_mode, '') FROM handoffs WHERE id = $1`, handoffID).Scan(&endMode); err != nil {
			t.Fatalf("read handoff end_mode: %v", err)
		}
		if endMode == "pending" || endMode == "" {
			t.Fatalf("expected FinishHandoffIfIdle to finalize end_mode on idle transition, got %q", endMode)
		}

		// POST /api/v3/ui/handoffs/{id}/seen also emits feedback.
		seenResp, seenBody := testhttp.RtJSON(t, srv, http.MethodPost, fmt.Sprintf("/api/v3/ui/handoffs/%d/seen", handoffID), map[string]any{}, opHeaders)
		if seenResp.StatusCode != http.StatusOK {
			t.Fatalf("mark seen status=%d body=%s", seenResp.StatusCode, string(seenBody))
		}
		var seenOut struct {
			Handoff map[string]any `json:"handoff"`
		}
		_ = json.Unmarshal(seenBody, &seenOut)
		fb, _ := seenOut.Handoff["feedback"].(map[string]any)
		if fb == nil || fb["state"] != "silent" {
			t.Fatalf("expected feedback.state=silent on mark seen response, got %s", string(seenBody))
		}
	})
}
