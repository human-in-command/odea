package testserver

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

	"github.com/jackc/pgx/v5/pgxpool"

	"odea/server/internal/adapters/httpapi"
	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	machinesapp "odea/server/internal/app/machines"
	memoryapp "odea/server/internal/app/memory"
	runtimeapp "odea/server/internal/app/runtime"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/testhttp"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testui"
	"odea/server/internal/testworker"
)

// W3Harness wires the full stack against PostgreSQL 17 with a controllable
// clock, an enrolled machine and a signed-in owner.
type W3Harness struct {
	Pool        *pgxpool.Pool
	Clk         *testhttp.MutableClock
	Srv         *httptest.Server
	OpHeaders   map[string]string
	MachHeaders map[string]string
	OwnerUserID int64
	MachineID   int64
	Logs        *LogSink
	SecretKeys  domain.SecretKeyRing
	Orch        *launchapp.Service
	Runtime     *runtimeapp.Service
	Worker      *workerapp.Service
	eph         httpapi.EphemeralStore
	Bus         *testhttp.HookBus
}

func (h *W3Harness) MachineActor() domain.Actor {
	return domain.Actor{Kind: domain.ActorMachine, MachineID: h.MachineID, MachineName: "workstation", UserID: h.OwnerUserID}
}

func (h *W3Harness) SessionHeaders(code string) map[string]string {
	return map[string]string{"X-Odea-Token": h.MachHeaders["X-Odea-Token"], "X-Odea-Session": code}
}

// DeclareSession declares a session and returns its ID, code and agent ID.
func (h *W3Harness) DeclareSession(t *testing.T, name string) (sid int64, code string, agentID int64) {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/sessions", map[string]any{
		"agent_type": "claude-code", "name": name, "repo": "w3-repo", "cwd": "/home/dev/w3",
		"role": name, "adapter": "claude-code", "wake_mode": "push",
	}, h.MachHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("declare %s status=%d body=%s", name, resp.StatusCode, string(raw))
	}
	var out struct {
		SessionID int64  `json:"session_id"`
		ID        int64  `json:"id"`
		Code      string `json:"code"`
		Session   struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		} `json:"session"`
	}
	_ = json.Unmarshal(raw, &out)
	sid, code = out.SessionID, out.Code
	if sid == 0 {
		sid = out.ID
	}
	if sid == 0 {
		sid, code = out.Session.ID, out.Session.Code
	}
	if sid == 0 || code == "" {
		t.Fatalf("declare %s: bad payload %s", name, string(raw))
	}
	if err := h.Pool.QueryRow(context.Background(), `SELECT agent_id FROM sessions WHERE id = $1`, sid).Scan(&agentID); err != nil {
		t.Fatalf("agent of session %d: %v", sid, err)
	}
	return sid, code, agentID
}

// OpenThread opens a thread as the owner with the given session handles.
func (h *W3Harness) OpenThread(t *testing.T, subject string, teamID int64, participants ...string) int64 {
	t.Helper()
	body := map[string]any{"subject": subject, "participants": participants}
	if teamID > 0 {
		body["team_id"] = teamID
	}
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, "/api/v3/threads", body, h.OpHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("open thread status=%d body=%s", resp.StatusCode, string(raw))
	}
	var out struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(raw, &out)
	return out.ID
}

func (h *W3Harness) TeamID(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := h.Pool.QueryRow(context.Background(), `SELECT id FROM teams ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatalf("lookup team: %v", err)
	}
	return id
}

func (h *W3Harness) GrantAvailability(t *testing.T, agentID, teamID int64, direction string, sessionID int64) {
	t.Helper()
	if _, err := h.Pool.Exec(context.Background(), `
		INSERT INTO availabilities (agent_id, team_id, direction, granted_by, liaison_session_id)
		VALUES ($1, $2, $3, $4, $5)`, agentID, teamID, direction, h.OwnerUserID, sessionID); err != nil {
		t.Fatalf("grant availability: %v", err)
	}
}

// Deliver returns the contents of the message items delivered to a session
// after the given cursor, and the last cursor.
func (h *W3Harness) Deliver(t *testing.T, sessionID int64, after string) (items []domain.DeliveryItem, cursor string) {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/connector/sessions/%d/delivery", sessionID),
		map[string]any{"deliverer": "connector"}, h.MachHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("claim delivery status=%d body=%s", resp.StatusCode, string(raw))
	}
	res, err := h.Runtime.WaitConnectorDelivery(context.Background(), h.MachineActor(), runtimeapp.ConnectorDeliveryWaitInput{
		Wait:     0,
		Limit:    100,
		Sessions: []runtimeapp.ConnectorWaitSessionInput{{SessionID: sessionID, After: after, Listening: true}},
	})
	if err != nil {
		t.Fatalf("wait delivery: %v", err)
	}
	for _, p := range res.Sessions {
		if p.SessionID == sessionID {
			items = p.Items
		}
	}
	if len(items) > 0 {
		cursor = items[len(items)-1].Cursor
	}
	return items, cursor
}

func (h *W3Harness) Ack(t *testing.T, sessionID int64, cursor string) {
	t.Helper()
	res, err := h.Runtime.AckConnectorDelivery(context.Background(), h.MachineActor(), []runtimeapp.ConnectorAckInput{{SessionID: sessionID, UpTo: cursor}})
	if err != nil || len(res) != 1 || !res[0].Taken {
		t.Fatalf("ack session %d at %s: res=%+v err=%v", sessionID, cursor, res, err)
	}
}

func (h *W3Harness) PutActivity(t *testing.T, sessionID int64, activity map[string]any) {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, "/api/v3/connector/activity", map[string]any{
		"sessions": []map[string]any{{"session_id": sessionID, "activity": activity}},
	}, h.MachHeaders)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put activity status=%d body=%s", resp.StatusCode, string(raw))
	}
}

func (h *W3Harness) Count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := h.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func (h *W3Harness) ForYouPermissions(t *testing.T) []map[string]any {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, "/api/v3/ui/for-you", nil, h.OpHeaders)
	_ = resp.Body.Close()
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var out struct {
		Permissions []map[string]any `json:"permissions"`
	}
	_ = json.Unmarshal(raw, &out)
	return out.Permissions
}

func (h *W3Harness) ThreadPermissions(t *testing.T, tid int64) []map[string]any {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodGet, fmt.Sprintf("/api/v3/ui/threads/%d/permissions", tid), nil, h.OpHeaders)
	_ = resp.Body.Close()
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
	var out struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(raw, &out)
	return out.Items
}

func (h *W3Harness) PutRequest(t *testing.T, sid int64, id string, since, expires time.Time) {
	t.Helper()
	resp, raw := testhttp.RtJSON(t, h.Srv, http.MethodPut, "/api/v3/connector/permissions", map[string]any{
		"session_id": sid, "request_id": id, "type": "tool", "tool": "Bash",
		"input": "make", "input_sha256": "sha-" + id, "options": []string{"allow", "deny"},
		"since": testhttp.TS(since), "expires_on": testhttp.TS(expires),
	}, h.MachHeaders)
	_ = resp.Body.Close()
	testhttp.MustStatus(t, resp, raw, http.StatusOK)
}

func (h *W3Harness) RequestState(t *testing.T, id string) (state string, reason *string) {
	t.Helper()
	if err := h.Pool.QueryRow(context.Background(), `SELECT state, reason FROM permission_requests WHERE request_id = $1`, id).Scan(&state, &reason); err != nil {
		t.Fatalf("request %s: %v", id, err)
	}
	return state, reason
}

func (h *W3Harness) PostAnnouncement(t *testing.T, tid int64, code, text string) (*http.Response, []byte) {
	t.Helper()
	return testhttp.RtJSON(t, h.Srv, http.MethodPost, fmt.Sprintf("/api/v3/threads/%d/messages", tid), map[string]any{
		"content": text,
		"request": map[string]any{"announcement": true},
	}, h.SessionHeaders(code))
}

func newTestMachineService(pool *pgxpool.Pool, repo *postgres.MachineRepo) *machinesapp.Service {
	return machinesapp.NewService(machinesapp.Stores{
		Machines:          repo,
		Overview:          repo,
		OverviewInventory: repo,
		OverviewAccounts:  repo,
		RepoApprovals:     repo,
		RepoInventory:     repo,
		RepoProposals:     repo,
		AdminDetails:      repo,
		ToolUpdates:       repo,
		ProjectCommands:   repo,
		Tx:                postgres.NewTxManager(pool),
	})
}

func SetupLot1APGHarness(t *testing.T) *testhttp.Lot1aPGHarness {
	t.Helper()
	pool, bus := testhttp.StartConnectorTestPG(t)

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)}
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
		AccountStates:   authRepo,
		AccessLinks:     authRepo,
		AccessLinkAudit: authRepo,
		AdminJournal:    authRepo,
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
	machSvc := newTestMachineService(pool, machRepo)
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-lot1a")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	handoffSvc := testorchestration.NewHandoff(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc)
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)
	handoffSvc.SetEphemeralStore(eph)
	runtimeSvc := testorchestration.NewRuntime(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc, handoffSvc)
	runtimeSvc.SetEphemeralStore(eph)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:    "test-lot1a",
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
		Runtime:    runtimeSvc,
		UI:         testui.New(postgres.NewUIRepo(pool), clk, "test-lot1a"),
		EventBus:   bus,
		Ephemeral:  eph,
	})

	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	opHeaders, machHeaders, ownerUserID, machineID := testhttp.EnrollHarnessOwner(t, pool, srv, "Sec Org")

	return &testhttp.Lot1aPGHarness{
		Pool:        pool,
		Clk:         clk,
		Srv:         srv,
		OpHeaders:   opHeaders,
		MachHeaders: machHeaders,
		OwnerUserID: ownerUserID,
		MachineID:   machineID,
	}
}

func SetupW3Harness(t *testing.T) *W3Harness {
	t.Helper()
	pool, pgBus := testhttp.StartConnectorTestPG(t)
	bus := &testhttp.HookBus{EventBus: pgBus}

	ring, err := domain.NewSecretKeyRing("w3-test", bytes.Repeat([]byte{0x41}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatalf("secret key ring: %v", err)
	}
	if err := ring.AddKey("w3-former", bytes.Repeat([]byte{0x42}, domain.SecretKeySizeBytes), false); err != nil {
		t.Fatalf("former secret key: %v", err)
	}

	clk := &testhttp.MutableClock{Current: time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)}
	tx := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	machRepo := postgres.NewMachineRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	sessRepo := postgres.NewSessionRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	gwRepo := postgres.NewGatewayRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	orchRepo := postgres.NewOrchestrationRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	contentRepo := postgres.NewContentRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	workerRepo := postgres.NewWorkerRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring)
	conductRepo := postgres.NewConductRepo(pool)
	eph := postgres.NewEphemeralStore(pool, clk)
	uiSvc := testui.New(postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring), clk, "test-w3", testui.Modes(orchRepo, tx))
	uiSvc.SetSecretKeys(ring)
	uiSvc.SetContentKeyState(domain.ContentKeyLasting)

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
		AccountStates:   authRepo,
		AccessLinks:     authRepo,
		AccessLinkAudit: authRepo,
		AdminJournal:    authRepo,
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
	machSvc := newTestMachineService(pool, machRepo)
	sessSvc := testhttp.NewTestSessionService(tx, sessRepo, eph, clk, "test-w3")
	msgSvc := testmessaging.New(tx, msgRepo, authRepo, bus, clk)
	contentSvc := testhttp.NewTestContentService(tx, contentRepo, nil, clk, ring)
	orchSvc := testorchestration.New(tx, orchRepo, machRepo, sessRepo, msgSvc, bus, clk)
	handoffSvc, runtimeSvc := testorchestration.NewHandoffAndRuntime(tx, orchRepo, sessRepo, msgSvc, bus, clk, orchSvc)
	shareSessionState(orchSvc, handoffSvc, runtimeSvc, eph, ring)
	orchSvc.ToolAccounts().SetCredentialVault(postgres.NewUIRepo(pool).WithContentEncryption(domain.ContentEncryptionOff, ring))
	orchSvc.ToolAccounts().SetContentKeyState(domain.ContentKeyLasting)
	orchSvc.ToolAccounts().SetSubscriptionSettings(uiSvc)
	logs := &LogSink{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	workerSvc := testworker.New(tx, workerRepo, bus, eph, clk, logger, workerapp.DefaultConfig())

	memorySvc := memoryapp.NewService(msgSvc, memoryapp.NewDecisions(msgSvc, postgres.NewMemoryDecisionsRepo(pool, ring)))
	handler := httpapi.NewRouter(httpapi.Dependencies{
		Version:          "test-w3",
		Clock:            clk,
		Logger:           logger,
		DBReady:          true,
		Auth:             authSvc,
		Enrollment:       enrSvc,
		Machines:         machSvc,
		Sessions:         sessSvc,
		Messaging:        msgSvc,
		Content:          contentSvc,
		Launches:         orchSvc,
		Handoffs:         handoffSvc,
		Runtime:          runtimeSvc,
		Projects:         testhttp.NewTestProjectsService(tx, postgres.NewProjectsRepo(pool), clk),
		UI:               uiSvc,
		Conduct:          conductRepo,
		CommandUsage:     postgres.NewCommandUsageRepo(pool),
		Memory:           memorySvc,
		MemorySearch:     memoryapp.NewSearch(memorySvc, msgSvc, postgres.NewMemorySearchRepo(pool, ring)),
		PublicAgentNames: msgRepo,
		EventBus:         bus,
		Ephemeral:        eph,
	})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})

	opHeaders, machHeaders, ownerUserID, machineID := testhttp.EnrollHarnessOwner(t, pool, srv, "W3 Org")

	return &W3Harness{
		Pool: pool, Clk: clk, Srv: srv, OpHeaders: opHeaders,
		MachHeaders: machHeaders,
		OwnerUserID: ownerUserID, MachineID: machineID,
		SecretKeys: ring,
		Logs:       logs,
		Orch:       orchSvc, Runtime: runtimeSvc, Worker: workerSvc, eph: eph, Bus: bus,
	}
}

func shareSessionState(orchSvc *launchapp.Service, handoffSvc *handoffapp.Service, runtimeSvc *runtimeapp.Service, eph httpapi.EphemeralStore, ring domain.SecretKeyRing) {
	orchSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetEphemeralStore(eph)
	handoffSvc.SetEphemeralStore(eph)
	runtimeSvc.SetEphemeralStore(eph)
	orchSvc.ToolAccounts().SetSecretKeys(ring)
	handoffSvc.SetSecretKeys(ring)
	runtimeSvc.SetSecretKeys(ring)
}
