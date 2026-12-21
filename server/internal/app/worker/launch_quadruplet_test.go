package worker

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestCreditFailoverResolvesSameProviderAccountWithMostMargin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	repo, eph := failoverScenario(now)
	primaryID, or1ID, or2ID := int64(10), int64(11), int64(12)
	repo.creditSess[1][0].Adapter = "opencode"
	repo.creditSess[1][0].AgentType = "opencode"
	repo.creditSess[1][0].ToolAccountID = &primaryID
	repo.creditSess[1][0].Model = "opencode/muse-ember-1.1-free"
	repo.creditSess[1][0].CWD = "/srv/repo"
	repo.choices = map[int64][]domain.InventoryChoice{5: nonZDRRepoChoices(5, "/srv/repo")}
	repo.accounts[1] = []domain.ToolAccount{
		{ID: primaryID, OwnerUserID: 1, Provider: "opencode", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierPaid, Key: "oc1"},
		{ID: or1ID, OwnerUserID: 1, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, Key: "or1", AutoPick: true},
		{ID: or2ID, OwnerUserID: 1, Provider: "openrouter", Type: domain.AccountTypeSubscription, BillingTier: domain.BillingTierFree, Key: "or2", AutoPick: true},
	}
	full, busy, room := 100.0, 75.0, 10.0
	repo.quotas[1] = []domain.QuotaWindow{
		{ToolAccountID: primaryID, WindowName: "5h", Utilization: &full, MeasuredAt: now},
		{ToolAccountID: or1ID, WindowName: "5h", Utilization: &busy, MeasuredAt: now},
		{ToolAccountID: or2ID, WindowName: "5h", Utilization: &room, MeasuredAt: now},
	}
	repo.installations[1] = []domain.Installation{{
		ID:            11,
		MachineID:     5,
		Tool:          "opencode",
		ToolAccountID: &primaryID,
		Capabilities:  json.RawMessage(`{"state":"confirmed","repositories":[{"name":"repo","path":"/srv/repo"}],"models":["opencode/muse-ember-1.1-free","` + domain.OpenRouterFreeRouter + `"]}`),
		Accounts: []domain.InstallationAccount{
			{InstallationID: 11, ToolAccountID: primaryID, Models: []byte(`["opencode/muse-ember-1.1-free"]`)},
			{InstallationID: 11, ToolAccountID: or1ID, Models: []byte(`["` + domain.OpenRouterFreeRouter + `"]`)},
			{InstallationID: 11, ToolAccountID: or2ID, Models: []byte(`["` + domain.OpenRouterFreeRouter + `"]`)},
		},
	}}

	svc := newTestService(failoverStubTx{}, repo.stores(), nil, eph, &failoverStubClock{now: now}, logger, DefaultConfig())
	if _, err := svc.RunCreditFailoverTick(ctx); err != nil {
		t.Fatalf("RunCreditFailoverTick: %v", err)
	}
	if len(repo.actions) != 1 {
		t.Fatalf("actions = %d, want 1", len(repo.actions))
	}
	if repo.actions[0].TargetToolAccountID == nil || *repo.actions[0].TargetToolAccountID != or2ID {
		t.Fatalf("failover TargetToolAccountID = %v, want %d (more margin than %d)", repo.actions[0].TargetToolAccountID, or2ID, or1ID)
	}
}
