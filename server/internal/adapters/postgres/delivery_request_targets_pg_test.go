package postgres_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestDeliveryRequestTargetsPG18(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx := context.Background()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	repo := postgres.NewOrchestrationRepo(pool)

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}

	ownerA := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ownera', 'Owner A', 'ownera@example.test', FALSE, $1) RETURNING id`, now)
	ownerB := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('ownerb', 'Owner B', 'ownerb@example.test', FALSE, $1) RETURNING id`, now)
	machineA := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'host-a', 'machine', $2) RETURNING id`, ownerA, now)
	machineB := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'secret-host-b', 'machine', $2) RETURNING id`, ownerB, now)

	newSession := func(ownerID, machineID int64, tool, name, code string) domain.DeliverySessionState {
		agentID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
			VALUES ($1, $2, $3, 'example/repo', $4, $4) RETURNING id`, machineID, tool, name, now)
		sessionID := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
			VALUES ($1, $2, $3, 'push', $4, $4) RETURNING id`, agentID, code, tool, now)
		return domain.DeliverySessionState{SessionID: sessionID, AgentID: agentID, MachineID: machineID, OwnerUserID: ownerID, WakeMode: "push"}
	}

	sender := newSession(ownerA, machineA, "codex", "sender", "snd01")
	targetA := newSession(ownerA, machineA, "claude-code", "secret-target-a", "trg01")
	observerA := newSession(ownerA, machineA, "gemini", "observer", "obs01")
	observerB := newSession(ownerB, machineB, "claude-code", "observer-b", "obs02")

	threadID := insert(`INSERT INTO threads (subject, created_by, created_at, state, scope, owner_user_id, last_activity_at)
		VALUES ('Target test', $1, $2, 'open', 'personal', $3, $2) RETURNING id`, sender.AgentID, now, ownerA)
	for _, st := range []domain.DeliverySessionState{sender, targetA, observerA, observerB} {
		exec(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, reads_from)
			VALUES ($1, $2, $3, 'member', 0)`, threadID, st.AgentID, st.SessionID)
	}

	targetedMsgID := insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'do task', $5) RETURNING id`,
		threadID, ownerA, sender.AgentID, sender.SessionID, now)
	exec(`INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`,
		targetedMsgID, targetA.AgentID, targetA.SessionID)

	untargetedMsgID := insert(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, created_at)
		VALUES ($1, $2, 'request', $3, $4, 'anyone?', $5) RETURNING id`,
		threadID, ownerA, sender.AgentID, sender.SessionID, now.Add(time.Second))

	findItem := func(items []domain.DeliveryItem, msgID int64) domain.DeliveryItem {
		t.Helper()
		for _, it := range items {
			if it.Kind == "message" && it.MessageID == msgID {
				return it
			}
		}
		t.Fatalf("message %d not found in %+v", msgID, items)
		return domain.DeliveryItem{}
	}

	obsAItems, err := repo.FetchUndeliveredItems(ctx, observerA, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems(observerA): %v", err)
	}
	obsATargeted := findItem(obsAItems, targetedMsgID)
	if obsATargeted.RequestForMe {
		t.Fatalf("observerA RequestForMe = true, want false")
	}
	if !slices.Equal(obsATargeted.RequestTargets, []string{"secret-target-a@host-a#trg01"}) {
		t.Fatalf("observerA RequestTargets = %v, want [secret-target-a@host-a#trg01]", obsATargeted.RequestTargets)
	}
	obsAUntargeted := findItem(obsAItems, untargetedMsgID)
	if len(obsAUntargeted.RequestTargets) != 0 {
		t.Fatalf("observerA untargeted RequestTargets = %v, want empty", obsAUntargeted.RequestTargets)
	}

	targetItems, err := repo.FetchUndeliveredItems(ctx, targetA, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems(targetA): %v", err)
	}
	targetTargeted := findItem(targetItems, targetedMsgID)
	if !targetTargeted.RequestForMe {
		t.Fatalf("targetA RequestForMe = false, want true")
	}

	obsBItems, err := repo.FetchUndeliveredItems(ctx, observerB, 0, 0, 50)
	if err != nil {
		t.Fatalf("FetchUndeliveredItems(observerB): %v", err)
	}
	obsBTargeted := findItem(obsBItems, targetedMsgID)
	if obsBTargeted.RequestForMe {
		t.Fatalf("observerB RequestForMe = true, want false")
	}
	if !slices.Equal(obsBTargeted.RequestTargets, []string{"agent of Owner A · Claude Code"}) {
		t.Fatalf("observerB RequestTargets = %v, want [agent of Owner A · Claude Code]", obsBTargeted.RequestTargets)
	}
}
