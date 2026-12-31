package launch_test

import (
	"bytes"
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
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
)

func TestAntiNoiseSilentEventsFilteredFromDelivery(t *testing.T) {
	pool, bus := testhttp.StartConnectorTestPG(t)
	ctx := context.Background()

	clk := ports.RealClock{}
	tx := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)
	gwRepo := postgres.NewGatewayRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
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
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-antinoise")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)

	handler := httpapi.NewRouter(httpapi.Dependencies{
		Ephemeral:  eph,
		Version:    "test-antinoise",
		Clock:      clk,
		Logger:     slog.New(slog.NewJSONHandler(io.Discard, nil)),
		DBReady:    true,
		Auth:       authSvc,
		Enrollment: enrSvc,
		Machines:   machSvc,
		Sessions:   sessSvc,
		Messaging:  msgSvc,
		Launches:   orchSvc,
		EventBus:   bus,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	client := &testhttp.TestClient{T: t, BaseURL: srv.URL, HTTP: &http.Client{Timeout: 15 * time.Second}}

	setupReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v3/ui/setup", bytes.NewReader([]byte(`{
		"login": "owner", "email": "owner@example.test", "display_name": "Owner",
		"organization_name": "Test Org", "personal_code": "super-secret-code-1234"
	}`)))
	setupReq.Header.Set("Content-Type", "application/json")
	setupReq.Header.Set("X-Odea-Interface", "1")
	setupResp, err := client.HTTP.Do(setupReq)
	if err != nil {
		t.Fatalf("setup request: %v", err)
	}
	setupResp.Body.Close()
	var opCookie string
	for _, ck := range setupResp.Cookies() {
		if ck.Name == "__Host-odea_interface" {
			opCookie = ck.Name + "=" + ck.Value
		}
	}
	opHeaders := map[string]string{"Cookie": opCookie, "X-Odea-Interface": "1"}

	enr := client.MustJSON(http.MethodPost, "/api/v3/enroll", nil, map[string]any{
		"machine": "workstation", "account": "owner", "kind": "machine",
	}, http.StatusCreated)
	client.MustJSON(http.MethodPost, "/api/v3/admin/enrollments/"+enr["user_code"].(string)+"/approve", opHeaders, map[string]any{}, http.StatusOK)
	tok := client.MustJSON(http.MethodPost, "/api/v3/enroll/token", nil, map[string]any{
		"device_code": enr["device_code"].(string),
	}, http.StatusOK)
	machHeaders := map[string]string{"X-Odea-Token": tok["token"].(string)}

	s1 := client.MustJSON(http.MethodPost, "/api/v3/sessions", machHeaders, map[string]any{
		"name": "sender", "agent_type": "claude-code", "repo": "demo",
	}, http.StatusOK)
	s2 := client.MustJSON(http.MethodPost, "/api/v3/sessions", machHeaders, map[string]any{
		"name": "receiver", "agent_type": "claude-code", "repo": "demo",
	}, http.StatusOK)
	s1Headers := map[string]string{"X-Odea-Token": tok["token"].(string), "X-Odea-Session": s1["code"].(string)}

	th := client.MustJSON(http.MethodPost, "/api/v3/threads", s1Headers, map[string]any{
		"subject":      "Anti-noise delivery filter",
		"participants": []string{"receiver@workstation#" + s2["code"].(string)},
	}, http.StatusCreated)
	threadID := int64(th["id"].(float64))

	var ownerUserID, recvAgentID, recvSessionID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE login = 'owner'`).Scan(&ownerUserID); err != nil {
		t.Fatalf("query owner: %v", err)
	}
	recvSessionID = int64(s2["session_id"].(float64))
	if err := pool.QueryRow(ctx, `SELECT agent_id FROM sessions WHERE id = $1`, recvSessionID).Scan(&recvAgentID); err != nil {
		t.Fatalf("query receiver agent: %v", err)
	}

	// Insert all 14 silent system event variants directly into messages.
	silentEvents := []struct {
		event string
		data  map[string]any
	}{
		{"renamed", map[string]any{"session": "sender#abc", "role": "new-role"}},
		{"renamed", map[string]any{"access": "free"}},
		{"document", map[string]any{"files": 3, "title": "Deck"}},
		{"document", map[string]any{"archive_doc": "archiver", "title": "Doc"}},
		{"document", map[string]any{"pin_doc": "pin", "title": "Doc"}},
		{"document", map[string]any{"version": 2, "title": "Doc"}},
		{"block_status", map[string]any{"block": 1, "label": "kept"}},
		{"block_remark", map[string]any{"block": 1, "excerpt": "hello"}},
		{"document_remark", map[string]any{"document": 5, "title": "Spec"}},
		{"effort", map[string]any{"session": "sender#abc", "level": "high"}},
		{"end_warned", map[string]any{"session": "sender#abc", "minutes": 5}},
		{"waiting_turn", map[string]any{"session": "sender#abc", "messages": []int{1}}},
		{"goal", map[string]any{"confirmed": true, "goal": "Ship cleanly", "qui": "sender@workstation"}},
		{"invited", map[string]any{"successor": "sender#xyz", "previous": "sender#abc"}},
		{"invited", map[string]any{"provider_label": "Anthropic", "session": "sender#abc"}},
	}

	silentIDs := make(map[int64]string, len(silentEvents))
	for i, ev := range silentEvents {
		raw, _ := json.Marshal(ev.data)
		msg, err := msgRepo.CreateMessage(ctx, domain.Message{
			ThreadID:    threadID,
			OwnerUserID: &ownerUserID,
			Kind:        domain.MessageKindSystem,
			Content:     fmt.Sprintf("silent-%d", i),
			Event:       ev.event,
			EventData:   raw,
			CreatedAt:   time.Now().UTC(),
		})
		if err != nil {
			t.Fatalf("insert silent event %s: %v", ev.event, err)
		}
		silentIDs[msg.ID] = ev.event
	}

	// Insert 3 non-silent system events that MUST still be delivered.
	deliveredEvents := []struct {
		event string
		data  map[string]any
	}{
		{"renamed", map[string]any{"old": "Old subject", "new": "New subject"}},
		{"document", map[string]any{"title": "Architecture Spec", "by": "sender@workstation"}},
		{"invited", map[string]any{"invite": "other@workstation", "by": "sender@workstation"}},
	}
	wantDelivered := make(map[int64]bool, len(deliveredEvents))
	for i, ev := range deliveredEvents {
		raw, _ := json.Marshal(ev.data)
		msg, err := msgRepo.CreateMessage(ctx, domain.Message{
			ThreadID:    threadID,
			OwnerUserID: &ownerUserID,
			Kind:        domain.MessageKindSystem,
			Content:     fmt.Sprintf("delivered-%d", i),
			Event:       ev.event,
			EventData:   raw,
			CreatedAt:   time.Now().UTC(),
		})
		if err != nil {
			t.Fatalf("insert delivered event %s: %v", ev.event, err)
		}
		wantDelivered[msg.ID] = true
	}

	items, err := orchRepo.FetchUndeliveredItems(ctx, domain.DeliverySessionState{
		SessionID: recvSessionID,
		AgentID:   recvAgentID,
	}, 0, 0, 100)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}

	gotIDs := make(map[int64]bool, len(items))
	for _, it := range items {
		if it.Kind != "message" {
			continue
		}
		if evName, isSilent := silentIDs[it.MessageID]; isSilent {
			t.Errorf("silent system event %q (msg %d) was delivered: %+v", evName, it.MessageID, it)
		}
		gotIDs[it.MessageID] = true
	}
	for id := range wantDelivered {
		if !gotIDs[id] {
			t.Errorf("expected non-silent system event msg %d to be delivered, but it was filtered", id)
		}
	}
}
