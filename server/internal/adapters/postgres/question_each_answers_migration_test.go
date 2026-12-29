package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestQuestionEachAnswersMigration000118(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000118_")); err != nil {
		t.Fatalf("migrate pre-000118: %v", err)
	}
	now := time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)
	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	userID := one(`INSERT INTO users (login, display_name, email, state) VALUES ('mig-a', 'Mig A', 'mig-a@example.test', 'active') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, is_operator, is_interface, created_at) VALUES ('mig-box', $1, 'machine', FALSE, FALSE, $2) RETURNING id`, userID, now)
	human := one(`INSERT INTO agents (machine_id, user_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, $2, 'mig-a', 'human', '', $3, $3) RETURNING id`, machine, userID, now)
	author := one(`INSERT INTO agents (machine_id, name, agent_type, repo, created_at, last_seen_at) VALUES ($1, 'mig-author', 'claude-code', 'alpha', $2, $2) RETURNING id`, machine, now)
	thread := one(`INSERT INTO threads (subject, created_by, scope, owner_user_id, state, created_at, last_activity_at) VALUES ('Migration thread', $1, 'personal', $2, 'open', $3, $3) RETURNING id`, author, userID, now)
	card := func(keyID any) int64 {
		id := one(`INSERT INTO messages (thread_id, owner_user_id, kind, author_agent, content, options, answer_options, answer_text, answered_at, answered_by, content_key_id, created_at) VALUES ($1, $2, 'request', $3, 'Ship it?', '["Yes","No"]'::jsonb, '[0]'::jsonb, 'go ahead', $4, $5, $6, $4) RETURNING id`, thread, userID, author, now, human, keyID)
		one(`INSERT INTO request_statuses (message_id, agent_id, done_at, result) VALUES ($1, $2, $3, 'Yes') RETURNING id`, id, human, now)
		return id
	}
	clear, encrypted := card(nil), card("key-1")

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000118: %v", err)
	}
	check := func(label string) {
		t.Helper()
		for _, c := range []struct {
			id       int64
			wantText bool
		}{{clear, true}, {encrypted, false}} {
			var (
				mode     string
				opts     string
				text     *string
				answered *time.Time
				left     *time.Time
			)
			if err := pool.QueryRow(ctx, `
				SELECT m.answer_mode, rs.answer_options::text, rs.answer_text, rs.answered_at, rs.left_at
				FROM messages m JOIN request_statuses rs ON rs.message_id = m.id
				WHERE m.id = $1`, c.id).Scan(&mode, &opts, &text, &answered, &left); err != nil {
				t.Fatalf("%s: read card %d: %v", label, c.id, err)
			}
			if mode != "any" || opts != "[0]" || answered == nil || !answered.Equal(now) || left != nil {
				t.Fatalf("%s: card %d = %s %s %v %v", label, c.id, mode, opts, answered, left)
			}
			if (text != nil) != c.wantText {
				t.Fatalf("%s: card %d answer_text = %v, want copied=%v", label, c.id, text, c.wantText)
			}
		}
	}
	check("after 000118")

	body, err := fs.ReadFile(migrations.FS, "000118_question_each_answers.sql")
	if err != nil {
		t.Fatalf("read 000118: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000118: %v", err)
	}
	check("after re-run")
	if _, err := pool.Exec(ctx, `UPDATE messages SET answer_mode = 'some' WHERE id = $1`, clear); err == nil {
		t.Fatal("answer_mode accepts a value outside any, each")
	}
}
