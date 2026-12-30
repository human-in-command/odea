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

func TestAPIAccountStartsManualAndKeepsTheOwnerChoice(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email)
		VALUES ('api-owner', 'API Owner', 'api-owner@example.test') RETURNING id
	`)
	orch := postgres.NewOrchestrationRepo(pool)
	declared := domain.ToolAccount{
		OwnerUserID: userID, Provider: "google", Label: "Google API",
		Type: domain.AccountTypeAPI, Key: "google:api:fp-1",
	}
	manualOnly := func() bool {
		t.Helper()
		accounts, err := orch.ListToolAccountsByOwner(ctx, userID)
		if err != nil || len(accounts) != 1 {
			t.Fatalf("list accounts: %v (%d)", err, len(accounts))
		}
		return accounts[0].ManualOnly
	}

	created, err := orch.UpsertToolAccount(ctx, declared)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !created.ManualOnly || !manualOnly() {
		t.Fatal("a new API account must start in Manual mode")
	}
	if err := postgres.NewUIRepo(pool).SetToolAccountChoice(ctx, created.ID, "manual_only", "excluded", time.Now().UTC(), "owner"); err != nil {
		t.Fatalf("switch to Auto: %v", err)
	}
	if _, err := orch.UpsertToolAccount(ctx, declared); err != nil {
		t.Fatalf("declare again: %v", err)
	}
	if manualOnly() {
		t.Fatal("a new declaration must keep the owner's Auto choice")
	}
}

func TestAPIAccountsManualMigration000137(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000137_")); err != nil {
		t.Fatalf("migrate pre-000137: %v", err)
	}
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email)
		VALUES ('api-upgrade', 'API Upgrade', 'api-upgrade@example.test') RETURNING id
	`)
	seed := func(kind, key string) int64 {
		return pgSeedOne(t, ctx, pool, `
			INSERT INTO tool_accounts (owner_user_id, provider, label, type, billing_tier, key)
			VALUES ($1, 'google', 'Google', $2, 'paid', $3) RETURNING id
		`, userID, kind, key)
	}
	unsaid := seed("api", "google:api:fp-1")
	chosen := seed("api", "google:api:fp-2")
	plan := seed("subscription", "google:plan")
	if _, err := pool.Exec(ctx, `
		INSERT INTO tool_account_choices (tool_account_id, kind, state, decided_by)
		VALUES ($1, 'manual_only', 'excluded', 'owner')
	`, chosen); err != nil {
		t.Fatalf("seed choice: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000137: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000137_api_accounts_manual_by_default.sql")
	if err != nil {
		t.Fatalf("read 000137: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000137: %v", err)
	}
	for accountID, want := range map[int64]string{unsaid: "confirmed", chosen: "excluded", plan: ""} {
		var state string
		if err := pool.QueryRow(ctx, `
			SELECT COALESCE(max(state), '') FROM tool_account_choices
			WHERE tool_account_id = $1 AND kind = 'manual_only'
		`, accountID).Scan(&state); err != nil {
			t.Fatalf("read choice: %v", err)
		}
		if state != want {
			t.Fatalf("account %d manual_only = %q, want %q", accountID, state, want)
		}
	}
}
