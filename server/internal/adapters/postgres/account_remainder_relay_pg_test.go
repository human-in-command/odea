package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

func TestRelayLoadsAnUnreadablePaidKeyAndItsPausePG17(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	userID := pgSeedOne(t, ctx, pool, `
		INSERT INTO users (login, display_name, email)
		VALUES ('relay-owner', 'Alice', 'alice@example.test') RETURNING id
	`)
	orch := postgres.NewOrchestrationRepo(pool)
	created, err := orch.UpsertToolAccount(ctx, domain.ToolAccount{
		OwnerUserID: userID, Provider: "anthropic", Label: "Alice key",
		Type: domain.AccountTypeAPI, Key: "anthropic:api:fp-1",
	})
	if err != nil {
		t.Fatalf("create the key: %v", err)
	}
	if !created.RemainderUnreadable {
		t.Fatal("a key nobody reads must come back unreadable from its creation")
	}

	now := time.Now().UTC()
	model := domain.AvailableModel{ID: "claude-sonnet-5-6", Tool: "pi", Account: "anthropic", ToolAccountID: created.ID, Rank: domain.ExpertRank}
	model.LevelsServed = domain.LevelsServedOf(domain.ExpertRank, domain.ExpertRank)
	model.LevelsServed.MarkComputed()
	relay := func() ([]domain.ToolAccount, bool) {
		t.Helper()
		accounts, err := postgres.NewWorkerRepo(pool).ListOwnerToolAccounts(ctx, userID)
		if err != nil || len(accounts) != 1 {
			t.Fatalf("relay accounts: %v (%d)", err, len(accounts))
		}
		arb := domain.NewDefaultArbiter()
		arb.AccountTiers = domain.BillingTiersOf(accounts)
		arb.Unreadable = domain.UnreadableRemainders(accounts)
		arb.QuotaPaused = domain.QuotaPausedProviders(accounts, now)
		return accounts, arb.ChooseCreditSwitchTarget([]domain.AvailableModel{model}, nil, nil, nil, domain.ExpertRank, domain.UnavailableCauseExhausted, now) != nil
	}
	if _, taken := relay(); !taken {
		t.Fatal("the unreadable paid key was not taken as a relay target")
	}

	paused := domain.WriteAccountBackoff(created.Capabilities, "", &domain.AccountBackoff{N: 1, Until: now.Add(time.Hour), Reason: "usage limit"})
	if _, err := pool.Exec(ctx, `UPDATE tool_accounts SET capabilities = $1 WHERE id = $2`, string(paused), created.ID); err != nil {
		t.Fatalf("pause the key: %v", err)
	}
	accounts, taken := relay()
	if taken {
		t.Fatal("the paused key was taken as a relay target")
	}
	if len(domain.BackoffQuotaWindows(accounts, now)) == 0 {
		t.Fatal("the pause shows no window: nothing would wake the sessions it holds")
	}

	used := 12.0
	if _, err := orch.UpsertQuota(ctx, userID, domain.QuotaWindow{
		ToolAccountID: created.ID, WindowName: "week", Utilization: &used, MeasuredAt: now, Source: "connector",
	}); err != nil {
		t.Fatalf("report a reading: %v", err)
	}
	accounts, _ = relay()
	if accounts[0].RemainderUnreadable || len(domain.BackoffQuotaWindows(accounts, now)) != 0 {
		t.Fatalf("after a reading the key follows the room left, got %+v", accounts[0])
	}
}
