package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestRequestStatusesSessionIndexMigration000183(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000183_")); err != nil {
		t.Fatalf("migrate pre-000183: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	session := seed.session(seed.claude, "", nil)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Support', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	message := seed.id(`INSERT INTO messages (thread_id, author_agent, kind, content, owner_user_id) VALUES ($1, $2, 'request', 'Answer the customer', $3) RETURNING id`, thread, seed.gemini, seed.user)
	pgExec(t, ctx, pool, `INSERT INTO request_statuses (message_id, agent_id, session_id) VALUES ($1, $2, $3)`, message, seed.claude, session)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000183: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000183_request_statuses_session_index.sql")
	if err != nil {
		t.Fatalf("read 000183: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if indexes := seed.id(`SELECT count(*) FROM pg_indexes WHERE indexname = 'ix_request_statuses_session'`); indexes != 1 {
		t.Errorf("%d indexes named ix_request_statuses_session", indexes)
	}
	if kept := seed.id(`SELECT count(*) FROM request_statuses WHERE session_id = $1`, session); kept != 1 {
		t.Errorf("%d requests of the session after the migration", kept)
	}
}
