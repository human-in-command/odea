package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	workerapp "odea/server/internal/app/worker"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/server/internal/testmessaging"
	"odea/server/internal/testorchestration"
	"odea/server/internal/testpg"
	"odea/server/internal/testworker"
)

type testLogWriter struct{ t *testing.T }

func (w testLogWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

type pgOutageEphemeral struct {
	presences map[int64]ports.SessionPresence
	kv        map[string][]byte
}

func (e *pgOutageEphemeral) UpsertPresence(_ context.Context, p ports.SessionPresence, _ time.Duration) error {
	e.presences[p.SessionID] = p
	return nil
}

func (e *pgOutageEphemeral) UpsertPresencesBatch(_ context.Context, presences []ports.SessionPresence, _ time.Duration) error {
	for _, p := range presences {
		e.presences[p.SessionID] = p
	}
	return nil
}

func (e *pgOutageEphemeral) GetPresence(_ context.Context, sessionID int64) (*ports.SessionPresence, error) {
	p, ok := e.presences[sessionID]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func (e *pgOutageEphemeral) GetPresences(_ context.Context, ids []int64) (map[int64]ports.SessionPresence, error) {
	out := make(map[int64]ports.SessionPresence, len(ids))
	for _, id := range ids {
		if p, ok := e.presences[id]; ok {
			out[id] = p
		}
	}
	return out, nil
}

func (e *pgOutageEphemeral) DeletePresence(_ context.Context, sessionID int64) error {
	delete(e.presences, sessionID)
	return nil
}

func (e *pgOutageEphemeral) SetKV(_ context.Context, key string, value []byte, _ time.Duration) error {
	e.kv[key] = value
	return nil
}

func (e *pgOutageEphemeral) GetKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := e.kv[key]
	return v, ok, nil
}

func (e *pgOutageEphemeral) GetAndDeleteKV(_ context.Context, key string) ([]byte, bool, error) {
	v, ok := e.kv[key]
	delete(e.kv, key)
	return v, ok, nil
}

func (e *pgOutageEphemeral) SweepExpired(context.Context) (int64, error) { return 0, nil }

func TestParentOutageNoticePG17_HandoffDeduplicationRecoveryAndFailover(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()

	now := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	startedAt := now.Add(-10 * time.Minute)
	msgAt := now.Add(-2 * time.Minute)
	clk := ports.NewFakeClock(now)

	txMgr := postgres.NewTxManager(pool)
	authRepo := postgres.NewAuthRepo(pool)
	machineRepo := postgres.NewMachineRepo(pool)
	sessionRepo := postgres.NewSessionRepo(pool)
	msgRepo := postgres.NewMessagingRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool).WithClock(clk)
	workerRepo := postgres.NewWorkerRepo(pool)
	bus := &creditPauseEventBus{}
	logger := slog.New(slog.NewTextHandler(testLogWriter{t: t}, nil))

	msgSvc := testmessaging.New(txMgr, msgRepo, authRepo, bus, clk)
	orchSvc := testorchestration.New(txMgr, orchRepo, machineRepo, sessionRepo, msgSvc, bus, clk)

	user, err := authRepo.CreateUser(ctx, domain.User{
		Login: "parent_notice_owner", DisplayName: "Owner", Email: "parent-notice@example.test", PlatformAdmin: true, State: "active",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	mach, err := machineRepo.CreateMachine(ctx, domain.Machine{
		OwnerUserID: user.ID, Name: "host-parent", Kind: "machine", CreatedAt: startedAt,
	})
	if err != nil {
		t.Fatalf("create machine: %v", err)
	}
	machineActor := domain.Actor{
		Kind: domain.ActorMachine, UserID: user.ID, MachineID: mach.ID, MachineName: mach.Name,
	}

	if _, err := orchSvc.ToolAccounts().DeclareInstallations(ctx, machineActor, []toolaccountsapp.InstallationItemInput{
		{Tool: "claude-code", Version: "2.5.0", Provider: "anthropic"},
	}, nil); err != nil {
		t.Fatalf("DeclareInstallations: %v", err)
	}

	u100 := 100.0
	u20 := 20.0
	u10 := 10.0
	resetAt := now.Add(2 * time.Hour)
	putAnthropicQuota := func(util *float64) {
		t.Helper()
		if _, err := orchSvc.ToolAccounts().PutConnectorToolAccounts(ctx, machineActor, []toolaccountsapp.ConnectorToolAccountInput{{
			Provider:    "anthropic",
			Label:       "Anthropic",
			Type:        "subscription",
			Identifier:  "anthropic:default",
			Reliability: "official",
			Quotas: []toolaccountsapp.ConnectorToolAccountQuotaInput{{
				Window:      "5h",
				Utilization: util,
				ResetsAt:    &resetAt,
			}},
		}}); err != nil {
			t.Fatalf("PutConnectorToolAccounts: %v", err)
		}
	}
	putAnthropicQuota(&u100)

	parentAgent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude-code", "coord-agent", "agora", startedAt)
	if err != nil {
		t.Fatalf("create parentAgent: %v", err)
	}
	parentOrig, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: parentAgent.ID, Code: "po001", Adapter: "claude-code", WakeMode: "push", StartedAt: startedAt,
	})
	if err != nil {
		t.Fatalf("create parentOrig: %v", err)
	}
	parentSucc, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: parentAgent.ID, Code: "po002", Adapter: "claude-code", WakeMode: "push", StartedAt: startedAt.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("create parentSucc: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'handoff' WHERE id = $1`, parentOrig.ID, startedAt.Add(time.Minute)); err != nil {
		t.Fatalf("end parentOrig: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO handoffs (session_id, agent_id, state, requester_kind, requester_handle, owner_user_id, handoff_note, successor_session_id, requested_at, done_at)
		VALUES ($1, $2, 'done', 'agent', 'coord-agent@host-parent', $3, 'Handed off.', $4, $5, $5)
	`, parentOrig.ID, parentAgent.ID, user.ID, parentSucc.ID, startedAt.Add(time.Minute)); err != nil {
		t.Fatalf("insert handoff: %v", err)
	}

	childAgent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude-code", "worker-child", "agora", startedAt)
	if err != nil {
		t.Fatalf("create childAgent: %v", err)
	}
	childSess, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: childAgent.ID, Code: "co001", Adapter: "claude-code", WakeMode: "push", StartedAt: startedAt,
	})
	if err != nil {
		t.Fatalf("create childSess: %v", err)
	}

	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (owner_user_id, subject, created_by, scope, state, created_at)
		VALUES ($1, 'Parent outage notice test', $2, 'personal', 'open', $3)
		RETURNING id
	`, user.ID, parentAgent.ID, startedAt).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	for _, p := range []struct{ agID, sID int64 }{
		{parentAgent.ID, parentSucc.ID},
		{childAgent.ID, childSess.ID},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
			VALUES ($1, $2, $3, 'member')
		`, threadID, p.agID, p.sID); err != nil {
			t.Fatalf("insert participant: %v", err)
		}
	}

	spawnParams, _ := json.Marshal(map[string]any{"tool": "claude-code"})
	var spawnActID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, origin_thread_id, requester_kind, requester_session_id, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, $3, 'agent', $4, 'coord-agent@host-parent', 1, 'done', $5, $6)
		RETURNING id
	`, domain.ActionTypeSessionSpawn, childSess.ID, threadID, parentOrig.ID, spawnParams, startedAt).Scan(&spawnActID); err != nil {
		t.Fatalf("insert spawn action: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $2 WHERE id = $1`, childSess.ID, spawnActID); err != nil {
		t.Fatalf("link spawn_action_id: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'Please finish the task.', $5)
	`, threadID, user.ID, parentAgent.ID, parentSucc.ID, msgAt); err != nil {
		t.Fatalf("insert waiting message: %v", err)
	}

	idle := false
	ephemeral := &pgOutageEphemeral{
		presences: map[int64]ports.SessionPresence{
			childSess.ID: {SessionID: childSess.ID, InTurn: &idle},
		},
		kv: make(map[string][]byte),
	}
	workerSvc := testworker.New(txMgr, workerRepo, bus, ephemeral, clk, logger, workerapp.Config{})
	machineCh := fmt.Sprintf("machine_%d", mach.ID)

	if _, err := workerSvc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if bus.count(machineCh, string(domain.LiveTypeBreadcrumbCreated)) != 1 {
		t.Fatalf("LiveBreadcrumbCreated count = %d, want 1", bus.count(machineCh, string(domain.LiveTypeBreadcrumbCreated)))
	}

	if _, err := workerSvc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("tick 2: %v", err)
	}

	var bcCount int
	var bcLine string
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(MAX(line), '')
		FROM breadcrumbs
		WHERE to_session = $1 AND from_agent = $2
	`, parentSucc.ID, childAgent.ID).Scan(&bcCount, &bcLine); err != nil {
		t.Fatalf("query parent breadcrumbs: %v", err)
	}
	if bcCount != 1 {
		t.Fatalf("parent successor breadcrumbs = %d, want 1", bcCount)
	}
	if !strings.Contains(bcLine, "worker-child@host-parent#co001") || !strings.Contains(bcLine, "credit exhausted") {
		t.Fatalf("unexpected parent breadcrumb line: %q", bcLine)
	}

	putAnthropicQuota(&u20)
	if _, err := workerSvc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("tick 3 (recovery): %v", err)
	}
	var episode *string
	if err := pool.QueryRow(ctx, `SELECT parent_outage_episode FROM sessions WHERE id = $1`, childSess.ID).Scan(&episode); err != nil {
		t.Fatalf("read cleared episode: %v", err)
	}
	if episode != nil {
		t.Fatalf("expected parent_outage_episode cleared on recovery, got %q", *episode)
	}
	putAnthropicQuota(&u100)
	if _, err := workerSvc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("tick 4 (new outage): %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM breadcrumbs WHERE to_session = $1 AND from_agent = $2`, parentSucc.ID, childAgent.ID).Scan(&bcCount); err != nil {
		t.Fatalf("query parent breadcrumbs after recovery: %v", err)
	}
	if bcCount != 2 {
		t.Fatalf("parent successor breadcrumbs after recovery = %d, want 2", bcCount)
	}

	if _, err := pool.Exec(ctx, `UPDATE users SET auto_switch_on_unavailable = TRUE WHERE id = $1`, user.ID); err != nil {
		t.Fatalf("enable auto_switch_on_unavailable: %v", err)
	}
	if _, err := orchSvc.ToolAccounts().PutConnectorToolAccounts(ctx, machineActor, []toolaccountsapp.ConnectorToolAccountInput{
		{
			Provider:    "anthropic",
			Label:       "Anthropic",
			Type:        "subscription",
			Identifier:  "anthropic:default",
			Reliability: "official",
			State:       string(domain.ToolAccountStateConfirmed),
			Quotas:      []toolaccountsapp.ConnectorToolAccountQuotaInput{{Window: "5h", Utilization: &u100, ResetsAt: &resetAt}},
		},
		{
			Provider:    "google",
			Label:       "Google",
			Type:        "subscription",
			Identifier:  "google:default",
			Reliability: "official",
			State:       string(domain.ToolAccountStateConfirmed),
			Quotas:      []toolaccountsapp.ConnectorToolAccountQuotaInput{{Window: "5h", Utilization: &u10, ResetsAt: &resetAt}},
		},
	}); err != nil {
		t.Fatalf("PutConnectorToolAccounts google: %v", err)
	}
	confirmedCaps := map[string]json.RawMessage{"state": json.RawMessage(`"confirmed"`)}
	if _, err := orchSvc.ToolAccounts().DeclareInstallations(ctx, machineActor, []toolaccountsapp.InstallationItemInput{
		{Tool: "claude-code", Version: "2.5.0", Provider: "anthropic", AccountKey: "anthropic:default", Capabilities: confirmedCaps},
		{Tool: "gemini", Version: "1.4.2", Provider: "google", AccountKey: "google:default", Capabilities: confirmedCaps},
	}, nil); err != nil {
		t.Fatalf("DeclareInstallations with google: %v", err)
	}
	var linkedGemini int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM installation_accounts ia
		JOIN installations i ON i.id = ia.installation_id
		WHERE i.machine_id = $1 AND i.tool = 'gemini' AND ia.tool_account_id IS NOT NULL
	`, mach.ID).Scan(&linkedGemini); err != nil {
		t.Fatalf("query gemini linked account: %v", err)
	}
	if linkedGemini != 1 {
		t.Fatalf("gemini installation linked accounts = %d, want 1 (credential_missing blocks the failover target)", linkedGemini)
	}

	child2Agent, err := sessionRepo.GetOrCreateAgent(ctx, mach.ID, "claude-code", "worker-child-2", "agora", startedAt)
	if err != nil {
		t.Fatalf("create child2Agent: %v", err)
	}
	child2Sess, err := sessionRepo.CreateSession(ctx, domain.Session{
		AgentID: child2Agent.ID, Code: "co002", Adapter: "claude-code", WakeMode: "push", StartedAt: startedAt,
	})
	if err != nil {
		t.Fatalf("create child2Sess: %v", err)
	}
	ephemeral.presences[child2Sess.ID] = ports.SessionPresence{SessionID: child2Sess.ID, InTurn: &idle}

	var thread2ID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (owner_user_id, subject, created_by, scope, state, created_at)
		VALUES ($1, 'Parent outage failover test', $2, 'personal', 'open', $3)
		RETURNING id
	`, user.ID, parentAgent.ID, startedAt).Scan(&thread2ID); err != nil {
		t.Fatalf("insert thread2: %v", err)
	}
	for _, p := range []struct{ agID, sID int64 }{
		{parentAgent.ID, parentSucc.ID},
		{child2Agent.ID, child2Sess.ID},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role)
			VALUES ($1, $2, $3, 'member')
		`, thread2ID, p.agID, p.sID); err != nil {
			t.Fatalf("insert participant2: %v", err)
		}
	}
	var spawn2ActID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (type, target_session_id, origin_thread_id, requester_kind, requester_session_id, requester_handle, depth, state, parameters, requested_at)
		VALUES ($1, $2, $3, 'agent', $4, 'coord-agent@host-parent', 1, 'done', $5, $6)
		RETURNING id
	`, domain.ActionTypeSessionSpawn, child2Sess.ID, thread2ID, parentSucc.ID, spawnParams, startedAt).Scan(&spawn2ActID); err != nil {
		t.Fatalf("insert spawn2 action: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET spawn_action_id = $2, model = 'claude-sonnet-4-6' WHERE id = $1`, child2Sess.ID, spawn2ActID); err != nil {
		t.Fatalf("link spawn2_action_id: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'message', $3, $4, 'Please continue on failover.', $5)
	`, thread2ID, user.ID, parentAgent.ID, parentSucc.ID, msgAt); err != nil {
		t.Fatalf("insert waiting message 2: %v", err)
	}

	if _, err := workerSvc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("tick 5 (auto failover): %v", err)
	}

	var rescueCount int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM handoffs
		WHERE session_id = $1 AND trigger_kind = 'auto' AND credit_switch = TRUE
	`, child2Sess.ID).Scan(&rescueCount); err != nil {
		t.Fatalf("query rescue handoffs: %v", err)
	}
	if rescueCount != 1 {
		t.Fatalf("rescue handoffs for child2 = %d, want 1", rescueCount)
	}
	var child2Breadcrumbs int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM breadcrumbs
		WHERE to_session = $1 AND from_agent = $2
	`, parentSucc.ID, child2Agent.ID).Scan(&child2Breadcrumbs); err != nil {
		t.Fatalf("query child2 breadcrumbs: %v", err)
	}
	if child2Breadcrumbs != 0 {
		t.Fatalf("child2 parent breadcrumbs = %d, want 0 when automatic failover succeeded", child2Breadcrumbs)
	}
}
