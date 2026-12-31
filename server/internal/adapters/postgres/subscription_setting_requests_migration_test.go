package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestSubscriptionSettingRequestsMigration000153(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000153_")); err != nil {
		t.Fatalf("migrate pre-000153: %v", err)
	}
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	seed := seedTermination(t, ctx, pool, now)
	machineID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'entrusting', 'machine', FALSE, FALSE, $2) RETURNING id
	`, seed.userID, now)
	account := func(label, key string) int64 {
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
			VALUES ($1, 'anthropic', $2, 'api', $3) RETURNING id
		`, seed.userID, label, key)
	}
	const keyRequest = `
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, machine_id, account_key, expires_at)
		VALUES ($1, $2, $3, 'anthropic:api:0011', $4) RETURNING id
	`
	before := pgSeedOne(t, ctx, pool, keyRequest, seed.userID, account("Before", "anthropic:api:0011"), machineID, now.Add(time.Hour))

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000153: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000153_subscription_setting_requests.sql")
	if err != nil {
		t.Fatalf("read 000153: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000153: %v", err)
	}
	var change string
	if err := pool.QueryRow(ctx, `SELECT change FROM credential_entrustments WHERE id = $1`, before).Scan(&change); err != nil || change != "entrust_key" {
		t.Fatalf("earlier request reads %q, %v", change, err)
	}
	pgSeedOne(t, ctx, pool, keyRequest, seed.userID, account("Previous release", "anthropic:api:0022"), machineID, now.Add(time.Hour))

	setting := account("Setting", "anthropic:api:0033")
	const settingRequest = `
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, change, value_before, value_asked, expires_at)
		VALUES ($1, $2, 'mode', $3, 'manual', $4)
	`
	if _, err := pool.Exec(ctx, settingRequest, seed.userID, setting, nil, now.Add(time.Hour)); err == nil {
		t.Fatal("a setting request without the value it replaces must be refused")
	}
	if _, err := pool.Exec(ctx, settingRequest, seed.userID, setting, "auto", now.Add(time.Hour)); err != nil {
		t.Fatalf("a setting request needs no machine: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, expires_at) VALUES ($1, $2, $3)
	`, seed.userID, account("No machine", "anthropic:api:0044"), now.Add(time.Hour)); err == nil {
		t.Fatal("a key request without its machine must be refused")
	}
}
