package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestCredentialEntrustmentsMigration000150(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000150_")); err != nil {
		t.Fatalf("migrate pre-000150: %v", err)
	}
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	seed := seedTermination(t, ctx, pool, now)
	machineID := pgSeedOne(t, ctx, pool, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, is_interface, created_at)
		VALUES ($1, 'entrusting', 'machine', FALSE, FALSE, $2) RETURNING id
	`, seed.userID, now)
	accountID := pgSeedOne(t, ctx, pool, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key)
		VALUES ($1, 'anthropic', 'Work', 'api', 'anthropic:api:0011') RETURNING id
	`, seed.userID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000150: %v", err)
	}
	const insert = `
		INSERT INTO credential_entrustments (owner_user_id, tool_account_id, machine_id, account_key, expires_at)
		VALUES ($1, $2, $3, 'anthropic:api:0011', $4) RETURNING id
	`
	requestID := pgSeedOne(t, ctx, pool, insert, seed.userID, accountID, machineID, now.Add(time.Hour))
	body, err := fs.ReadFile(migrations.FS, "000150_credential_entrustments.sql")
	if err != nil {
		t.Fatalf("read 000150: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000150: %v", err)
	}
	if _, err := pool.Exec(ctx, insert, seed.userID, accountID, machineID, now.Add(time.Hour)); err == nil {
		t.Fatal("a second open request for one subscription must be refused")
	}
	if _, err := pool.Exec(ctx, `UPDATE credential_entrustments SET state = 'done', closed_at = $2 WHERE id = $1`, requestID, now); err == nil {
		t.Fatal("a stored key without the person who said yes must be refused")
	}
}
