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

func TestUsageOutlivesItsMinutes(t *testing.T) {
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
	planSession := ovwSeedSession(t, pool, owner, "ppp33")
	planID := seedAccount(t, ctx, pool, owner, "anthropic", domain.AccountTypeSubscription, "anthropic:plan:0033")
	if _, err := pool.Exec(ctx, `UPDATE sessions SET tool_account_id = $1 WHERE id = $2`, planID, planSession); err != nil {
		t.Fatalf("bind subscription: %v", err)
	}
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
		{planSession, 1_000, 0},
	} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO activity_minutes (session_id, minute, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, prompt_tokens, requests)
			VALUES ($1, $2, $3, 500, 200, NULL, $3, 1)
		`, row.session, firstDay.Add(row.after), row.prompt); err != nil {
			t.Fatalf("seed minute: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO activity_minutes (session_id, minute, working_seconds, reasoning) VALUES ($1, $2, 40, 'high')
	`, otherSession, firstDay.Add(2*time.Hour)); err != nil {
		t.Fatalf("seed a minute of work alone: %v", err)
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
		counts, err := postgres.NewWorkerRepo(pool).PurgeOldRecords(ctx, cutoff, cutoff, cutoff, 1000, []int64{200_000})
		if err != nil {
			t.Fatalf("purge at %s: %v", cutoff, err)
		}
		return counts.ActivityMinutes
	}
	if gone := purge(firstDay.Add(time.Minute)); gone != 3 {
		t.Fatalf("first purge removed %d minutes, want 3", gone)
	}
	if gone := purge(firstDay.AddDate(0, 0, 7)); gone != 3 {
		t.Fatalf("second purge removed %d minutes, want 3", gone)
	}

	var rows, kept int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*), SUM(input_tokens) FROM usage_hours WHERE session_id = $1`, keySession).Scan(&rows, &kept); err != nil {
		t.Fatalf("read hours: %v", err)
	}
	if rows != 2 || kept != 904_000 {
		t.Fatalf("kept %d rows holding %d input tokens, want 2 and 904000", rows, kept)
	}
	for name, session := range map[string]int64{"a subscription": planSession, "no account": otherSession} {
		if err := pool.QueryRow(ctx, `SELECT SUM(input_tokens) FROM usage_hours WHERE session_id = $1`, session).Scan(&kept); err != nil || kept != 1_000 {
			t.Fatalf("session on %s kept %d input tokens, err=%v", name, kept, err)
		}
	}
	var worked int64
	if err := pool.QueryRow(ctx, `SELECT SUM(working_seconds) FROM usage_hours WHERE session_id = $1 AND reasoning = 'high'`, otherSession).Scan(&worked); err != nil || worked != 40 {
		t.Fatalf("kept %d seconds of work at high effort, err=%v", worked, err)
	}
	if after := spentOn(firstDay.AddDate(0, 0, 19)); math.Abs(after-before) > 1e-9 {
		t.Fatalf("spent %v on the 20th day, %v on the first", after, before)
	}
	purge(firstDay.AddDate(1, 0, 0))
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM usage_hours WHERE session_id = $1`, keySession).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("a year later %d rows are left, err=%v", rows, err)
	}
}
