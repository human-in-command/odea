package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/testpg"
)

func TestUIHotReadIndexesMigration000190(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000190_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	now := time.Now().UTC().Truncate(time.Second)
	seed := newLineageSeed(t, ctx, pool)
	thread := seed.id(`INSERT INTO threads (subject, created_by, scope, owner_user_id) VALUES ('Alice Review', $1, 'personal', $2) RETURNING id`, seed.claude, seed.user)
	docMsg := seed.id(`
		INSERT INTO messages (thread_id, owner_user_id, author_agent, kind, content, event, event_data, created_at)
		VALUES ($1, $2, $3, 'system', 'Document sent', 'document', '{"deck":true,"document_id":1,"round":1,"feedback":true}'::jsonb, $4)
		RETURNING id
	`, thread, seed.user, seed.claude, now)
	wakeup := seed.id(`
		INSERT INTO wakeups (thread_id, number, body, first_fire_at, ends_at, next_fire_at, set_by_agent, state)
		VALUES ($1, 1, 'Check progress', $2, $3, $2, $4, 'active')
		RETURNING id
	`, thread, now.Add(time.Hour), now.Add(24*time.Hour), seed.claude)
	account := seed.id(`
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'anthropic', 'Alice Key', 'api_key', 'alice-key-000190')
		RETURNING id
	`, seed.user)
	entrustment := seed.id(`
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, machine_id, account_key, state, change, created_at, expires_at, closed_at, answered_by)
		VALUES ($1, $2, $3, 'alice-key-000190', 'done', 'entrust_key', $4, $5, $4, $1)
		RETURNING id
	`, seed.user, account, seed.machine, now, now.Add(time.Hour))

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000190: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000190_ui_hot_read_indexes.sql")
	if err != nil {
		t.Fatalf("read 000190: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	for _, name := range []string{
		"ix_messages_thread_document_event",
		"ix_wakeups_thread_active_next_fire",
		"ix_credential_entrustments_account_entrust_key",
	} {
		if got := seed.id(`SELECT count(*) FROM pg_indexes WHERE indexname = $1`, name); got != 1 {
			t.Errorf("index %s count = %d, want 1", name, got)
		}
	}
	if got := seed.id(`SELECT count(*) FROM messages WHERE id = $1 AND thread_id = $2 AND event = 'document'`, docMsg, thread); got != 1 {
		t.Errorf("document message count = %d, want 1", got)
	}
	if got := seed.id(`SELECT count(*) FROM wakeups WHERE id = $1 AND thread_id = $2 AND state = 'active' AND next_fire_at IS NOT NULL`, wakeup, thread); got != 1 {
		t.Errorf("active wakeup count = %d, want 1", got)
	}
	if got := seed.id(`SELECT count(*) FROM credential_entrustments WHERE id = $1 AND tool_account_id = $2 AND change = 'entrust_key'`, entrustment, account); got != 1 {
		t.Errorf("entrustment count = %d, want 1", got)
	}
}
