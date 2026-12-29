package orchestration

import (
	"context"
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestLaunchPromptCacheTTLSubscriptionDefaultOverrideAndRefusal(t *testing.T) {
	acctA := int64(50)
	acctB := int64(51)
	acctCodex := int64(52)
	accounts := []domain.ToolAccount{
		{ID: acctA, OwnerUserID: 1, Provider: "anthropic", Type: domain.AccountTypeSubscription, PromptCacheTTL: domain.CacheWriteTTL5m},
		{ID: acctB, OwnerUserID: 1, Provider: "anthropic", Type: domain.AccountTypeSubscription},
		{ID: acctCodex, OwnerUserID: 1, Provider: "openai", Type: domain.AccountTypeSubscription},
	}
	installations := []domain.Installation{
		{
			ID: 1, MachineID: 10, Tool: "claude-code", ToolAccountID: &acctA,
			Capabilities: []byte(`{"models":["claude-sonnet-5-5"]}`),
			Accounts: []domain.InstallationAccount{
				{InstallationID: 1, ToolAccountID: acctA, IsDefault: true, Models: []byte(`["claude-sonnet-5-5"]`)},
				{InstallationID: 1, ToolAccountID: acctB, Models: []byte(`["claude-sonnet-5-5"]`)},
			},
		},
		{
			ID: 2, MachineID: 10, Tool: "codex", ToolAccountID: &acctCodex,
			Capabilities: []byte(`{"models":["gpt-6"]}`),
			Accounts: []domain.InstallationAccount{
				{InstallationID: 2, ToolAccountID: acctCodex, IsDefault: true, Models: []byte(`["gpt-6"]`)},
			},
		},
	}
	svc, orchRepo, _ := newSpawnCatalogTestEnv(installations, nil, nil)
	orchRepo.toolAccounts = accounts
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	ctx := context.Background()

	parseParams := func(raw []byte) apiv3.SpawnParameters {
		t.Helper()
		var p apiv3.SpawnParameters
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("unmarshal spawn params: %v", err)
		}
		return p
	}

	res, err := svc.LaunchSession(ctx, actor, LaunchSessionInput{
		Machine: "workstation", Tool: "claude-code", ToolAccountID: &acctA, Role: "Worker",
	})
	if err != nil {
		t.Fatalf("launch sub A default: %v", err)
	}
	if got := parseParams(res.Action.Parameters).PromptCacheTTL; got != "5m" {
		t.Fatalf("sub A default prompt_cache_ttl = %q, want 5m", got)
	}
	if got := parseParams(res.Action.Parameters).PromptCacheOrigin; got != apiv3.PromptCacheOriginSubscription {
		t.Fatalf("prompt_cache_origin = %q, want %q", got, apiv3.PromptCacheOriginSubscription)
	}

	res, err = svc.LaunchSession(ctx, actor, LaunchSessionInput{
		Machine: "workstation", Tool: "claude-code", ToolAccountID: &acctA, PromptCacheTTL: "1h", Role: "Worker",
	})
	if err != nil {
		t.Fatalf("launch sub A override 1h: %v", err)
	}
	if got := parseParams(res.Action.Parameters).PromptCacheTTL; got != "1h" {
		t.Fatalf("sub A override prompt_cache_ttl = %q, want 1h", got)
	}
	if got := parseParams(res.Action.Parameters).PromptCacheOrigin; got != apiv3.PromptCacheOriginSession {
		t.Fatalf("prompt_cache_origin = %q, want %q", got, apiv3.PromptCacheOriginSession)
	}

	orchRepo.installations[0].ToolAccountID = &acctB
	orchRepo.installations[0].Accounts = []domain.InstallationAccount{
		{InstallationID: 1, ToolAccountID: acctB, IsDefault: true, Models: []byte(`["claude-sonnet-5-5"]`)},
	}
	res, err = svc.LaunchSession(ctx, actor, LaunchSessionInput{
		Machine: "workstation", Tool: "claude-code", Role: "Worker",
	})
	if err != nil {
		t.Fatalf("launch sub B unset: %v", err)
	}
	if got := parseParams(res.Action.Parameters).PromptCacheTTL; got != "" {
		t.Fatalf("sub B unset prompt_cache_ttl = %q, want empty", got)
	}

	_, err = svc.LaunchSession(ctx, actor, LaunchSessionInput{
		Machine: "workstation", Tool: "codex", PromptCacheTTL: "1h", Role: "Worker",
	})
	assertRefusal(t, err, 422, apiv3.CodeInvalidField)
}
