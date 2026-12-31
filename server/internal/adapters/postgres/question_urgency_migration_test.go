package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestQuestionUrgencyMigration000155(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000155_")); err != nil {
		t.Fatalf("migrate pre-000155: %v", err)
	}
	var userID, machineID, agentID, threadID, msgID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('alice-urgency', 'Alice', 'alice-urgency@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'alice-box', 'machine') RETURNING id`, userID).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'alice-agent', 'demo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Urgency', $1, $2, 'personal') RETURNING id`, userID, agentID).Scan(&threadID); err != nil {
		t.Fatalf("seed thread: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, created_at) VALUES ($1, $2, 'request', $3, 'Which one?', now()) RETURNING id`, threadID, userID, agentID).Scan(&msgID); err != nil {
		t.Fatalf("seed question: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000155: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000155_question_urgency.sql")
	if err != nil {
		t.Fatalf("read 000155: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000155: %v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO request_statuses (message_id, agent_id, closed_at, closed_cause) VALUES ($1, $2, now(), 'expired')`, msgID, agentID); err != nil {
		t.Fatalf("expired closed cause refused: %v", err)
	}

	var urgency string
	var expiresNull, expiredNull bool
	if err := pool.QueryRow(ctx, `SELECT urgency, expires_at IS NULL, expired_at IS NULL FROM messages WHERE id = $1`, msgID).Scan(&urgency, &expiresNull, &expiredNull); err != nil {
		t.Fatalf("read upgraded question: %v", err)
	}
	if urgency != "normal" || !expiresNull || !expiredNull {
		t.Fatalf("upgraded question = %q expires null %v expired null %v, want normal, true, true", urgency, expiresNull, expiredNull)
	}

	rejected := map[string]struct {
		query string
		args  []any
	}{
		"unknown urgency":          {`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, urgency, created_at) VALUES ($1, $2, 'request', $3, 'x', 'urgent', now())`, []any{threadID, userID, agentID}},
		"background with expiry":   {`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, urgency, expires_at, created_at) VALUES ($1, $2, 'request', $3, 'x', 'background', now() + interval '5 minutes', now())`, []any{threadID, userID, agentID}},
		"expired without withdraw": {`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, expires_at, expired_at, created_at) VALUES ($1, $2, 'request', $3, 'x', now(), now(), now())`, []any{threadID, userID, agentID}},
		"bogus event":              {`INSERT INTO messages (thread_id, owner_user_id, kind, content, event, created_at) VALUES ($1, $2, 'system', 'x', 'bogus_event', now())`, []any{threadID, userID}},
	}
	for name, tc := range rejected {
		if _, err := pool.Exec(ctx, tc.query, tc.args...); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}

	if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, content, event, created_at) VALUES ($1, $2, 'system', 'The question expired.', 'question_expired', now())`, threadID, userID); err != nil {
		t.Fatalf("question_expired line refused by messages_event_check: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, urgency, expires_at, created_at) VALUES ($1, $2, 'request', $3, 'Timed?', 'blocking', now() + interval '5 minutes', now())`, threadID, userID, agentID); err != nil {
		t.Fatalf("blocking timed question refused: %v", err)
	}
}
