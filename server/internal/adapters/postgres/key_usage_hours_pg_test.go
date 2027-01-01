package postgres_test

import (
	"context"
	"math"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestKeySpendingSurvivesTheActivityPurge(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	owner := ovwSeedUser(t, pool, "alice")
	keyID := seedAccount(t, ctx, pool, owner, "anthropic", domain.AccountTypeAPI, "anthropic:api:0011")
	keySession := ovwSeedSession(t, pool, owner, "kkk11")
	otherSession := ovwSeedSession(t, pool, owner, "ooo22")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET tool_account_id = $1 WHERE id = $2`, keyID, keySession); err != nil {
		t.Fatalf("bind key: %v", err)
	}
	firstDay := time.Date(2027, 3, 1, 10, 15, 0, 0, time.UTC)
	for _, row := range []struct {
		session, prompt int64
		after           time.Duration
	}{
		{keySession, 1_000, 0},
		{keySession, 3_000, 25 * time.Minute},
		{keySession, 900_000, 26 * time.Minute},
		{otherSession, 1_000, 0},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO activity_minutes (session_id, minute, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, prompt_tokens, requests)
			VALUES ($1, $2, $3, 500, 200, NULL, $3, 1)
		`, row.session, firstDay.Add(row.after), row.prompt); err != nil {
			t.Fatalf("seed minute: %v", err)
		}
	}
	account := domain.ToolAccount{
		ID: keyID, Type: domain.AccountTypeAPI, BillingTier: domain.BillingTierPaid,
		UnusedCredit: "lost", CreditPerMonthUSD: 100, CreditRenewsOn: "2027-03-01",
	}
	sessions := postgres.NewSessionRepo(pool)
	spentOn := func(now time.Time) float64 {
		t.Helper()
		start, _, _ := domain.CreditPeriod(account.CreditRenewsOn, now, time.UTC)
		read, used, err := sessions.ListOwnerKeyUsage(ctx, owner, []int64{keyID}, start, now)
		if err != nil || !used[keyID] {
			t.Fatalf("read on %s: used=%v err=%v", now, used, err)
		}
		window, estimated := domain.KeyCreditWindow(account, read, now, time.UTC)
		if !estimated || *window.Used <= 0 {
			t.Fatalf("no estimate on %s: %+v", now, window)
		}
		return *window.Used
	}
	before := spentOn(firstDay.Add(time.Hour))

	purge := func(cutoff time.Time) int64 {
		t.Helper()
		counts, err := postgres.NewWorkerRepo(pool).PurgeOldRecords(ctx, cutoff, cutoff, cutoff, 1000,
			domain.KeyUsageRetention{Since: cutoff.AddDate(0, 0, -25), PromptThresholds: []int64{200_000}})
		if err != nil {
			t.Fatalf("purge at %s: %v", cutoff, err)
		}
		return counts.ActivityMinutes
	}
	if gone := purge(firstDay.Add(time.Minute)); gone != 2 {
		t.Fatalf("first purge removed %d minutes, want 2", gone)
	}
	if gone := purge(firstDay.AddDate(0, 0, 7)); gone != 2 {
		t.Fatalf("second purge removed %d minutes, want 2", gone)
	}

	var rows, kept int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*), SUM(input_tokens) FROM key_usage_hours`).Scan(&rows, &kept); err != nil {
		t.Fatalf("read hours: %v", err)
	}
	if rows != 2 || kept != 904_000 {
		t.Fatalf("kept %d rows holding %d input tokens, want 2 and 904000", rows, kept)
	}
	if after := spentOn(firstDay.AddDate(0, 0, 19)); math.Abs(after-before) > 1e-9 {
		t.Fatalf("spent %v on the 20th day, %v on the first", after, before)
	}
	purge(firstDay.AddDate(0, 0, 60))
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM key_usage_hours`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d rows past their period, err=%v", rows, err)
	}
}
