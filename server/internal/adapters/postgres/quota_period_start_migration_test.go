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

func TestQuotaPeriodStartMigration000142(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000142_")); err != nil {
		t.Fatalf("migrate before 000142: %v", err)
	}
	var owner, account int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('period-start-owner', 'Alice', 'period-start@example.test') RETURNING id
	`).Scan(&owner); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'openrouter', 'Credits', 'api', 'period-start-key') RETURNING id
	`, owner).Scan(&account); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO quotas (tool_account_id, scope, window_name, utilization, measured_at, source, reliability)
		VALUES ($1, '', 'week', 40, now(), 'connector', 'observed')
	`, account); err != nil {
		t.Fatalf("seed quota: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000142: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000142_dated_credit_allowance_bounds.sql")
	if err != nil {
		t.Fatalf("read 000142: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("run 000142 again: %v", err)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	starts := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	share := 25.0
	if _, err := repo.UpsertQuota(ctx, owner, domain.QuotaWindow{
		ToolAccountID: account, WindowName: "credit", Utilization: &share, StartsAt: &starts, MeasuredAt: starts,
	}); err != nil {
		t.Fatalf("upsert quota: %v", err)
	}
	windows, err := repo.ListQuotasByOwner(ctx, owner)
	if err != nil || len(windows) != 2 {
		t.Fatalf("list quotas: %v %+v", err, windows)
	}
	for _, win := range windows {
		kept := win.WindowName == "week" && win.StartsAt == nil
		written := win.WindowName == "credit" && win.StartsAt != nil && win.StartsAt.Equal(starts)
		if !kept && !written {
			t.Errorf("%s starts %v", win.WindowName, win.StartsAt)
		}
	}
}
