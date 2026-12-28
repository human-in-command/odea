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

func TestAccountPausesMigration000112(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000112_")); err != nil {
		t.Fatalf("migrate pre-000112: %v", err)
	}
	var userID, accountID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('owner-pause', 'Owner', 'owner-pause@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, capabilities)
		VALUES ($1, 'grok', 'grok', 'subscription', 'grok-free', $2) RETURNING id
	`, userID, []byte(`{
		"plan": "free",
		"backoff": {"n": 1, "until": "2026-12-18T11:00:00Z"},
		"trial": {"until": "2026-12-18T10:10:00.123456789Z"},
		"quota_backoffs": {
			"gemini": {"backoff": {"n": 3, "until": "2026-12-18T12:00:00Z", "reason": "usage limit", "stated": true, "at": "2026-12-18T09:00:00.000000999Z"},
			           "trial": {"until": "2026-12-18T12:10:00Z"}},
			"claude-gpt": {"backoff": {"n": 1, "until": "not a time"}, "trial": null}
		}
	}`)).Scan(&accountID); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	sql, err := fs.ReadFile(migrations.FS, "000112_account_pauses.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("second run: %v", err)
	}

	var rows int
	var plan string
	if err := pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM tool_account_pauses WHERE tool_account_id = id), capabilities->>'plan'
		FROM tool_accounts WHERE id = $1
	`, accountID).Scan(&rows, &plan); err != nil || rows != 2 || plan != "free" {
		t.Fatalf("rows = %d, plan = %q, err = %v; want the account and gemini rows", rows, plan, err)
	}
	account, err := postgres.NewOrchestrationRepo(pool).GetToolAccountByID(ctx, accountID)
	if err != nil {
		t.Fatalf("read account: %v", err)
	}
	assertBackfilledPauses(t, account.Capabilities)
}

func assertBackfilledPauses(t *testing.T, caps []byte) {
	t.Helper()
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	gemini := domain.ReadAccountBackoff(caps, "gemini")
	if gemini == nil || gemini.N != 3 || !gemini.Stated || gemini.Reason != "usage limit" ||
		!gemini.Until.Equal(now.Add(2*time.Hour)) || !gemini.At.Equal(now.Add(-time.Hour)) {
		t.Fatalf("gemini pause = %+v in %s", gemini, caps)
	}
	if until := domain.TrialUntil(caps, "gemini", now); until == nil || !until.Equal(now.Add(130*time.Minute)) {
		t.Fatalf("gemini trial = %v in %s", until, caps)
	}
	if until := domain.TrialUntil(caps, "", now); until == nil || !until.Equal(now.Add(10*time.Minute+123456*time.Microsecond)) {
		t.Fatalf("account trial = %v in %s", until, caps)
	}
	if domain.ReadAccountBackoff(caps, "") == nil || domain.ReadAccountBackoff(caps, "claude-gpt") != nil {
		t.Fatalf("account pause kept, unreadable quota pause dropped: %s", caps)
	}
}
