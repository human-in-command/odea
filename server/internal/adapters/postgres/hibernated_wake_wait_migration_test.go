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

func TestHibernatedWakeWaitMigration000185(t *testing.T) {
	pool := testpg.NewDatabaseBeforeMigration(t, "000185_")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	seed := newLineageSeed(t, ctx, pool)
	sessID := seed.session(seed.claude, "", nil)
	before := seed.id(`INSERT INTO handoffs (
		session_id, agent_id, state, requester_kind, requester_handle,
		owner_user_id, handoff_note, trigger_kind, deposited_at
	) VALUES ($1, $2, 'hibernated', 'operator', 'owner', $3, 'note', 'hibernate', now()) RETURNING id`,
		sessID, seed.claude, seed.user)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000185: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000185_hibernated_wake_wait.sql")
	if err != nil {
		t.Fatalf("read 000185: %v", err)
	}
	pgExec(t, ctx, pool, string(body))

	if kept := seed.id(`SELECT count(*) FROM handoffs WHERE id = $1 AND wake_wait_cause IS NULL AND wake_waiting_since IS NULL AND wake_thread_id IS NULL`, before); kept != 1 {
		t.Error("existing hibernated handoff must keep null wake wait columns")
	}
	if _, err := pool.Exec(ctx, `UPDATE handoffs SET wake_wait_cause = 'invalid' WHERE id = $1`, before); err == nil {
		t.Error("invalid wake_wait_cause must be rejected by check constraint")
	}
}
