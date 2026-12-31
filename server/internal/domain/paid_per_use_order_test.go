package domain

import (
	"testing"
	"time"
)

func TestPaidPerUseComesOnlyAfterAFullSubscription(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	accounts := []ToolAccount{
		{ID: 1, Provider: "anthropic", Type: AccountTypeSubscription, BillingTier: BillingTierPaid},
		{ID: 2, Provider: "openai", Type: AccountTypeAPI, BillingTier: BillingTierPaid},
	}
	models := []AvailableModel{
		{ID: "claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", ToolAccountID: 1, Tool: "claude-code"},
		{ID: "gpt-6.1-codex", Rank: StandardRank, Account: "openai", ToolAccountID: 2, Tool: "codex"},
	}
	for _, step := range []struct {
		filling float64
		want    int64
	}{{89, 1}, {91, 1}, {97, 1}, {100, 2}} {
		used := step.filling
		window := QuotaWindow{ToolAccountID: 1, WindowName: "week", Utilization: &used, MeasuredAt: now}
		readings := map[string]QuotaAccount{models[0].DecisionKey(): filled(step.filling)}
		arbiter := NewDefaultArbiter()
		arbiter.AccountTiers, arbiter.PaidPerUse = BillingTiersOf(accounts), PaidPerUseOf(accounts)
		arbiter.Unreadable = map[string]bool{models[1].DecisionKey(): true}
		launched := arbiter.Choose(models, readings, StandardRank, nil)
		if launched == nil || launched.Model.ToolAccountID != step.want {
			t.Errorf("launch at %v%%: %+v, want account %d", step.filling, launched, step.want)
		}
		windows := map[string][]QuotaWindow{models[0].DecisionKey(): {window}}
		relief := arbiter.ChooseCreditSwitchTarget(models, readings, windows, nil, StandardRank, UnavailableCauseExhausted, now)
		if relief == nil || relief.Model.ToolAccountID != step.want {
			t.Errorf("replacement at %v%%: %+v, want account %d", step.filling, relief, step.want)
		}
	}
}

func TestOnlyPaidPerUsePlacesMove(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, kind := range []struct {
		name    string
		account ToolAccount
		moves   bool
	}{
		{"local", ToolAccount{Type: AccountTypeLocal}, false},
		{"free subscription", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierFree}, false},
		{"free key", ToolAccount{Type: AccountTypeAPI, BillingTier: BillingTierFree}, false},
		{"paid subscription", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierPaid}, false},
		{"paid key", ToolAccount{Type: AccountTypeAPI, BillingTier: BillingTierPaid}, true},
	} {
		kind.account.ID, kind.account.Provider = 3, "openai"
		arbiter := Arbiter{PaidPerUse: PaidPerUseOf([]ToolAccount{kind.account})}
		for _, reading := range []QuotaAccount{{Now: now}, filled(10), filled(91)} {
			key := SubscriptionKey(3, "openai")
			plain := Arbiter{}.PlaceOf(key, nil, map[string]QuotaAccount{key: reading})
			placed := arbiter.PlaceOf(key, nil, map[string]QuotaAccount{key: reading})
			if moved := placed.tier != plain.tier; moved != kind.moves {
				t.Errorf("%s: tier %d, without the rule %d", kind.name, placed.tier, plain.tier)
			}
			if kind.moves && placed.Compare(LaunchPlace{tier: tierNearlyFull}) <= 0 {
				t.Errorf("%s comes before a nearly full subscription", kind.name)
			}
		}
		if placed := arbiter.PlaceOf(SubscriptionKey(3, "openai"), nil, map[string]QuotaAccount{SubscriptionKey(3, "openai"): filled(100)}); placed.tier != tierFull {
			t.Errorf("%s full: tier %d", kind.name, placed.tier)
		}
	}
}
