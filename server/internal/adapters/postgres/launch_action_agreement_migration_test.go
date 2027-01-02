package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestLaunchActionAgreementMigration000176(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000176_")); err != nil {
		t.Fatalf("migrate pre-000176: %v", err)
	}
	seed := newLineageSeed(t, ctx, pool)
	before := seed.id(`INSERT INTO actions (type, target_session_id, requester_kind, requester_handle, depth, state, requested_at)
		VALUES ($1, $2, 'agent', 'alice', 1, 'requested', now()) RETURNING id`,
		string(domain.ActionTypeSessionSpawn), seed.session(seed.claude, "", nil))

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000176: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000176_launch_action_agreement.sql")
	if err != nil {
		t.Fatalf("read 000176: %v", err)
	}
	pgExec(t, ctx, pool, string(body))
	if kept := seed.id(`SELECT count(*) FROM actions WHERE id = $1 AND agreement_id IS NULL`, before); kept != 1 {
		t.Error("the migration changed an action")
	}
}
