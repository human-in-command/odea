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

// TestPromptTokensCumulativeMigration000072 upgrades a populated database to
// add nullable tokens_prompt on session_metrics and prompt_tokens on
// activity_minutes, verifies legacy rows stay NULL, tests exact minute
// accumulation, working-seconds-only merges, mixed-minute NULL fallback,
// GetSessionTokenBaseline, LoadUsageWindowBundle, and migration idempotence.
func TestPromptTokensCumulativeMigration000072(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000072_")); err != nil {
		t.Fatalf("migrate pre-000072: %v", err)
	}

	var userID, machID, agentID, accID, sessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('prompt-sum-owner', 'Prompt Sum Owner', 'prompt-sum@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, 'box-prompt-sum', 'machine')
		RETURNING id
	`, userID).Scan(&machID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'worker-prompt-sum', 'claude-code', 'example/repo')
		RETURNING id
	`, machID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, billing_tier)
		VALUES ($1, 'anthropic', 'Claude', 'subscription', 'k-1347-sum', 'paid')
		RETURNING id
	`, userID).Scan(&accID); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, tool_account_id, model)
		VALUES ($1, 'p1347', 'claude-code', 'push', $2, 'claude-haiku-5-5')
		RETURNING id
	`, agentID, accID).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	mLegacy := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `
		INSERT INTO session_metrics (
			session_id, tokens_input, tokens_output, tokens_cache_read, tokens_cache_write,
			tokens_prompt_per_call, tokens_request_count, tokens_at
		)
		VALUES ($1, 1000, 200, 5000, 300, 3250, 2, $2)
	`, sessID, mLegacy); err != nil {
		t.Fatalf("seed pre-000072 session_metrics: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity_minutes (
			session_id, minute, working_seconds,
			input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
			prompt_tokens_per_call, requests
		)
		VALUES ($1, $2, 30, 1000, 200, 5000, 300, 3250, 2)
	`, sessID, mLegacy); err != nil {
		t.Fatalf("seed pre-000072 activity_minutes: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000072: %v", err)
	}

	var smPrompt, amPrompt *int64
	if err := pool.QueryRow(ctx, `
		SELECT tokens_prompt FROM session_metrics WHERE session_id = $1
	`, sessID).Scan(&smPrompt); err != nil {
		t.Fatalf("read legacy session_metrics: %v", err)
	}
	if smPrompt != nil {
		t.Fatalf("legacy session_metrics.tokens_prompt = %v, want NULL", *smPrompt)
	}
	if err := pool.QueryRow(ctx, `
		SELECT prompt_tokens FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mLegacy).Scan(&amPrompt); err != nil {
		t.Fatalf("read legacy activity_minutes: %v", err)
	}
	if amPrompt != nil {
		t.Fatalf("legacy activity_minutes.prompt_tokens = %v, want NULL", *amPrompt)
	}

	orchRepo := postgres.NewOrchestrationRepo(pool)

	// 1. Exact minute: working-seconds-only row followed by two exact pushes sums prompt_tokens cleanly.
	mExact := mLegacy.Add(time.Minute)
	pA, meanA, reqA := int64(80_000), int64(80_000), 1
	pB, meanB, reqB := int64(120_001), int64(120_001), 1
	if err := orchRepo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:      sessID,
		Minute:         mExact,
		WorkingSeconds: 15,
	}); err != nil {
		t.Fatalf("UpsertActivityMinute working only: %v", err)
	}
	if err := orchRepo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:           sessID,
		Minute:              mExact,
		InputTokens:         1000,
		PromptTokens:        &pA,
		PromptTokensPerCall: &meanA,
		Requests:            &reqA,
	}); err != nil {
		t.Fatalf("UpsertActivityMinute exact A: %v", err)
	}
	if err := orchRepo.UpsertActivityMinutesBatch(ctx, []domain.ActivityMinuteRecord{{
		SessionID:           sessID,
		Minute:              mExact,
		InputTokens:         1000,
		PromptTokens:        &pB,
		PromptTokensPerCall: &meanB,
		Requests:            &reqB,
	}}); err != nil {
		t.Fatalf("UpsertActivityMinutesBatch exact B: %v", err)
	}

	var gotExact *int64
	if err := pool.QueryRow(ctx, `
		SELECT prompt_tokens FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mExact).Scan(&gotExact); err != nil {
		t.Fatalf("read exact activity_minutes: %v", err)
	}
	if gotExact == nil || *gotExact != 200_001 {
		t.Fatalf("merged exact prompt_tokens = %v, want 200001", gotExact)
	}

	// 2. Mixed minute (legacy push with requests > 0 and NULL prompt_tokens merged with exact push)
	// drops prompt_tokens to NULL so readers fall back to request-weighted prompt_tokens_per_call.
	if err := orchRepo.UpsertActivityMinutesBatch(ctx, []domain.ActivityMinuteRecord{{
		SessionID:           sessID,
		Minute:              mLegacy,
		InputTokens:         500,
		PromptTokens:        &pA,
		PromptTokensPerCall: &meanA,
		Requests:            &reqA,
	}}); err != nil {
		t.Fatalf("UpsertActivityMinutesBatch mixed minute: %v", err)
	}
	var gotMixed *int64
	if err := pool.QueryRow(ctx, `
		SELECT prompt_tokens FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mLegacy).Scan(&gotMixed); err != nil {
		t.Fatalf("read mixed activity_minutes: %v", err)
	}
	if gotMixed != nil {
		t.Fatalf("mixed minute prompt_tokens = %v, want NULL", *gotMixed)
	}

	totalPrompt := int64(200_001)
	if err := orchRepo.UpsertSessionMetricsBatch(ctx, []domain.SessionMetricRecord{{
		SessionID:    sessID,
		TokensPrompt: &totalPrompt,
	}}); err != nil {
		t.Fatalf("UpsertSessionMetricsBatch: %v", err)
	}
	base, err := orchRepo.GetSessionTokenBaseline(ctx, sessID)
	if err != nil || base == nil || base.PromptTokens == nil || *base.PromptTokens != 200_001 {
		t.Fatalf("GetSessionTokenBaseline = %+v, err=%v", base, err)
	}

	sessRepo := postgres.NewSessionRepo(pool)
	bundle, err := sessRepo.LoadUsageWindowBundle(ctx, userID, mLegacy.Add(-time.Hour), mExact.Add(time.Hour), 60, 120, false)
	if err != nil {
		t.Fatalf("LoadUsageWindowBundle: %v", err)
	}
	var foundExact bool
	for _, cm := range bundle.CostMinutes[sessID] {
		if cm.Minute.Equal(mExact) {
			foundExact = true
			if cm.PromptTokens == nil || *cm.PromptTokens != 200_001 || cm.Requests != 2 {
				t.Fatalf("CostMinutes exact row = %+v, want PromptTokens=200001 Requests=2", cm)
			}
		}
	}
	if !foundExact {
		t.Fatalf("missing exact minute in CostMinutes: %+v", bundle.CostMinutes[sessID])
	}

	// Re-run 000072 directly to verify idempotence preserves stored values.
	body, err := fs.ReadFile(migrations.FS, "000072_prompt_tokens_cumulative.sql")
	if err != nil {
		t.Fatalf("read 000072: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000072: %v", err)
	}
}
