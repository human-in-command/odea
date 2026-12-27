package postgres_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestAutoHandoffNoticesMigration000103(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000103_")); err != nil {
		t.Fatalf("migrate pre-000103: %v", err)
	}

	now := time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, sess1, sess2 int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ahnuser', 'AHN User', 'ahn@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'devbox', 'machine', FALSE, FALSE, $2) RETURNING id
	`, userID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'worker-ahn', 'claude-code', 'perso/odea') RETURNING id
	`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	for code, dst := range map[string]*int64{"ahn01": &sess1, "ahn02": &sess2} {
		if err := pool.QueryRow(ctx, `
			INSERT INTO sessions (agent_id, code, adapter, wake_mode)
			VALUES ($1, $2, 'claude-code', 'push') RETURNING id
		`, agentID, code).Scan(dst); err != nil {
			t.Fatalf("seed session %s: %v", code, err)
		}
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000103: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	workerRepo := postgres.NewWorkerRepo(pool)

	// Claim once, reject duplicate, read, clear, and re-arm.
	claimed, err := repo.ClaimAutoHandoffNotice(ctx, domain.AutoHandoffNotice{
		SessionID: sess1, OwnerUserID: userID, EffectiveThreshold: 160000, ContextUsed: 170000, NoticedAt: now,
	})
	if err != nil || !claimed {
		t.Fatalf("first ClaimAutoHandoffNotice = (%v, %v), want (true, nil)", claimed, err)
	}
	claimedAgain, err := repo.ClaimAutoHandoffNotice(ctx, domain.AutoHandoffNotice{
		SessionID: sess1, OwnerUserID: userID, EffectiveThreshold: 160000, ContextUsed: 175000, NoticedAt: now.Add(5 * time.Second),
	})
	if err != nil || claimedAgain {
		t.Fatalf("duplicate ClaimAutoHandoffNotice = (%v, %v), want (false, nil)", claimedAgain, err)
	}
	got, err := repo.GetAutoHandoffNotice(ctx, sess1)
	if err != nil || got.ContextUsed != 170000 || got.EffectiveThreshold != 160000 {
		t.Fatalf("GetAutoHandoffNotice = (%+v, %v)", got, err)
	}
	if err := repo.ClearAutoHandoffNotice(ctx, sess1); err != nil {
		t.Fatalf("ClearAutoHandoffNotice: %v", err)
	}
	if _, err := repo.GetAutoHandoffNotice(ctx, sess1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("GetAutoHandoffNotice after clear err = %v, want ErrNotFound", err)
	}
	rearmed, err := repo.ClaimAutoHandoffNotice(ctx, domain.AutoHandoffNotice{
		SessionID: sess1, OwnerUserID: userID, EffectiveThreshold: 160000, ContextUsed: 165000, NoticedAt: now.Add(10 * time.Second),
	})
	if err != nil || !rearmed {
		t.Fatalf("re-arm ClaimAutoHandoffNotice = (%v, %v), want (true, nil)", rearmed, err)
	}
	consumed, err := repo.ConsumeAutoHandoffNotice(ctx, sess1)
	if err != nil || !consumed {
		t.Fatalf("ConsumeAutoHandoffNotice = (%v, %v), want (true, nil)", consumed, err)
	}
	consumedAgain, err := repo.ConsumeAutoHandoffNotice(ctx, sess1)
	if err != nil || consumedAgain {
		t.Fatalf("second ConsumeAutoHandoffNotice = (%v, %v), want (false, nil)", consumedAgain, err)
	}

	// Pre-deposited handoff waiting in pace queue does not count toward GetOwnerLastAutoHandoffAt,
	// stays in auto_handoff_queue across DequeueAutoHandoff, and shows NoteDeposited=true in worker.
	dueAt := now.Add(15 * time.Minute)
	queuedH, err := repo.CreateHandoff(ctx, domain.Handoff{
		SessionID: sess2, AgentID: agentID, State: domain.HandoffStateNote,
		RequesterKind: domain.RequesterKindAgent, RequesterHandle: "worker-ahn",
		OwnerUserID: &userID, HandoffNote: "Saved note.", RequestedAt: now,
		DueAt: &dueAt, DepositedAt: &now, TriggerKind: domain.HandoffTriggerAuto,
	})
	if err != nil {
		t.Fatalf("CreateHandoff queued: %v", err)
	}
	if _, err := repo.EnqueueAutoHandoff(ctx, sess2, userID, now); err != nil {
		t.Fatalf("EnqueueAutoHandoff: %v", err)
	}
	if err := repo.DequeueAutoHandoff(ctx, sess2); err != nil {
		t.Fatalf("DequeueAutoHandoff on deposited note: %v", err)
	}
	qEntries, err := repo.ListAutoHandoffQueueByOwner(ctx, userID)
	if err != nil || len(qEntries) != 1 || qEntries[0].SessionID != sess2 {
		t.Fatalf("deposited note must remain queued on DequeueAutoHandoff, got (%+v, %v)", qEntries, err)
	}
	lastAt, err := repo.GetOwnerLastAutoHandoffAt(ctx, userID)
	if err != nil || lastAt != nil {
		t.Fatalf("queued deposited note must not advance owner pace, got (%v, %v)", lastAt, err)
	}
	active, err := workerRepo.ListActiveHandoffs(ctx)
	if err != nil || len(active) != 1 || !active[0].NoteDeposited {
		t.Fatalf("ListActiveHandoffs = (%+v, %v), want NoteDeposited=true", active, err)
	}

	// Launching from queue transitions to 'launch', sets requested_at, and allows dequeue.
	var instID, actID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool) VALUES ($1, 'claude-code') RETURNING id
	`, machineID).Scan(&instID); err != nil {
		t.Fatalf("seed installation: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO actions (type, target_installation_id, requester_kind, requester_handle, depth, state, requested_at)
		VALUES ('odea/host.session.spawn', $1, 'agent', 'worker-ahn', 1, 'requested', $2) RETURNING id
	`, instID, now.Add(time.Minute)).Scan(&actID); err != nil {
		t.Fatalf("seed launch action: %v", err)
	}
	launchAt := now.Add(time.Minute)
	if _, err := repo.UpdateHandoffNoteAndLaunch(ctx, queuedH.ID, "Saved note.", actID, launchAt); err != nil {
		t.Fatalf("UpdateHandoffNoteAndLaunch: %v", err)
	}
	lastAtAfter, err := repo.GetOwnerLastAutoHandoffAt(ctx, userID)
	if err != nil || lastAtAfter == nil || !lastAtAfter.Equal(launchAt) {
		t.Fatalf("GetOwnerLastAutoHandoffAt after launch = (%v, %v), want %v", lastAtAfter, err, launchAt)
	}
	if err := repo.DequeueAutoHandoff(ctx, sess2); err != nil {
		t.Fatalf("DequeueAutoHandoff after launch: %v", err)
	}
	qAfter, err := repo.ListAutoHandoffQueueByOwner(ctx, userID)
	if err != nil || len(qAfter) != 0 {
		t.Fatalf("queue after launch dequeue = (%+v, %v), want empty", qAfter, err)
	}

	body, err := fs.ReadFile(migrations.FS, "000103_auto_handoff_notices.sql")
	if err != nil {
		t.Fatalf("read 000103: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000103 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000103: %v", err)
	}
}
