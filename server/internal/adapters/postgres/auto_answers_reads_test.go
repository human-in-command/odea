package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

// TestAutomaticAnswerReads reads hand-placed auto_answers rows through every
// query that knows an answer was automatic.
func TestAutomaticAnswerReads(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	seed := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := seed(`INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('autoreader', 'Auto Reader', 'reader@example.test', TRUE, $1) RETURNING id`, now)
	machineID := seed(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	agentID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	humanID := seed(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'person', 'demo', $2) RETURNING id`, machineID, userID)
	threadID := seed(`INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)
	message := func(kind string, author int64, at time.Time) int64 {
		return seed(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at)
			VALUES ($1, $2, $3, $4, 'text', $5) RETURNING id`, threadID, userID, kind, author, at)
	}
	card := message("request", agentID, now)
	human := message("message", humanID, now.Add(time.Minute))
	answer := message("message", humanID, now.Add(2*time.Minute))
	seed(`INSERT INTO auto_answers (message_id, status, answer_message_id, planned_at, sent_at)
		VALUES ($1, 'sent', $2, $3, $3) RETURNING id`, card, answer, now)
	seed(`INSERT INTO decisions (thread_id, kind, text, said_by_human, message_id, author_agent, created_at)
		VALUES ($1, 'decision', 'go', TRUE, $2, $3, $4) RETURNING id`, threadID, answer, agentID, now)

	sessionID := seed(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, started_at, last_seen_at)
		VALUES ($1, 'auto1', 'claude-code', 'push', $2, $2) RETURNING id`, agentID, now)
	seed(`INSERT INTO thread_participants (thread_id, agent_id, session_id, role, joined_at)
		VALUES ($1, $2, $3, 'creator', $4) RETURNING thread_id`, threadID, agentID, sessionID, now)

	orch := postgres.NewOrchestrationRepo(pool)
	ui := postgres.NewUIRepo(pool)
	msgs := postgres.NewMessagingRepo(pool)
	check := func(status string, automatic bool) {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE auto_answers SET status = $1, corrected_at = $2 WHERE message_id = $3`, status, now, card); err != nil {
			t.Fatalf("set status: %v", err)
		}
		approval, err := orch.GetLaunchApproval(ctx, answer, agentID, nil)
		if err != nil || approval.IsAutomaticAnswer != automatic {
			t.Errorf("%s: approval automatic = %v, %v", status, approval.IsAutomaticAnswer, err)
		}
		if other, err := orch.GetLaunchApproval(ctx, human, agentID, nil); err != nil || other.IsAutomaticAnswer {
			t.Errorf("%s: a human message is not automatic: %v", status, err)
		}
		extras, err := msgs.ListMessageExtrasRaw(ctx, []int64{answer})
		if err != nil || len(extras) != 1 || extras[0].IsAutomaticAnswer != automatic {
			t.Errorf("%s: extras = %+v, %v", status, extras, err)
		}
		row, err := msgs.GetRequestDetailRow(ctx, card)
		if err != nil || row.IsAutomaticAnswer != (status == "sent") {
			t.Errorf("%s: request automatic = %v, %v", status, row.IsAutomaticAnswer, err)
		}
		decisions, err := msgs.ListThreadDecisionRows(ctx, threadID, 0, 10)
		if err != nil || len(decisions) != 1 || decisions[0].CitesAutomaticAnswer != automatic {
			t.Errorf("%s: decisions = %+v, %v", status, decisions, err)
		}
		silent, err := ui.ListSilentSessionCandidates(ctx, userID)
		lastHuman := now.Add(2 * time.Minute)
		if automatic {
			lastHuman = now.Add(time.Minute)
		}
		if err != nil || len(silent) != 1 || silent[0].LastHumanAt == nil || !silent[0].LastHumanAt.Equal(lastHuman) {
			t.Errorf("%s: presence = %+v, %v; want %v", status, silent, err, lastHuman)
		}
		inventory, err := orch.BuildSessionThreadInventory(ctx, sessionID, agentID, now)
		corrected := status == "corrected"
		if err != nil || len(inventory) != 1 || (len(inventory[0].CorrectedCards) == 1) != corrected {
			t.Errorf("%s: corrected cards = %+v, %v", status, inventory, err)
		}
	}
	check("held", false)
	check("sent", true)
	check("corrected", true)
}
