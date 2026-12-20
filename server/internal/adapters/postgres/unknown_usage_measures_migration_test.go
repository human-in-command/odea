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

// TestUnknownUsageMeasuresMigration000067 upgrades a populated database so
// activity_minutes.cache_write_tokens and activity_minutes.requests store NULL
// when unreported rather than zero, preserves pre-existing rows unchanged,
// verifies single and batch upserts preserve NULL vs 0 across merges, and
// verifies re-running the migration is idempotent.
func TestUnknownUsageMeasuresMigration000067(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000067_")); err != nil {
		t.Fatalf("migrate pre-000067: %v", err)
	}

	var userID, machID, agentID, sessID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email)
		VALUES ('unknown-meas-owner', 'Unknown Measure Owner', 'unknown-meas@example.test')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind)
		VALUES ($1, 'box-unknown-meas', 'machine')
		RETURNING id
	`, userID).Scan(&machID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO agents (machine_id, name, agent_type, repo)
		VALUES ($1, 'worker-unknown-meas', 'gemini', 'example/repo')
		RETURNING id
	`, machID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, model)
		VALUES ($1, 'u1335', 'gemini', 'push', 'gemini-4-hydrogen-high')
		RETURNING id
	`, agentID).Scan(&sessID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	mLegacy := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity_minutes (
			session_id, minute, working_seconds,
			input_tokens, output_tokens, cache_read_tokens
		)
		VALUES ($1, $2, 30, 1000, 200, 5000)
	`, sessID, mLegacy); err != nil {
		t.Fatalf("seed pre-000067 activity_minutes: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000067: %v", err)
	}

	// Pre-existing row keeps its stored 0 (never guessed or rewritten).
	var legacyCW *int64
	var legacyReq *int
	if err := pool.QueryRow(ctx, `
		SELECT cache_write_tokens, requests FROM activity_minutes WHERE session_id = $1 AND minute = $2
	`, sessID, mLegacy).Scan(&legacyCW, &legacyReq); err != nil {
		t.Fatalf("read legacy activity_minutes row: %v", err)
	}
	if legacyCW == nil || *legacyCW != 0 || legacyReq == nil || *legacyReq != 0 {
		t.Fatalf("legacy row = (%v, %v), want (0, 0)", legacyCW, legacyReq)
	}

	repo := postgres.NewOrchestrationRepo(pool)
	mUnknown := mLegacy.Add(time.Minute)
	mZeroMeasured := mLegacy.Add(2 * time.Minute)
	mMergeWorkFirst := mLegacy.Add(3 * time.Minute)
	mMergeMeasFirst := mLegacy.Add(4 * time.Minute)

	zero64 := int64(0)
	two := 2

	// Unreported stays NULL; measured zero stays 0.
	if err := repo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:       sessID,
		Minute:          mUnknown,
		WorkingSeconds:  15,
		InputTokens:     500,
		OutputTokens:    100,
		CacheReadTokens: 2000,
	}); err != nil {
		t.Fatalf("UpsertActivityMinute unknown: %v", err)
	}
	if err := repo.UpsertActivityMinutesBatch(ctx, []domain.ActivityMinuteRecord{
		{
			SessionID:        sessID,
			Minute:           mZeroMeasured,
			InputTokens:      400,
			OutputTokens:     80,
			CacheWriteTokens: &zero64,
			Requests:         &two,
		},
		{
			SessionID:      sessID,
			Minute:         mMergeWorkFirst,
			WorkingSeconds: 15,
		},
		{
			SessionID:        sessID,
			Minute:           mMergeMeasFirst,
			InputTokens:      100,
			CacheWriteTokens: &zero64,
			Requests:         &two,
		},
	}); err != nil {
		t.Fatalf("UpsertActivityMinutesBatch initial: %v", err)
	}

	// Merge in opposite orders: NULL + measured -> measured, measured + NULL -> measured.
	if err := repo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:        sessID,
		Minute:           mMergeWorkFirst,
		InputTokens:      100,
		CacheWriteTokens: &zero64,
		Requests:         &two,
	}); err != nil {
		t.Fatalf("UpsertActivityMinute merge measured onto NULL: %v", err)
	}
	if err := repo.UpsertActivityMinutesBatch(ctx, []domain.ActivityMinuteRecord{
		{
			SessionID:      sessID,
			Minute:         mMergeMeasFirst,
			WorkingSeconds: 15,
		},
	}); err != nil {
		t.Fatalf("UpsertActivityMinutesBatch merge NULL onto measured: %v", err)
	}

	// Negative values remain rejected by CHECK constraints.
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity_minutes (session_id, minute, cache_write_tokens)
		VALUES ($1, $2, -1)
	`, sessID, mLegacy.Add(5*time.Minute)); err == nil {
		t.Fatal("expected CHECK violation for negative cache_write_tokens")
	}

	// Re-run 000067 directly to verify idempotence preserves both NULL and 0.
	body, err := fs.ReadFile(migrations.FS, "000067_unknown_usage_measures.sql")
	if err != nil {
		t.Fatalf("read 000067: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000067: %v", err)
	}

	checkRow := func(min time.Time, wantCW *int64, wantReq *int) {
		t.Helper()
		var cw *int64
		var req *int
		if err := pool.QueryRow(ctx, `
			SELECT cache_write_tokens, requests FROM activity_minutes WHERE session_id = $1 AND minute = $2
		`, sessID, min).Scan(&cw, &req); err != nil {
			t.Fatalf("read %v: %v", min, err)
		}
		if (cw == nil) != (wantCW == nil) || (cw != nil && *cw != *wantCW) {
			t.Fatalf("%v cache_write_tokens = %v, want %v", min, cw, wantCW)
		}
		if (req == nil) != (wantReq == nil) || (req != nil && *req != *wantReq) {
			t.Fatalf("%v requests = %v, want %v", min, req, wantReq)
		}
	}

	checkRow(mUnknown, nil, nil)
	checkRow(mZeroMeasured, &zero64, &two)
	checkRow(mMergeWorkFirst, &zero64, &two)
	checkRow(mMergeMeasFirst, &zero64, &two)

	// Verify read queries handle NULL cache_write_tokens and NULL requests without
	// crashing and report CacheWriteReported / RequestsReported accurately.
	var sessUnrepID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, model)
		VALUES ($1, 'u1336', 'gemini', 'push', 'gemini-4-hydrogen-high')
		RETURNING id
	`, agentID).Scan(&sessUnrepID); err != nil {
		t.Fatalf("seed unreported session: %v", err)
	}
	if err := repo.UpsertActivityMinute(ctx, domain.ActivityMinuteRecord{
		SessionID:       sessUnrepID,
		Minute:          mUnknown,
		WorkingSeconds:  20,
		InputTokens:     300,
		OutputTokens:    50,
		CacheReadTokens: 1200,
	}); err != nil {
		t.Fatalf("upsert unreported minute: %v", err)
	}
	tokAt := mUnknown.Add(10 * time.Second)
	inTotal := int64(300)
	if err := repo.UpsertSessionMetrics(ctx, domain.SessionMetricRecord{
		SessionID:   sessUnrepID,
		TokensInput: &inTotal,
		TokensAt:    &tokAt,
	}); err != nil {
		t.Fatalf("upsert unreported session_metrics: %v", err)
	}

	sessRepo := postgres.NewSessionRepo(pool)
	usageRows, err := sessRepo.ListUsageSessions(ctx, userID, mLegacy.Add(-time.Hour), mLegacy.Add(time.Hour))
	if err != nil {
		t.Fatalf("ListUsageSessions: %v", err)
	}
	var foundUnrep bool
	for _, r := range usageRows {
		if r.ID == sessUnrepID {
			foundUnrep = true
			if r.CacheWriteReported || r.RequestsReported {
				t.Fatalf("unreported session should have false measure flags, got cw=%v req=%v", r.CacheWriteReported, r.RequestsReported)
			}
		}
	}
	if !foundUnrep {
		t.Fatalf("expected unreported session %d in ListUsageSessions", sessUnrepID)
	}

	samples, err := sessRepo.ListUsageMinuteSamples(ctx, []int64{sessUnrepID, sessID}, mLegacy.Add(-time.Hour), mLegacy.Add(time.Hour), 60, 120)
	if err != nil {
		t.Fatalf("ListUsageMinuteSamples: %v", err)
	}
	if len(samples[sessUnrepID]) != 1 || samples[sessUnrepID][0].CacheWriteReported || samples[sessUnrepID][0].RequestsReported {
		t.Fatalf("unexpected unreported samples: %+v", samples[sessUnrepID])
	}

	hourSums, err := sessRepo.SumSessionActivityMinutesSince(ctx, []int64{sessUnrepID}, mLegacy.Add(-time.Hour))
	if err != nil {
		t.Fatalf("SumSessionActivityMinutesSince: %v", err)
	}
	if hs := hourSums[sessUnrepID]; hs.CacheWriteReported || hs.RequestsReported {
		t.Fatalf("unexpected unreported hour summary: %+v", hs)
	}

	histRows, err := sessRepo.ListActivityHistoryMinutes(ctx, mLegacy.Add(-time.Hour), mLegacy.Add(time.Hour), userID, "")
	if err != nil {
		t.Fatalf("ListActivityHistoryMinutes: %v", err)
	}
	if len(histRows) == 0 {
		t.Fatal("expected non-empty ListActivityHistoryMinutes")
	}

	if _, err := sessRepo.ListOwnerAccountUsageSummary(ctx, userID, mLegacy.Add(time.Hour)); err != nil {
		t.Fatalf("ListOwnerAccountUsageSummary: %v", err)
	}
}
