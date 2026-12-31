package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestTimedQuestionExpiresUnanswered(t *testing.T) {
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
	blockingID := ask("blocking", nil)
	ask("background", nil)
	mustExec(`INSERT INTO question_reminders (message_id, user_id, remind_at) VALUES ($1, $2, $3)`, dueID, userID, now.Add(time.Hour))

	worker := postgres.NewWorkerRepo(pool)
	messaging := postgres.NewMessagingRepo(pool)

	cands, err := worker.ListDueQuestionExpiries(ctx, now, 10)
	if err != nil {
		t.Fatalf("list due expiries: %v", err)
	}
	if len(cands) != 1 || cands[0] != dueID {
		t.Fatalf("due expiries = %+v, want only question %d", cands, dueID)
	}

	counts, err := messaging.CountOpenQuestionTiming(ctx, thread, session, now, now.Add(-time.Hour), nil)
	if err != nil {
		t.Fatalf("count before expiry: %v", err)
	}
	if counts.TimedInSession != 1 || counts.TimedInThread != 1 || counts.FirstTimedInSession != laterID ||
		counts.BlockingInSession != 1 || counts.FirstBlockingInSession != blockingID || counts.ExpiredInWindow != 0 {
		t.Fatalf("counts before expiry = %+v", counts)
	}

	outcome, expired, err := worker.ExpireQuestion(ctx, cands[0], now)
	if err != nil || !expired || outcome.LineMessageID == 0 || outcome.AuthorSessionID == nil || *outcome.AuthorSessionID != session {
		t.Fatalf("expire due question: outcome=%+v expired=%v err=%v", outcome, expired, err)
	}
	var done int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM request_statuses WHERE message_id = $1 AND done_at = $2 AND result = 'expired'`, dueID, now).Scan(&done); err != nil || done != 1 {
		t.Fatalf("recipients ended as expired = %d (%v), want 1", done, err)
	}
	_, again, err := worker.ExpireQuestion(ctx, cands[0], now)
	if err != nil || again {
		t.Fatalf("expire twice: expired=%v err=%v, want false and no error", again, err)
	}

	var withdrawn, byNull, expiredAtSet bool
	var reason string
	if err := pool.QueryRow(ctx, `SELECT withdrawn_at IS NOT NULL, withdrawn_by IS NULL, COALESCE(withdrawn_reason, ''), expired_at = $2
		FROM messages WHERE id = $1`, dueID, now).Scan(&withdrawn, &byNull, &reason, &expiredAtSet); err != nil {
		t.Fatalf("read expired question: %v", err)
	}
	if !withdrawn || !byNull || reason != "expired" || !expiredAtSet {
		t.Fatalf("expired question: withdrawn %v by NULL %v reason %q expired_at %v", withdrawn, byNull, reason, expiredAtSet)
	}

	var reminders, lines int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM question_reminders WHERE message_id = $1`, dueID).Scan(&reminders); err != nil || reminders != 0 {
		t.Fatalf("reminders of the expired question = %d (%v), want 0", reminders, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM messages
		WHERE thread_id = $1 AND kind = 'system' AND event = 'question_expired' AND (event_data->>'request_id')::bigint = $2`, thread, dueID).Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("question_expired lines = %d (%v), want 1", lines, err)
	}

	if cands, err := worker.ListDueQuestionExpiries(ctx, now, 10); err != nil || len(cands) != 0 {
		t.Fatalf("due expiries after expiry = %+v (%v), want none", cands, err)
	}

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

func TestQuestionExpiryLeavesClosedAndSettlesPartlyAnsweredEach(t *testing.T) {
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
	carolID := one(`INSERT INTO users (login, display_name, email) VALUES ('carol-expiry', 'Carol', 'carol-expiry@example.test') RETURNING id`)
	machine := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'alice-expiry-box', 'machine') RETURNING id`, userID)
	author := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'alice-expiry-agent', 'demo') RETURNING id`, machine)
	alice := one(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'alice', 'demo', $2) RETURNING id`, machine, userID)
	carol := one(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'carol', 'demo', $2) RETURNING id`, machine, carolID)
	session := one(`INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'alx01', 'claude', 'push') RETURNING id`, author)
	thread := one(`INSERT INTO threads (subject, owner_user_id, created_by, scope, state) VALUES ('Expiry', $1, $2, 'personal', 'open') RETURNING id`, userID, author)

	due := now.Add(-time.Minute)
	ask := func(mode string) int64 {
		t.Helper()
		return one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, author_session, content, answer_mode, urgency, expires_at, created_at)
			VALUES ($1, $2, 'request', $3, $4, 'Which option?', $5, 'normal', $6, $7) RETURNING id`,
			thread, userID, author, session, mode, &due, now)
	}

	closedID := ask("any")
	mustExec(`INSERT INTO request_statuses (message_id, agent_id, closed_at, closed_cause) VALUES ($1, $2, $3, 'left_thread')`, closedID, alice, now)

	eachID := ask("each")
	mustExec(`INSERT INTO request_statuses (message_id, agent_id, answered_at, done_at, result, answer_text) VALUES ($1, $2, $3, $3, 'Option A', 'Option A')`, eachID, alice, now)
	mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, eachID, carol)

	worker := postgres.NewWorkerRepo(pool)
	cands, err := worker.ListDueQuestionExpiries(ctx, now, 10)
	if err != nil {
		t.Fatalf("list due expiries: %v", err)
	}
	if len(cands) != 1 || cands[0] != eachID {
		t.Fatalf("due expiries = %+v, want only the partly answered each question %d (the closed one is left alone)", cands, eachID)
	}

	outcome, expired, err := worker.ExpireQuestion(ctx, cands[0], now)
	if err != nil || !expired || outcome.LineMessageID == 0 {
		t.Fatalf("settle the partly answered each question: outcome=%+v expired=%v err=%v", outcome, expired, err)
	}

	var answered, withdrawn, expiredAtSet bool
	if err := pool.QueryRow(ctx, `SELECT answered_at IS NOT NULL, withdrawn_at IS NOT NULL, expired_at IS NOT NULL
		FROM messages WHERE id = $1`, eachID).Scan(&answered, &withdrawn, &expiredAtSet); err != nil {
		t.Fatalf("read settled question: %v", err)
	}
	if !answered || withdrawn || expiredAtSet {
		t.Fatalf("settled each question: answered %v withdrawn %v expired_at set %v, want answered and neither withdrawn nor expired", answered, withdrawn, expiredAtSet)
	}

	var carolClosed bool
	if err := pool.QueryRow(ctx, `SELECT closed_at IS NOT NULL AND closed_cause = 'expired' FROM request_statuses WHERE message_id = $1 AND agent_id = $2`, eachID, carol).Scan(&carolClosed); err != nil || !carolClosed {
		t.Fatalf("the recipient who never answered is closed = %v (%v), want true", carolClosed, err)
	}

	var lines int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM messages
		WHERE thread_id = $1 AND kind = 'system' AND event = 'question_expired' AND (event_data->>'answers')::int = 1`, thread).Scan(&lines); err != nil || lines != 1 {
		t.Fatalf("question_expired lines = %d (%v), want one counting the answer", lines, err)
	}

	if cands, err := worker.ListDueQuestionExpiries(ctx, now, 10); err != nil || len(cands) != 0 {
		t.Fatalf("due expiries after settling = %+v (%v), want none", cands, err)
	}

	mustExec(`UPDATE threads SET state = 'closed', closed_at = $2 WHERE id = $1`, thread, now)
	silentID := ask("any")
	mustExec(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2)`, silentID, alice)
	outcome, expired, err = worker.ExpireQuestion(ctx, silentID, now)
	if err != nil || !expired || outcome.LineMessageID != 0 {
		t.Fatalf("expiry in a closed thread: outcome=%+v expired=%v err=%v, want no line", outcome, expired, err)
	}
	var stamped bool
	if err := pool.QueryRow(ctx, `SELECT expired_at IS NOT NULL FROM messages WHERE id = $1`, silentID).Scan(&stamped); err != nil || !stamped {
		t.Fatalf("closed thread question expired = %v (%v), want true", stamped, err)
	}
}

func TestQuestionExpiryWaitsForAConcurrentClosure(t *testing.T) {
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

	userID := one(`INSERT INTO users (login, display_name, email) VALUES ('alice-expiry', 'Alice', 'alice-expiry@example.test') RETURNING id`)
	machine := one(`INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'alice-expiry-box', 'machine') RETURNING id`, userID)
	author := one(`INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'alice-expiry-agent', 'demo') RETURNING id`, machine)
	human := one(`INSERT INTO agents (machine_id, agent_type, name, repo, user_id) VALUES ($1, 'human', 'alice', 'demo', $2) RETURNING id`, machine, userID)
	thread := one(`INSERT INTO threads (subject, owner_user_id, created_by, scope, state) VALUES ('Expiry', $1, $2, 'personal', 'open') RETURNING id`, userID, author)
	question := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, expires_at, created_at)
		VALUES ($1, $2, 'request', $3, 'Which option?', $4, $5) RETURNING id`, thread, userID, author, now.Add(-time.Minute), now)
	status := one(`INSERT INTO request_statuses (message_id, agent_id) VALUES ($1, $2) RETURNING id`, question, human)

	closing, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin closure: %v", err)
	}
	defer func() { _ = closing.Rollback(ctx) }()
	if _, err := closing.Exec(ctx, `SELECT 1 FROM messages WHERE id = $1 FOR UPDATE`, question); err != nil {
		t.Fatalf("lock question: %v", err)
	}
	if _, err := closing.Exec(ctx, `UPDATE request_statuses SET closed_at = $2, closed_cause = 'left_thread' WHERE id = $1`, status, now); err != nil {
		t.Fatalf("close recipient: %v", err)
	}

	type outcome struct {
		expired bool
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		_, expired, err := postgres.NewWorkerRepo(pool).ExpireQuestion(ctx, question, now)
		done <- outcome{expired, err}
	}()
	time.Sleep(200 * time.Millisecond)
	if err := closing.Commit(ctx); err != nil {
		t.Fatalf("commit closure: %v", err)
	}
	if got := <-done; got.err != nil || got.expired {
		t.Fatalf("expiry after a concurrent closure: expired=%v err=%v, want false and no error", got.expired, got.err)
	}
	var withdrawn bool
	if err := pool.QueryRow(ctx, `SELECT withdrawn_at IS NOT NULL FROM messages WHERE id = $1`, question).Scan(&withdrawn); err != nil || withdrawn {
		t.Fatalf("closed question withdrawn = %v (%v), want false", withdrawn, err)
	}
}
