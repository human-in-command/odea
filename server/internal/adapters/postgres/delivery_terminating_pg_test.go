package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

func TestDeliverySessionStateTerminatingPG18(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	repo := postgres.NewOrchestrationRepo(pool)

	insert := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
		return id
	}

	userID := insert(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('termown', 'Term Owner', 'termown@example.test', FALSE, $1) RETURNING id`, now)
	machineID := insert(`INSERT INTO machines (owner_user_id, name, kind, created_at)
		VALUES ($1, 'term-host', 'machine', $2) RETURNING id`, userID, now)
	agentID := insert(`INSERT INTO agents (machine_id, agent_type, name, repo, created_at, last_seen_at)
		VALUES ($1, 'claude-code', 'worker', 'example/repo', $2, $2) RETURNING id`, machineID, now)
	sessionID := insert(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'trm01', 'claude-code', 'push', $2, $2) RETURNING id`, agentID, now)

	checkHeld := func(label string, want bool) {
		t.Helper()
		one, err := repo.GetDeliverySessionState(ctx, sessionID)
		if err != nil {
			t.Fatalf("%s GetDeliverySessionState: %v", label, err)
		}
		if one.Terminating != want || one.DeliveryHeld() != want {
			t.Errorf("%s single: Terminating=%v DeliveryHeld=%v, want %v", label, one.Terminating, one.DeliveryHeld(), want)
		}
		many, err := repo.GetDeliverySessionStates(ctx, []int64{sessionID})
		if err != nil {
			t.Fatalf("%s GetDeliverySessionStates: %v", label, err)
		}
		if st := many[sessionID]; st.Terminating != want || st.DeliveryHeld() != want {
			t.Errorf("%s batch: Terminating=%v DeliveryHeld=%v, want %v", label, st.Terminating, st.DeliveryHeld(), want)
		}
	}

	checkHeld("no terminate action", false)

	actionID := insert(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, requested_at)
		VALUES ($1, $2, 'operator', 'termown@odea', 1, 'requested', $3) RETURNING id`, domain.ActionTypeSessionTerminate, sessionID, now)
	checkHeld("requested terminate", true)

	if _, err := pool.Exec(ctx, `UPDATE actions SET state = 'in_progress' WHERE id = $1`, actionID); err != nil {
		t.Fatalf("update to in_progress: %v", err)
	}
	checkHeld("in_progress terminate", true)

	if _, err := pool.Exec(ctx, `UPDATE actions SET state = 'failed' WHERE id = $1`, actionID); err != nil {
		t.Fatalf("update to failed: %v", err)
	}
	checkHeld("failed terminate resumes delivery", false)
}
