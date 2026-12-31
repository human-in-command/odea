package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestAuditLogDetailColumnsMigration000148(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000148_")); err != nil {
		t.Fatalf("migrate pre-000148: %v", err)
	}
	insert := func(details string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO audit_log (actor_kind, action, details) VALUES ('system', 'team.create', $1::jsonb)
		`, details); err != nil {
			t.Fatalf("seed %s: %v", details, err)
		}
	}
	insert(`{"login":"alice","name":"Ops","team_id":7,"organization_id":3}`)
	insert(`{"team_id":"7","organization_id":1.5}`)
	insert(`{"team_id":null,"organization_id":99999999999999999999}`)
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000148: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000148_audit_log_detail_columns.sql")
	if err != nil {
		t.Fatalf("read 000148: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000148: %v", err)
	}
	var typed, unread int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE details_login = 'alice' AND details_name = 'Ops'
		                          AND details_team_id = 7 AND details_organization_id = 3),
		       COUNT(*) FILTER (WHERE details_team_id IS NULL AND details_organization_id IS NULL)
		FROM audit_log WHERE action = 'team.create'
	`).Scan(&typed, &unread); err != nil {
		t.Fatalf("read columns: %v", err)
	}
	if typed != 1 || unread != 2 {
		t.Fatalf("typed rows = %d, unread rows = %d, want 1 and 2", typed, unread)
	}
}
