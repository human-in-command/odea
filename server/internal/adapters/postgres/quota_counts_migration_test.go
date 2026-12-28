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

func TestQuotaCountsMigration000108(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000108_")); err != nil {
		t.Fatalf("migrate pre-000108: %v", err)
	}
	var userID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	orch := postgres.NewOrchestrationRepo(pool)
	account, err := orch.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID: userID, Provider: "opencode", Label: "Zen",
		Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, Key: "opencode:zen",
	})
	if err != nil {
		t.Fatalf("seed account: %v", err)
	}
	accountID := account.ID
	if _, err := pool.Exec(ctx, `INSERT INTO quotas (tool_account_id, scope, window_name, utilization, measured_at, source, reliability) VALUES ($1, 'zen', 'day', 10, now(), 'connector', 'observed')`, accountID); err != nil {
		t.Fatalf("seed quota: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000108: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000108_quota_counts.sql")
	if err != nil {
		t.Fatalf("read 000108: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000108: %v", err)
	}
	ui := postgres.NewUIRepo(pool)
	before, err := ui.ListUIQuotaWindows(ctx, userID)
	if err != nil || len(before) != 1 || before[0].Used != nil || before[0].Limit != nil {
		t.Fatalf("an older measure must have no counts: %+v %v", before, err)
	}

	used, limit, share := 100.0, 1000.0, 10.0
	saved, err := orch.UpsertQuota(ctx, userID, domain.QuotaWindow{
		ToolAccountID: accountID, Scope: "zen", WindowName: "day", Utilization: &share,
		MeasuredAt: time.Now().UTC(), Source: "connector", Reliability: "observed",
		Used: &used, Limit: &limit,
	})
	if err != nil || saved.Used == nil || *saved.Used != used || saved.Limit == nil || *saved.Limit != limit {
		t.Fatalf("upsert counts: %+v %v", saved, err)
	}
	after, err := ui.ListUIQuotaWindows(ctx, userID)
	if err != nil || len(after) != 1 || after[0].Used == nil || *after[0].Used != used || after[0].Limit == nil || *after[0].Limit != limit {
		t.Fatalf("counts read back: %+v %v", after, err)
	}
	listed, err := orch.ListQuotasByOwner(ctx, userID)
	if err != nil || len(listed) != 1 || listed[0].Used == nil || *listed[0].Used != used || listed[0].Limit == nil {
		t.Fatalf("counts listed: %+v %v", listed, err)
	}
	data, err := orch.LoadOwnerToolAccountData(ctx, userID)
	if err != nil || len(data.Quotas) != 1 || data.Quotas[0].Used == nil || *data.Quotas[0].Used != used || data.Quotas[0].Limit == nil {
		t.Fatalf("counts loaded with the accounts: %+v %v", data.Quotas, err)
	}
}
