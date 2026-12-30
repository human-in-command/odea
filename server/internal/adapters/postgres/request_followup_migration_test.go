package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestRequestFollowupMigration000131(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000131_")); err != nil {
		t.Fatalf("migrate pre-000131: %v", err)
	}
	postedAt := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	fixture := seedRequestFollowup(t, ctx, pool, postedAt)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000131: %v", err)
	}

	var holderAt, requesterAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT holder_reminded_at, requester_reminded_at FROM request_statuses WHERE id = $1
	`, fixture.StatusID).Scan(&holderAt, &requesterAt); err != nil {
		t.Fatalf("read reminder columns of a pre-release row: %v", err)
	}
	if holderAt != nil || requesterAt != nil {
		t.Fatalf("pre-existing row got reminder stamps: holder=%v requester=%v", holderAt, requesterAt)
	}

	stampHolder := postedAt.Add(2 * time.Hour)
	stampRequester := postedAt.Add(3 * time.Hour)
	if _, err := pool.Exec(ctx, `
		UPDATE request_statuses SET holder_reminded_at = $2, requester_reminded_at = $3 WHERE id = $1
	`, fixture.StatusID, stampHolder, stampRequester); err != nil {
		t.Fatalf("write reminder columns: %v", err)
	}

	body, err := fs.ReadFile(migrations.FS, "000131_request_followup_reminders.sql")
	if err != nil {
		t.Fatalf("read 000131: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000131: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}

	var gotHolder, gotRequester time.Time
	if err := pool.QueryRow(ctx, `
		SELECT holder_reminded_at, requester_reminded_at FROM request_statuses WHERE id = $1
	`, fixture.StatusID).Scan(&gotHolder, &gotRequester); err != nil {
		t.Fatalf("read back reminder columns: %v", err)
	}
	if !gotHolder.Equal(stampHolder) || !gotRequester.Equal(stampRequester) {
		t.Fatalf("stamps after re-run = %v / %v, want %v / %v", gotHolder, gotRequester, stampHolder, stampRequester)
	}

	var appliedAt time.Time
	if err := pool.QueryRow(ctx, `
		SELECT applied_at FROM schema_migrations WHERE version = '000131_request_followup_reminders.sql'
	`).Scan(&appliedAt); err != nil || appliedAt.IsZero() {
		t.Fatalf("release moment not recorded: %v, %v", appliedAt, err)
	}
}
