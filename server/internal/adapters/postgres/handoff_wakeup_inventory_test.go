package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestHandoffWakeupInventoryExemptsAloneWarningPG17 verifies on real
// PostgreSQL that BuildSessionThreadInventory populates active wake-ups on an
// alone thread and BuildSuccessorInstruction exempts it from the alone warning.
func TestHandoffWakeupInventoryExemptsAloneWarningPG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	orchRepo := postgres.NewOrchestrationRepo(pool)
	now := time.Now().UTC().Truncate(time.Second)

	var ownerID, machineID, agentID, otherAgentID, sessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('hwake', 'Handoff Wake', 'hwake@example.test', TRUE, $1)
		RETURNING id
	`, now).Scan(&ownerID); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'hwake-host', 'machine', $2) RETURNING id
	`, ownerID, now).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'gemini', 'hwake-worker', 'example/repo', $2, $2) RETURNING id
	`, machineID, now).Scan(&agentID); err != nil {
		t.Fatalf("seed worker agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'gemini', 'hwake-coord', 'example/repo', $2, $2) RETURNING id
	`, machineID, now).Scan(&otherAgentID); err != nil {
		t.Fatalf("seed coord agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'hwk01', 'gemini', 'push', $2, $2) RETURNING id
	`, agentID, now.Add(-time.Hour)).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	seedThread := func(subject string, shared bool) int64 {
		var tid int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO threads (subject, created_by, state, scope, owner_user_id, created_at)
			VALUES ($1, $2, 'open', 'personal', $3, $4) RETURNING id
		`, subject, agentID, ownerID, now).Scan(&tid); err != nil {
			t.Fatalf("seed thread %s: %v", subject, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
			VALUES ($1, $2, $3, 'creator', $4)
		`, tid, agentID, sessID, now); err != nil {
			t.Fatalf("join worker to %s: %v", subject, err)
		}
		if shared {
			if _, err := pool.Exec(ctx, `
				INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
				VALUES ($1, $2, NULL, 'member', $3)
			`, tid, otherAgentID, now); err != nil {
				t.Fatalf("join coord to %s: %v", subject, err)
			}
		}
		return tid
	}

	_ = seedThread("Shared", true)
	wakeTID := seedThread("Alone with wakeup", false)
	plainAloneTID := seedThread("Alone without wakeup", false)

	if _, err := pool.Exec(ctx, `
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, interval_seconds, ends_at, next_fire_at, set_by_agent, set_by_session, set_at, state)
		VALUES ($1, 1, 'check status', $2, 1800, $3, $2, $4, $5, $6, 'active')
	`, wakeTID, now.Add(30*time.Minute), now.Add(2*time.Hour), agentID, sessID, now); err != nil {
		t.Fatalf("seed active wakeup: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, interval_seconds, ends_at, next_fire_at, finished_at, set_by_agent, set_by_session, set_at, state)
		VALUES ($1, 1, 'finished check', $2, 1800, $3, NULL, $4, $5, $6, $4, 'done')
	`, plainAloneTID, now.Add(-1*time.Hour), now.Add(1*time.Hour), now, agentID, sessID); err != nil {
		t.Fatalf("seed done wakeup: %v", err)
	}

	inventory, err := orchRepo.BuildSessionThreadInventory(ctx, sessID, agentID, now)
	if err != nil {
		t.Fatalf("BuildSessionThreadInventory: %v", err)
	}
	if len(inventory) != 3 {
		t.Fatalf("expected 3 threads in inventory, got %d", len(inventory))
	}
	brief := domain.BuildSuccessorInstruction(domain.HandoffInstructionInput{
		Automatic:   true,
		OldSession:  "hwake-worker@hwake-host#hwk01",
		HandoffNote: "Note.",
		Threads:     inventory,
	})
	if strings.Contains(brief, "First, before anything else:") {
		t.Fatalf("automatic brief must not force cross-thread post\n%s", brief)
	}
	if !strings.Contains(brief, fmt.Sprintf("It was alone in some threads (#%d).", plainAloneTID)) {
		t.Fatalf("expected alone warning for #%d only, got:\n%s", plainAloneTID, brief)
	}
	for _, inv := range inventory {
		if inv.ID == wakeTID && len(inv.Wakeups) != 1 {
			t.Fatalf("expected 1 active wakeup on thread %d, got %d", wakeTID, len(inv.Wakeups))
		}
	}
}
