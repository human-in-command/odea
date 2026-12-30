package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestStepsReminderReads(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v", err)
		}
		return id
	}
	owner := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('stpown', 'Steps Owner', 'stpown@example.test', TRUE, $1) RETURNING id`, now)
	machine := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'stp-host', 'machine', $2) RETURNING id`, owner, now)
	agent := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'stp-worker', 'example/repo', $2, $2) RETURNING id`, machine, now)
	session := func(code string, spawnAction, relaunchOf *int64, endedAt *time.Time) int64 {
		return insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at,
				spawn_action_id, relaunch_of, ended_at)
			VALUES ($1, $2, 'claude-code', 'poll', $3, $3, $4, $5, $6) RETURNING id`,
			agent, code, now, spawnAction, relaunchOf, endedAt)
	}
	parent := session("stp01", nil, nil, nil)
	thread := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Steps', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, agent, now, owner)
	spawn := insert(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, origin_thread_id, depth, state)
		VALUES ($1, $2, 'operator', 'stp@odea', $3, 1, 'done') RETURNING id`, domain.ActionTypeSessionSpawn, parent, thread)

	repo := postgres.NewMessagingRepo(pool)
	if last, err := repo.LastThreadStepsUpdate(ctx, thread); err != nil || last != nil {
		t.Fatalf("no steps: %v, %v", last, err)
	}
	insert(`INSERT INTO thread_steps (thread_id, body, added_by, updated_at)
		VALUES ($1, 'review', $2, $3) RETURNING id`, thread, agent, now)
	if last, err := repo.LastThreadStepsUpdate(ctx, thread); err != nil || last == nil || !last.Equal(now) {
		t.Fatalf("last update: %v, %v", last, err)
	}

	ended := func(want bool, label string) {
		t.Helper()
		got, err := repo.HasDelegatedSessionEndedSince(ctx, thread, now)
		if err != nil || got != want {
			t.Fatalf("%s: ended = %v, %v", label, got, err)
		}
	}
	later := now.Add(time.Hour)
	delegated := session("stp02", &spawn, nil, nil)
	ended(false, "still running")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'detached' WHERE id = $1`, delegated, later); err != nil {
		t.Fatalf("end delegated session: %v", err)
	}
	ended(true, "ended")
	successor := session("stp03", nil, &delegated, nil)
	ended(false, "relaunched")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET ended_at = $2, end_reason = 'detached' WHERE id = $1`, successor, later); err != nil {
		t.Fatalf("end successor: %v", err)
	}
	ended(true, "successor ended")

	if err := postgres.NewConductRepo(pool).RecordConductEvent(ctx, domain.ConductEventRecord{
		At: later, Rule: domain.ConductRuleStepsStale, Outcome: domain.ConductOutcomeReminded,
		SessionID: &parent, ThreadID: &thread,
	}); err != nil {
		t.Fatalf("record reminder: %v", err)
	}
	for sessionID, want := range map[int64]bool{parent: true, delegated: false} {
		if got, err := repo.HasStepsReminderSince(ctx, thread, sessionID, now); err != nil || got != want {
			t.Fatalf("reminded session %d = %v, %v", sessionID, got, err)
		}
	}
}
