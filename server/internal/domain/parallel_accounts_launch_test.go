package domain

import (
	"testing"
	"time"
)

// An installation that already binds two accounts launches the same account
// whether or not its connector sent the parallel-accounts fact: the declared
// fact (yes) and the missing one, which counts as yes for such an installation,
// give the same answer as before the fact existed.
func TestMultiAccountInstallationLaunchesTheSameWithoutTheFact(t *testing.T) {
	now := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	first, second := int64(10), int64(11)
	accounts := []ToolAccount{
		{ID: first, Provider: "openrouter", Label: "OpenRouter A", Type: AccountTypeSubscription, BillingTier: BillingTierFree},
		{ID: second, Provider: "openrouter", Label: "OpenRouter B", Type: AccountTypeSubscription, BillingTier: BillingTierFree},
	}
	installation := func(caps string) Installation {
		return Installation{
			ID:            5,
			Tool:          "opencode",
			ToolAccountID: &first,
			Capabilities:  []byte(caps),
			Accounts: []InstallationAccount{
				{InstallationID: 5, ToolAccountID: first, Models: []byte(`["openrouter/openrouter/free"]`)},
				{InstallationID: 5, ToolAccountID: second, Models: []byte(`["openrouter/openrouter/free"]`)},
			},
		}
	}
	for _, model := range []string{OpenRouterFreeRouter, ""} {
		declared := ResolveLaunchAccount(LaunchAccountInput{
			Installation: installation(`{"parallel_accounts":true}`), ModelID: model, Accounts: accounts, Now: now,
		})
		missing := ResolveLaunchAccount(LaunchAccountInput{
			Installation: installation(`{}`), ModelID: model, Accounts: accounts, Now: now,
		})
		if declared.AccountID == nil {
			t.Fatalf("model %q: declared-yes launch resolved to no account (%+v)", model, declared)
		}
		if missing.AccountID == nil || *missing.AccountID != *declared.AccountID || missing.Provider != declared.Provider {
			t.Fatalf("model %q: launch without the fact = (%v, %q), want the declared-yes answer (%d, %q)",
				model, missing.AccountID, missing.Provider, *declared.AccountID, declared.Provider)
		}
	}
}
