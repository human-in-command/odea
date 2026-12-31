package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	handoffapp "odea/server/internal/app/handoff"
	"odea/server/internal/domain"
	"odea/server/internal/testorchestration"
	"odea/shared/apiv3"
)

func TestHandoffRejectAfterDoneRescue_Postgres(t *testing.T) {
	pool := startAuditTestPostgres(t)
	ctx := context.Background()
	suffix := randomAuditSuffix(t)
	now := time.Now().UTC().Truncate(time.Second)

	userID, machineID, _, agentAID, sessAID, agentBID, _ := seedO4UserAndAgents(t, ctx, pool, suffix)
	sessRepo := postgres.NewSessionRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	workerRepo := postgres.NewWorkerRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	txMgr := postgres.NewTxManager(pool)
	clk := &p2aFakeClock{now: now}
	orchSvc := testorchestration.New(txMgr, orchRepo, machRepo, sessRepo, nil, nil, clk)
	handoffSvc := testorchestration.NewHandoff(txMgr, orchRepo, sessRepo, nil, nil, clk, orchSvc)

	inst, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID: machineID,
		Tool:      "claude-code",
		Version:   "2.0.0",
	})
	if err != nil {
		t.Fatalf("upsert installation: %v", err)
	}

	var threadID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO threads (subject, goal, owner_user_id, scope, access, created_by, created_session, last_activity_at)
		VALUES ($1, 'Verify post-rescue handoff rejection', $2, 'personal', 'free', $3, $4, $5)
		RETURNING id
	`, "Rescue Thread "+suffix, userID, agentAID, sessAID, now).Scan(&threadID); err != nil {
		t.Fatalf("insert thread: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at, reads_from)
		VALUES ($1, $2, $3, 'creator', $4, 0)
	`, threadID, agentAID, sessAID, now); err != nil {
		t.Fatalf("insert participant: %v", err)
	}

	childParams, _ := json.Marshal(map[string]any{"role": "child"})
	var childActID, childSessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (
			type, target_installation_id, requester_kind, requester_agent_id, requester_session_id,
			requester_handle, depth, state, parameters, requested_at
		) VALUES ('odea/host.session.spawn', $1, 'agent', $2, $3, 'agent-a', 1, 'done', $4, $5)
		RETURNING id
	`, inst.ID, agentAID, sessAID, childParams, now.Add(-2*time.Minute)).Scan(&childActID); err != nil {
		t.Fatalf("insert child spawn action: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, role, session_key, adapter, wake_mode, pid, cwd, spawn_action_id)
		VALUES ($1, $2, 'child', $3, 'codex', 'push', 1003, '/tmp', $4)
		RETURNING id
	`, agentBID, "c"+suffix[:4], "sk-child-"+suffix, childActID).Scan(&childSessID); err != nil {
		t.Fatalf("insert child session: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE actions SET target_session_id = $2 WHERE id = $1`, childActID, childSessID); err != nil {
		t.Fatalf("link child action target_session_id: %v", err)
	}

	pastDue := now.Add(-1 * time.Minute)
	autoH, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID:       sessAID,
		AgentID:         agentAID,
		State:           domain.HandoffStateNote,
		RequesterKind:   "operator",
		RequesterHandle: "Odea",
		OwnerUserID:     &userID,
		Parameters:      []byte(`{"tool":"claude-code"}`),
		Reason:          "context limit",
		RequestedAt:     now.Add(-6 * time.Minute),
		DueAt:           &pastDue,
		TriggerKind:     domain.HandoffTriggerAuto,
	})
	if err != nil {
		t.Fatalf("CreateHandoff(auto): %v", err)
	}

	rescued, err := handoffSvc.RescueExpiredHandoff(ctx, autoH.ID)
	if err != nil || !rescued {
		t.Fatalf("RescueExpiredHandoff: rescued=%v err=%v", rescued, err)
	}
	rescuedH, err := orchRepo.GetHandoffByID(ctx, autoH.ID)
	if err != nil || rescuedH.ActionID == nil {
		t.Fatalf("GetHandoffByID after rescue: %+v err=%v", rescuedH, err)
	}

	var succ1ID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, role, session_key, adapter, wake_mode, pid, cwd, spawn_action_id)
		VALUES ($1, $2, 'dev', $3, 'claude', 'push', 1004, '/tmp', $4)
		RETURNING id
	`, agentAID, "s"+suffix[:4], "sk-succ1-"+suffix, *rescuedH.ActionID).Scan(&succ1ID); err != nil {
		t.Fatalf("insert successor #1: %v", err)
	}
	done, _, err := orchRepo.CompleteHandoffAttachment(ctx, autoH.ID, sessAID, agentAID, succ1ID, "relay", nil, now)
	if err != nil || !done {
		t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
	}

	assertHandoffCompleted409 := func(label string, err error) {
		t.Helper()
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodeHandoffCompleted {
			t.Fatalf("%s after done: got %v, want 409 %s", label, err, apiv3.CodeHandoffCompleted)
		}
	}
	predActor := domain.Actor{Kind: domain.ActorSession, UserID: userID, MachineID: machineID, AgentID: agentAID, SessionID: sessAID, AgentName: "agent-a", MachineName: "mach"}
	_, err = handoffSvc.RequestHandoff(ctx, predActor, sessAID, handoffapp.RequestHandoffInput{
		Reason: "late manual handoff",
	})
	assertHandoffCompleted409("RequestHandoff", err)

	_, _, err = handoffSvc.DepositHandoffNote(ctx, predActor, sessAID, "Late note")
	assertHandoffCompleted409("DepositHandoffNote", err)

	_, err = workerRepo.CreateAutoHandoff(ctx, domain.Handoff{
		SessionID:       sessAID,
		AgentID:         agentAID,
		State:           domain.HandoffStateNote,
		RequesterKind:   "operator",
		RequesterHandle: "Odea",
		OwnerUserID:     &userID,
		Reason:          "late auto handoff",
		RequestedAt:     now,
		DueAt:           &pastDue,
		TriggerKind:     domain.HandoffTriggerAuto,
	})
	assertHandoffCompleted409("CreateAutoHandoff", err)

	var handoffCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM handoffs WHERE session_id = $1`, sessAID).Scan(&handoffCount); err != nil || handoffCount != 1 {
		t.Fatalf("handoff count for predecessor = %d (err=%v), want 1", handoffCount, err)
	}
	var spawnCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM actions WHERE requester_session_id = $1 AND type = 'odea/host.session.spawn'`, sessAID).Scan(&spawnCount); err != nil || spawnCount != 1 {
		t.Fatalf("spawn action count = %d (err=%v), want 1 (only child)", spawnCount, err)
	}

	var succInThread bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM thread_participants WHERE thread_id = $1 AND session_id = $2)
	`, threadID, succ1ID).Scan(&succInThread); err != nil || !succInThread {
		t.Fatalf("expected successor #1 in thread %d, got %v (err=%v)", threadID, succInThread, err)
	}

	ancestors, err := sessRepo.ListPulseSessionAncestors(ctx, []int64{succ1ID, childSessID}, userID)
	if err != nil {
		t.Fatalf("ListPulseSessionAncestors: %v", err)
	}
	var ancInputs []domain.PulseTreeAncestorInput
	for _, a := range ancestors {
		ancInputs = append(ancInputs, domain.PulseTreeAncestorInput{
			SessionID:             a.SessionID,
			OwnerUserID:           a.OwnerUserID,
			Code:                  a.Code,
			Handle:                a.Handle,
			RelaunchOf:            a.RelaunchOf,
			Ended:                 a.Ended,
			CanonicalSuccessorID:  a.CanonicalSuccessorID,
			LaunchRequesterKind:   a.LaunchRequesterKind,
			LaunchRequesterSessID: a.LaunchRequesterSessID,
			LaunchRequesterLabel:  a.LaunchRequesterHandle,
		})
	}
	trees := domain.BuildPulseTrees(domain.PulseTreeInput{
		CallerUserID: userID,
		Scope:        domain.PulseScopeAll,
		Sessions: []domain.PulseTreeSessionInput{
			{
				SessionID: succ1ID, AgentID: agentAID, OwnerUserID: userID, OwnerName: "Operator",
				Code: "s" + suffix[:4], Handle: "agent-a@mach", State: domain.SessionStateListening,
				RelaunchOf: &sessAID,
			},
			{
				SessionID: childSessID, AgentID: agentBID, OwnerUserID: userID, OwnerName: "Operator",
				Code: "c" + suffix[:4], Handle: "agent-b@mach", State: domain.SessionStateListening,
				LaunchRequesterKind:   "agent",
				LaunchRequesterSessID: &sessAID,
			},
		},
		Ancestors: ancInputs,
	})
	if len(trees) != 1 || len(trees[0].Roots) != 1 || trees[0].Roots[0].SessionID != succ1ID {
		t.Fatalf("expected successor #1 as single root, got %+v", trees)
	}
	if len(trees[0].Roots[0].Children) != 1 || trees[0].Roots[0].Children[0].SessionID != childSessID {
		t.Fatalf("expected child %d under successor #1, got %+v", childSessID, trees[0].Roots[0].Children)
	}
}

func TestRequestHandoff_ConcurrentRaceAtMostOneSucceedsPostgres(t *testing.T) {
	pool := startAuditTestPostgres(t)
	ctx := context.Background()
	suffix := randomAuditSuffix(t)
	now := time.Now().UTC().Truncate(time.Second)

	userID, machineID, _, agentAID, sessAID, _, _ := seedO4UserAndAgents(t, ctx, pool, suffix)
	sessRepo := postgres.NewSessionRepo(pool)
	orchRepo := postgres.NewOrchestrationRepo(pool)
	machRepo := postgres.NewMachineRepo(pool)
	txMgr := postgres.NewTxManager(pool)
	orchSvc := testorchestration.New(txMgr, orchRepo, machRepo, sessRepo, nil, nil, &p2aFakeClock{now: now})
	handoffSvc := testorchestration.NewHandoff(txMgr, orchRepo, sessRepo, nil, nil, &p2aFakeClock{now: now}, orchSvc)

	if _, err := orchRepo.UpsertInstallation(ctx, domain.Installation{
		MachineID: machineID,
		Tool:      "claude-code",
		Version:   "2.0.0",
	}); err != nil {
		t.Fatalf("upsert installation: %v", err)
	}

	actor := domain.Actor{Kind: domain.ActorSession, UserID: userID, MachineID: machineID, AgentID: agentAID, SessionID: sessAID, AgentName: "agent-a", MachineName: "mach"}
	const workers = 6
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		conflicts atomic.Int32
	)
	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := handoffSvc.RequestHandoff(ctx, actor, sessAID, handoffapp.RequestHandoffInput{
				Reason: "concurrent race",
			})
			if err == nil {
				succeeded.Add(1)
				return
			}
			if domain.HTTPStatusOf(err) == 409 {
				conflicts.Add(1)
				return
			}
			t.Errorf("unexpected non-409 error in race: %v", err)
		}()
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != 1 || conflicts.Load() != workers-1 {
		t.Fatalf("race result: succeeded=%d conflicts=%d, want 1 and %d", succeeded.Load(), conflicts.Load(), workers-1)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM handoffs WHERE session_id = $1`, sessAID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("handoff count = %d (err=%v), want 1", count, err)
	}
}
