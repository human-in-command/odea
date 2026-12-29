package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
)

func TestPromptCacheTTLMigration000128(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000128_")); err != nil {
		t.Fatalf("migrate pre-000128: %v", err)
	}
	var userID, machineID, agentID, sessionID, accountA, accountB int64
	seed := func(dest *int64, query string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, query, args...).Scan(dest); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}
	seed(&userID, `INSERT INTO users (login, display_name, email) VALUES ('owner', 'Owner', 'owner@example.test') RETURNING id`)
	seed(&machineID, `INSERT INTO machines (owner_user_id, name, kind) VALUES ($1, 'box', 'machine') RETURNING id`, userID)
	seed(&agentID, `INSERT INTO agents (machine_id, agent_type, name, repo) VALUES ($1, 'claude-code', 'author', 'demo') RETURNING id`, machineID)
	seed(&sessionID, `INSERT INTO sessions (agent_id, code, adapter, wake_mode) VALUES ($1, 'aaaaa', 'cli', 'poll') RETURNING id`, agentID)
	seed(&accountA, `INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'anthropic', 'Sub A', 'subscription', 'key-a') RETURNING id`, userID)
	seed(&accountB, `INSERT INTO tool_accounts (owner_user_id, provider, label, type, key) VALUES ($1, 'anthropic', 'Sub B', 'subscription', 'key-b') RETURNING id`, userID)

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000128: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000128_prompt_cache_ttl.sql")
	if err != nil {
		t.Fatalf("read 000128: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000128: %v", err)
	}

	var defaultUnset bool
	if err := pool.QueryRow(ctx, `SELECT (SELECT prompt_cache_ttl IS NULL FROM tool_accounts WHERE id = $1) AND (SELECT prompt_cache_ttl IS NULL FROM sessions WHERE id = $2)`, accountA, sessionID).Scan(&defaultUnset); err != nil || !defaultUnset {
		t.Fatalf("existing rows must keep NULL prompt_cache_ttl: %v, err %v", defaultUnset, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET prompt_cache_ttl = '5m' WHERE id = $1`, accountA); err != nil {
		t.Fatalf("set 5m on account A: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET prompt_cache_ttl = '1h' WHERE id = $1`, accountB); err != nil {
		t.Fatalf("set 1h on account B: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET prompt_cache_ttl = '5m' WHERE id = $1`, sessionID); err != nil {
		t.Fatalf("set 5m on session: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET prompt_cache_ttl = '2h' WHERE id = $1`, accountA); err == nil {
		t.Error("invalid tool_accounts.prompt_cache_ttl was accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE sessions SET prompt_cache_ttl = '2h' WHERE id = $1`, sessionID); err == nil {
		t.Error("invalid sessions.prompt_cache_ttl was accepted")
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("second migrate run: %v", err)
	}
}
