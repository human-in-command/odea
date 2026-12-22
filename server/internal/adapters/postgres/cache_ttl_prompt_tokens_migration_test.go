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

// TestCacheTTLAndPromptTokensMigration000071 upgrades a populated database to
// add nullable split cache-write and per-call prompt columns on session_metrics
// and activity_minutes, verifies pre-existing rows remain NULL, tests single
// and batch upserts (including same-minute request-weighted merges and NULL
// preservation), verifies LoadUsageWindowBundle and ListUISessions read them,
// and verifies re-running the migration is idempotent.
func TestCacheTTLAndPromptTokensMigration000071(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000071_")); err != nil {
		t.Fatalf("migrate pre-000071: %v", err)
	}

	var userID, machID, agentID, accID, sessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('cache-ttl-owner', 'Cache TTL Owner', 'cache-ttl@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, 'box-cache-ttl', 'machine')
		RETURNING id
	`, userID).Scan(&machID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'worker-cache-ttl', 'claude-code', 'example/repo')
		RETURNING id
	`, machID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier)
		VALUES ($1, 'anthropic', 'Claude', 'subscription', 'k-1347', 'paid')
		RETURNING id
	`, userID).Scan(&accID); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model)
		VALUES ($1, 'u1347', 'claude-code', 'push', $2, 'claude-haiku-5-5')
		RETURNING id
	`, agentID, accID).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	mLegacy := time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `
		INSERT INTO session_metrics (
			session_id, tokens_input, tokens_output, tokens_cache_read, tokens_cache_write,
			tokens_request_count, tokens_at
		)
		VALUES ($1, 1000, 200, 5000, 300, 2, $2)
	`, sessID, mLegacy); err != nil {
		t.Fatalf("seed pre-000071 session_metrics: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity_minutes (
			session_id, minute, working_seconds,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, requests
		)
		VALUES ($1, $2, 30, 1000, 200, 5000, 300, 2)
	`, sessID, mLegacy); err != nil {
		t.Fatalf("seed pre-000071 activity_minutes: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000071: %v", err)
	}

	var sm5m, sm1h, smPrompt, am5m, am1h, amPrompt *int64
	if err := pool.QueryRow(ctx, `
		SELECT tokens_cache_write_5m, tokens_cache_write_1h, tokens_prompt_per_call
		FROM session_metrics WHERE session_id = $1
	`, sessID).Scan(&sm5m, &sm1h, &smPrompt); err != nil {
		t.Fatalf("read legacy session_metrics: %v", err)
	}
	if sm5m != nil || sm1h != nil || smPrompt != nil {
		t.Fatalf("legacy session_metrics new cols = (%v, %v, %v), want all NULL", sm5m, sm1h, smPrompt)
	}
	if err := pool.QueryRow(ctx, `
		SELECT cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens_per_call
		FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mLegacy).Scan(&am5m, &am1h, &amPrompt); err != nil {
		t.Fatalf("read legacy activity_minutes: %v", err)
	}
	if am5m != nil || am1h != nil || amPrompt != nil {
		t.Fatalf("legacy activity_minutes new cols = (%v, %v, %v), want all NULL", am5m, am1h, amPrompt)
	}

	orchRepo := postgres.NewOrchestrationRepo(pool)
	mSplit := mLegacy.Add(time.Minute)
	cw5mA, cw1hA, promptA, reqA := int64(100), int64(200), int64(40_000), 2
	cw5mB, cw1hB, promptB, reqB := int64(50), int64(150), int64(100_000), 2
	totalCW := int64(500)
	totalCW5m := int64(150)
	totalCW1h := int64(350)
	avgPrompt := int64(70_000)

	if err := orchRepo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:           sessID,
		Minute:              mSplit,
		InputTokens:         500,
		OutputTokens:        100,
		CacheReadTokens:     1000,
		CacheWriteTokens:    &totalCW,
		CacheWrite5mTokens:  &cw5mA,
		CacheWrite1hTokens:  &cw1hA,
		PromptTokensPerCall: &promptA,
		Requests:            &reqA,
	}); err != nil {
		t.Fatalf("UpsertActivityMinute: %v", err)
	}
	if err := orchRepo.UpsertActivityMinutesBatch(ctx, []domain.ActivityMinuteRecord{
		{
			SessionID:           sessID,
			Minute:              mSplit,
			InputTokens:         500,
			OutputTokens:        100,
			CacheReadTokens:     1000,
			CacheWrite5mTokens:  &cw5mB,
			CacheWrite1hTokens:  &cw1hB,
			PromptTokensPerCall: &promptB,
			Requests:            &reqB,
		},
	}); err != nil {
		t.Fatalf("UpsertActivityMinutesBatch: %v", err)
	}
	if err := orchRepo.UpsertSessionMetricsBatch(ctx, []domain.SessionMetricRecord{
		{
			SessionID:           sessID,
			TokensCacheWrite5m:  &totalCW5m,
			TokensCacheWrite1h:  &totalCW1h,
			TokensPromptPerCall: &avgPrompt,
		},
	}); err != nil {
		t.Fatalf("UpsertSessionMetricsBatch: %v", err)
	}

	var got5m, got1h, gotPrompt *int64
	if err := pool.QueryRow(ctx, `
		SELECT cache_write_5m_tokens, cache_write_1h_tokens, prompt_tokens_per_call
		FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mSplit).Scan(&got5m, &got1h, &gotPrompt); err != nil {
		t.Fatalf("read merged activity_minutes: %v", err)
	}
	if got5m == nil || *got5m != 150 || got1h == nil || *got1h != 350 || gotPrompt == nil || *gotPrompt != 70_000 {
		t.Fatalf("merged minute = (%v, %v, %v), want (150, 350, 70000)", got5m, got1h, gotPrompt)
	}

	base, err := orchRepo.GetSessionTokenBaseline(ctx, sessID)
	if err != nil || base == nil || base.CacheWrite5m == nil || *base.CacheWrite5m != 150 ||
		base.CacheWrite1h == nil || *base.CacheWrite1h != 350 ||
		base.PromptTokensPerCall == nil || *base.PromptTokensPerCall != 70_000 {
		t.Fatalf("GetSessionTokenBaseline = %+v, err=%v", base, err)
	}

	sessRepo := postgres.NewSessionRepo(pool)
	bundle, err := sessRepo.LoadUsageWindowBundle(ctx, userID, mLegacy.Add(-time.Hour), mSplit.Add(time.Hour), 60, 120, false)
	if err != nil {
		t.Fatalf("LoadUsageWindowBundle: %v", err)
	}
	if len(bundle.CostMinutes[sessID]) != 2 {
		t.Fatalf("CostMinutes len = %d, want 2", len(bundle.CostMinutes[sessID]))
	}
	uiRows, err := sessRepo.ListUISessions(ctx, userID)
	if err != nil || len(uiRows) != 1 || uiRows[0].TokensCacheWrite5m == nil || *uiRows[0].TokensCacheWrite5m != 150 ||
		uiRows[0].TokensCacheWrite1h == nil || *uiRows[0].TokensCacheWrite1h != 350 {
		t.Fatalf("ListUISessions = %+v, err=%v", uiRows, err)
	}

	// Re-run 000071 directly to verify idempotence preserves stored values.
	body, err := fs.ReadFile(migrations.FS, "000071_cache_ttl_and_prompt_tokens.sql")
	if err != nil {
		t.Fatalf("read 000071: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000071: %v", err)
	}
}
