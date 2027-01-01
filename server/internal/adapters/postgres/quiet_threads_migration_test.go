package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestQuietThreadsMigration000174(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000174_")); err != nil {
		t.Fatalf("migrate pre-000174: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	structure := seed.id(`INSERT INTO structures (owner_user_id) VALUES ($1) RETURNING id`, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO structure_versions (structure_id, number, name, purpose, plan) VALUES ($1, 1, 'Support', 'Answers customers', '{}')`, structure)
	crew := seed.id(`INSERT INTO crews (structure_id, version_number, name, mode) VALUES ($1, 1, 'Shop', 'observe') RETURNING id`, structure)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Review', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO crew_threads (thread_id, crew_id, structure_id, version_number, plan_object, plan_key, opened_by_seat) VALUES ($1, $2, $3, 1, 'template', 'review', 'desk')`, thread, crew, structure)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000174: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000174_quiet_awaited_threads.sql")
	if err != nil {
		t.Fatalf("read 000174: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM crew_threads WHERE thread_id = $1 AND quiet_told_at IS NULL`, thread); kept != 1 {
		t.Error("a thread that was open before the migration is missing or already told")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO messages (thread_id, owner_user_id, kind, content, event, created_at) VALUES ($1, $2, 'system', 'The thread is quiet.', 'answer_missing', now())`, thread, seed.user); err != nil {
		t.Errorf("answer_missing line refused by messages_event_check: %v", err)
	}
}
