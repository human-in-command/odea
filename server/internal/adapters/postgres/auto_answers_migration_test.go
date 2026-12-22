package postgres_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestAutoAnswersMigration000076(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000076_")); err != nil {
		t.Fatalf("migrate pre-000076: %v", err)
	}

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var userID, machineID, agentID, repoID, threadID, messageID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin, created_at)
		VALUES ('autouser', 'Auto User', 'auto@example.test', TRUE, $1) RETURNING id
	`, now).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO repositories (owner_user_id, canonical_key, display_name)
		VALUES ($1, 'example/app', 'app') RETURNING id
	`, userID).Scan(&repoID); err != nil {
		t.Fatalf("seed repository: %v", err)
	}
	seed := func(dst *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dst); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&threadID, `INSERT INTO threads (subject, owner_user_id, created_by, scope) VALUES ('Cards', $1, $2, 'personal') RETURNING id`, userID, agentID)
	seed(&messageID, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, recommended, created_at)
		VALUES ($1, $2, 'request', $3, 'pick one', '["a","b"]', 0, $4) RETURNING id
	`, threadID, userID, agentID, now)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000076: %v", err)
	}

	// Old rows keep NULL: nothing is guessed.
	var confidences, stakes *string
	var project *int64
	if err := pool.QueryRow(ctx, `
		SELECT confidences::text, stakes, project_id FROM messages WHERE id = $1
	`, messageID).Scan(&confidences, &stakes, &project); err != nil {
		t.Fatalf("read old card: %v", err)
	}
	if confidences != nil || stakes != nil || project != nil {
		t.Fatalf("old card = %v %v %v, want all NULL", confidences, stakes, project)
	}
	var threshold *string
	var setAt *time.Time
	for _, table := range []string{"users", "repositories"} {
		if err := pool.QueryRow(ctx, `SELECT auto_answer_threshold, auto_answer_threshold_set_at FROM `+table+` LIMIT 1`).Scan(&threshold, &setAt); err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		if threshold != nil || setAt != nil {
			t.Fatalf("%s threshold = %v at %v, want NULL", table, threshold, setAt)
		}
	}

	// New card columns and thresholds accept the closed lists.
	if _, err := pool.Exec(ctx, `
		UPDATE messages SET confidences = '[90, 10]', stakes = 'none', project_id = $2 WHERE id = $1
	`, messageID, repoID); err != nil {
		t.Fatalf("set card columns: %v", err)
	}
	for _, table := range []string{"users", "repositories"} {
		if _, err := pool.Exec(ctx, `UPDATE `+table+` SET auto_answer_threshold = 'from_90', auto_answer_threshold_set_at = $1`, now); err != nil {
			t.Fatalf("set %s threshold: %v", table, err)
		}
	}

	// Values outside the closed lists are refused.
	for name, stmt := range map[string]string{
		"stakes":            `UPDATE messages SET stakes = 'unknown' WHERE id = $1`,
		"confidences shape": `UPDATE messages SET confidences = '{"a":1}' WHERE id = $1`,
		"user threshold":    `UPDATE users SET auto_answer_threshold = 'from_50' WHERE id = $1`,
		"repo threshold":    `UPDATE repositories SET auto_answer_threshold = 'always' WHERE id = $1`,
	} {
		id := messageID
		switch name {
		case "user threshold":
			id = userID
		case "repo threshold":
			id = repoID
		}
		if _, err := pool.Exec(ctx, stmt, id); err == nil {
			t.Fatalf("%s: expected CHECK violation", name)
		}
	}

	// auto_answers: one row per card, closed status list.
	insert := `INSERT INTO auto_answers (message_id, status, planned_at) VALUES ($1, $2, $3)`
	if _, err := pool.Exec(ctx, insert, messageID, "held", now); err != nil {
		t.Fatalf("insert auto answer: %v", err)
	}
	if _, err := pool.Exec(ctx, insert, messageID, "sent", now); err == nil {
		t.Fatal("expected unique violation: one auto answer per card")
	}
	if _, err := pool.Exec(ctx, `UPDATE auto_answers SET status = 'sent', sent_at = $2 WHERE message_id = $1`, messageID, now); err != nil {
		t.Fatalf("held to sent: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auto_answers SET status = 'deleted' WHERE message_id = $1`, messageID); err == nil {
		t.Fatal("expected CHECK violation for an unknown status")
	}

	// The answer message stays NULL until a later lot sets it, and must exist.
	var answerRef *int64
	if err := pool.QueryRow(ctx, `SELECT answer_message_id FROM auto_answers WHERE message_id = $1`, messageID).Scan(&answerRef); err != nil || answerRef != nil {
		t.Fatalf("answer_message_id = %v, %v; want NULL", answerRef, err)
	}
	var answerID int64
	seed(&answerID, `
		INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, reply_to, created_at)
		VALUES ($1, $2, 'message', $3, 'auto answer', $4, $5) RETURNING id
	`, threadID, userID, agentID, messageID, now)
	if _, err := pool.Exec(ctx, `UPDATE auto_answers SET answer_message_id = $2 WHERE message_id = $1`, messageID, answerID); err != nil {
		t.Fatalf("set answer_message_id: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auto_answers SET answer_message_id = $2 WHERE message_id = $1`, messageID, answerID+1000000); err == nil {
		t.Fatal("expected foreign key violation for an unknown answer message")
	}

	// Idempotent rerun of the SQL body (single-transaction safe).
	body, err := fs.ReadFile(migrations.FS, "000076_auto_answers.sql")
	if err != nil {
		t.Fatalf("read 000076: %v", err)
	}
	if strings.Contains(strings.ToUpper(string(body)), "CONCURRENTLY") {
		t.Fatal("000076 must stay single-transaction safe")
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000076: %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM auto_answers WHERE message_id = $1`, messageID).Scan(&status); err != nil || status != "sent" {
		t.Fatalf("auto answer after rerun = %q, %v; want sent", status, err)
	}
}
