package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestCountOpenQuestionTiming(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	mustExec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}

	userID := one(`INSERT INTO users (login, display_name, email) VALUES ('alice-expiry', 'Alice', 'alice-expiry@example.test') RETURNING id`)
	machine := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'alice-expiry-box', 'machine') RETURNING id`, userID)
	author := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'alice-expiry-agent', 'demo') RETURNING id`, machine)
	human := one(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'alice', 'demo', $2) RETURNING id`, machine, userID)
	session := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'alx01', 'claude', 'push') RETURNING id`, author)
	thread := one(`INSERT INTO threads (subject, owner_user_id, created_by, scope, state) VALUES ('Expiry', $1, $2, 'personal', 'open') RETURNING id`, userID, author)

	ask := func(urgency string, expiresAt *time.Time) int64 {
		t.Helper()
		id := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, answer_mode, urgency, expires_at, created_at)
			VALUES ($1, $2, 'request', $3, $4, 'Which option?', 'any', $5, $6, $7) RETURNING id`,
			thread, userID, author, session, urgency, expiresAt, now)
		mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, id, human)
		return id
	}
	due := now.Add(-time.Minute)
	later := now.Add(5 * time.Minute)
	dueID := ask("normal", &due)
	laterID := ask("normal", &later)
	ask("blocking", &due)
	blockingID := ask("blocking", nil)
	ask("background", nil)
	messaging := postgres.NewMessagingRepo(pool)

	counts, err := messaging.CountOpenQuestionTiming(ctx, thread, session, now, now.Add(-time.Hour), nil)
	if err != nil {
		t.Fatalf("count before expiry: %v", err)
	}
	if counts.TimedInSession != 1 || counts.TimedInThread != 1 || counts.FirstTimedInSession != laterID ||
		counts.BlockingInSession != 1 || counts.FirstBlockingInSession != blockingID || counts.ExpiredInWindow != 0 {
		t.Fatalf("counts before expiry = %+v", counts)
	}

	mustExec(`UPDATE messages SET withdrawn_at = $2, expired_at = $2 WHERE id = $1`, dueID, now)

	counts, err = messaging.CountOpenQuestionTiming(ctx, thread, session, now, now.Add(-time.Hour), nil)
	if err != nil {
		t.Fatalf("count after expiry: %v", err)
	}
	if counts.TimedInSession != 1 || counts.TimedInThread != 1 || counts.FirstTimedInSession != laterID || counts.ExpiredInWindow != 1 {
		t.Fatalf("counts after expiry = %+v", counts)
	}
	replaced, err := messaging.CountOpenQuestionTiming(ctx, thread, session, now, now.Add(-time.Hour), []int64{laterID})
	if err != nil {
		t.Fatalf("count with replaces: %v", err)
	}
	if replaced.TimedInSession != 0 || replaced.TimedInThread != 0 || replaced.FirstTimedInSession != 0 || replaced.ExpiredInWindow != 1 {
		t.Fatalf("counts when the open timed question is replaced = %+v", replaced)
	}
	outside, err := messaging.CountOpenQuestionTiming(ctx, thread, session, now, now.Add(time.Minute), nil)
	if err != nil {
		t.Fatalf("count with later window: %v", err)
	}
	if outside.ExpiredInWindow != 0 {
		t.Fatalf("expired outside the window counted: %+v", outside)
	}
	successor := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode, relaunch_of) VALUES ($1, 'alx02', 'claude', 'push', $2) RETURNING id`, author, session)
	inherited, err := messaging.CountOpenQuestionTiming(ctx, thread, successor, now, now.Add(-time.Hour), nil)
	if err != nil {
		t.Fatalf("count for the successor: %v", err)
	}
	if inherited.ExpiredInWindow != 1 || inherited.TimedInSession != 0 {
		t.Fatalf("successor counts = %+v, want the predecessor's expiry and no timed question of its own", inherited)
	}
}
