package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestSubscriptionModeAndItsWrites(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	free := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierFree, RemainderUnreadable: true}
	optedOut, optedIn := free, free
	optedIn.AutoPick = true
	paid := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	suspendedManual := paid
	suspendedManual.Suspended, suspendedManual.ManualOnly = true, true
	apiKey := ToolAccount{ID: 1, Provider: "google", Type: AccountTypeAPI, BillingTier: BillingTierFree, ManualOnly: true, RemainderUnreadable: true}
	set := func(kind string) ToolAccountChoiceWrite { return ToolAccountChoiceWrite{Kind: kind, Enabled: true} }
	lift := func(kind string) ToolAccountChoiceWrite { return ToolAccountChoiceWrite{Kind: kind} }

	cases := []struct {
		name    string
		account ToolAccount
		quotas  []QuotaWindow
		mode    apiv3.SubscriptionMode
		target  apiv3.SubscriptionMode
		writes  []ToolAccountChoiceWrite
	}{
		{"paid to manual", paid, nil, "auto", "manual", []ToolAccountChoiceWrite{set(ChoiceManualOnly)}},
		{"already there", paid, nil, "auto", "auto", nil},
		{"suspend", paid, nil, "auto", "suspended", []ToolAccountChoiceWrite{set(ChoiceSuspended)}},
		{"resume to auto", suspendedManual, nil, "suspended", "auto", []ToolAccountChoiceWrite{lift(ChoiceSuspended), lift(ChoiceManualOnly)}},
		{"resume to manual", suspendedManual, nil, "suspended", "manual", []ToolAccountChoiceWrite{lift(ChoiceSuspended)}},
		{"unmeasured free opts in", optedOut, nil, "manual", "auto", []ToolAccountChoiceWrite{set(ChoiceAutoPick)}},
		{"unmeasured free opts out", optedIn, nil, "auto", "manual", []ToolAccountChoiceWrite{lift(ChoiceAutoPick)}},
		{"open window measures it", optedOut, []QuotaWindow{{ToolAccountID: 1, ResetsAt: &later}}, "auto", "manual", []ToolAccountChoiceWrite{set(ChoiceManualOnly)}},
		{"elapsed window does not", optedOut, []QuotaWindow{{ToolAccountID: 1, ResetsAt: &earlier}}, "manual", "manual", nil},
		{"api key follows its manual mark", apiKey, nil, "manual", "auto", []ToolAccountChoiceWrite{lift(ChoiceManualOnly)}},
	}
	for _, tc := range cases {
		facts := SubscriptionModeFacts{Account: tc.account, Quotas: tc.quotas, Now: now}
		if got := facts.Mode(); got != tc.mode {
			t.Errorf("%s: mode = %s, want %s", tc.name, got, tc.mode)
		}
		if got := facts.ChoiceWrites(tc.target); !slices.Equal(got, tc.writes) {
			t.Errorf("%s: writes = %v, want %v", tc.name, got, tc.writes)
		}
	}
}
