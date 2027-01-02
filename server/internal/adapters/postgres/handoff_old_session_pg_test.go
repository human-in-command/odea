package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestSetHandoffPendingEndPreservesOriginalWaitEndsAtPG(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	insertID := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}

	userID := insertID(`INSERT INTO users (login, display_name, email) VALUES ('wait-owner', 'Owner', 'wait-owner@example.test') RETURNING id`)
	machineID := insertID(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box-wait', 'machine') RETURNING id`, userID)
	agentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'dev', 'opencode', 'repo') RETURNING id`, machineID)
	predSessID := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'prd99', 'opencode', 'push', $2, $2) RETURNING id`, agentID, now)
	succSessID := insertID(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at) VALUES ($1, 'suc99', 'opencode', 'push', $2, $2) RETURNING id`, agentID, now)

	orchRepo := postgres.NewOrchestrationRepo(pool)
	sessRepo := postgres.NewSessionRepo(pool)

	beforeDetail, err := sessRepo.GetSessionByID(ctx, predSessID)
	if err != nil {
		t.Fatalf("GetSessionByID before handoff: %v", err)
	}
	if beforeDetail.HandedOver {
		t.Fatal("session must not be marked HandedOver before handoff completes")
	}

	due := now.Add(5 * time.Minute)
	handoff, err := orchRepo.CreateHandoff(ctx, domain.Handoff{
		SessionID:       predSessID,
		AgentID:         agentID,
		State:           domain.HandoffStateLaunch,
		RequesterKind:   "operator",
		RequesterHandle: "owner",
		OwnerUserID:     &userID,
		HandoffNote:     "note",
		RequestedAt:     now,
		DueAt:           &due,
		TriggerKind:     "manual",
	})
	if err != nil {
		t.Fatalf("CreateHandoff: %v", err)
	}

	duringDetail, err := sessRepo.GetSessionByID(ctx, predSessID)
	if err != nil {
		t.Fatalf("GetSessionByID during launch: %v", err)
	}
	if duringDetail.HandedOver {
		t.Fatal("session must not be marked HandedOver before successor attaches")
	}

	attachedAt := now.Add(30 * time.Second)
	done, _, err := orchRepo.CompleteHandoffAttachment(ctx, handoff.ID, predSessID, agentID, succSessID, "relay", nil, attachedAt)
	if err != nil || !done {
		t.Fatalf("CompleteHandoffAttachment: done=%v err=%v", done, err)
	}

	afterDetail, err := sessRepo.GetSessionByID(ctx, predSessID)
	if err != nil {
		t.Fatalf("GetSessionByID after handoff: %v", err)
	}
	if !afterDetail.HandedOver {
		t.Fatal("predecessor session must be marked HandedOver once successor attached")
	}
	succDetail, err := sessRepo.GetSessionByID(ctx, succSessID)
	if err != nil {
		t.Fatalf("GetSessionByID successor: %v", err)
	}
	if succDetail.HandedOver {
		t.Fatal("successor session must not be marked HandedOver")
	}

	if err := orchRepo.SetHandoffPendingEnd(ctx, handoff.ID, attachedAt.Add(4*time.Minute)); err != nil {
		t.Fatalf("SetHandoffPendingEnd: %v", err)
	}
	stored, err := orchRepo.GetHandoffByID(ctx, handoff.ID)
	if err != nil || stored.WaitEndsAt == nil {
		t.Fatalf("GetHandoffByID: %+v err=%v", stored, err)
	}
	if !stored.WaitEndsAt.Equal(attachedAt) {
		t.Fatalf("wait_ends_at = %v, want preserved %v", stored.WaitEndsAt, attachedAt)
	}

	threadID := insertID(`INSERT INTO threads (subject, owner_user_id, scope, access, created_by, last_activity_at) VALUES ('Legacy null-session', $1, 'personal', 'free', $2, $3) RETURNING id`, userID, agentID, now)
	if _, err := pool.Exec(ctx, `INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at) VALUES ($1, $2, NULL, 'member', $3)`, threadID, agentID, now); err != nil {
		t.Fatalf("insert null-session participant: %v", err)
	}
	otherAgentID := insertID(`INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'peer', 'codex', 'repo') RETURNING id`, machineID)
	if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at) VALUES ($1, $2, 'message', $3, 'after handoff', $4)`, threadID, userID, otherAgentID, attachedAt.Add(time.Second)); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	if _, err := orchRepo.InsertSessionBreadcrumb(ctx, agentID, &predSessID, domain.BreadcrumbKindSignal, domain.HandoffLineRelayed("dev@box-wait#suc99"), attachedAt.Add(2*time.Second)); err != nil {
		t.Fatalf("insert relayed breadcrumb: %v", err)
	}

	predState, err := orchRepo.GetDeliverySessionState(ctx, predSessID)
	if err != nil {
		t.Fatalf("GetDeliverySessionState: %v", err)
	}
	if !predState.HandedOver {
		t.Fatal("delivery state must mark predecessor HandedOver")
	}
	items, err := orchRepo.FetchUndeliveredItems(ctx, predState, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems: %v", err)
	}
	if len(items) != 1 || items[0].Kind != "breadcrumb" {
		t.Fatalf("handed-over session must receive only its relayed breadcrumb, got %+v", items)
	}
}
