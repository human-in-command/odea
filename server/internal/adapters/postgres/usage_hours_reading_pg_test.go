package postgres_test

import (
	"context"
	"io/fs"
	"math"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestUsageScreenCountsTheSameOnceMinutesAreHours(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000166_")); err != nil {
		t.Fatalf("migrate pre-000166: %v", err)
	}
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000166: %v", err)
	}
	body, err := fs.ReadFile(migrations.FS, "000166_usage_hours_by_time.sql")
	if err != nil {
		t.Fatalf("read 000166: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000166: %v", err)
	}
	owner := ovwSeedUser(t, pool, "alice")
	sessionID := ovwSeedSession(t, pool, owner, "kkk11")
	first := time.Date(2027, 1, 10, 10, 15, 0, 0, time.UTC)
	for offset, prompt := range map[time.Duration]int64{0: 1_000, 25 * time.Minute: 3_000, 26 * time.Minute: 900_000} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO activity_minutes (session_id, minute, input_tokens, output_tokens, cache_read_tokens, prompt_tokens, requests, reasoning)
			VALUES ($1, $2, $3, 500, 200, $3, 1, 'low')
		`, sessionID, first.Add(offset), prompt); err != nil {
			t.Fatalf("seed minute: %v", err)
		}
	}
	now := first.AddDate(0, 0, 40)
	since := now.AddDate(0, 0, -90)
	sessions := postgres.NewSessionRepo(pool)
	type totals struct {
		input, requests int64
		cost            float64
		level           string
		cacheRows       int
	}
	read := func() totals {
		t.Helper()
		bundle, err := sessions.LoadUsageWindowBundle(ctx, owner, since, now, 86400, 89, true)
		if err != nil || len(bundle.Sessions) != 1 {
			t.Fatalf("load: %d sessions, err=%v", len(bundle.Sessions), err)
		}
		cost := domain.ComputeSessionCostUSD(domain.SessionCostInput{
			Tool: "claude-code", Provider: "anthropic", Model: "claude-opus-4-6", BillingTier: apiv3.BillingTierPaid,
			HasUsage: true, Input: 1, Minutes: bundle.CostMinutes[sessionID],
		})
		if cost == nil {
			t.Fatal("no cost")
		}
		out := totals{input: bundle.Sessions[0].InTok, requests: bundle.Sessions[0].Requests, cost: *cost, cacheRows: len(bundle.CacheMinutes[sessionID])}
		for _, sample := range bundle.Samples[sessionID] {
			out.level = sample.Reasoning
		}
		return out
	}
	before := read()
	counts, err := postgres.NewWorkerRepo(pool).PurgeOldRecords(ctx, now.AddDate(0, 0, -7), now, now, 1000, []int64{200_000})
	if err != nil || counts.ActivityMinutes != 3 {
		t.Fatalf("purge %+v err=%v", counts, err)
	}
	after := read()
	if after.input != before.input || after.requests != before.requests || math.Abs(after.cost-before.cost) > 1e-9 || after.level != "low" {
		t.Fatalf("in hours %+v, in minutes %+v", after, before)
	}
	if before.cacheRows != 3 || after.cacheRows != 0 {
		t.Fatalf("cache reloads read %d rows then %d, want 3 then 0", before.cacheRows, after.cacheRows)
	}
	oldest, err := sessions.GetOldestActivityMinute(ctx)
	if err != nil || oldest == nil || !oldest.Equal(first.Truncate(time.Hour)) {
		t.Fatalf("oldest measure %v, err=%v", oldest, err)
	}
}
