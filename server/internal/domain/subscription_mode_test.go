package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestSubscriptionModeAndItsWrites(t *testing.T) {
	now := time.Date(2026, 12, 14, 5, 0, 0, 0, time.UTC)
	later, used := now.Add(time.Hour), 40.0
	free := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierFree, RemainderUnreadable: true}
	optedOut, optedIn := free, free
	optedIn.AutoPick = true
	paid := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: BillingTierPaid, AutoPick: true}
	suspendedManual := paid
	suspendedManual.Suspended, suspendedManual.ManualOnly = true, true
	unread := paid
	unread.RemainderUnreadable, unread.AutoPick = true, false
	apiKey := ToolAccount{ID: 1, Provider: "google", Type: AccountTypeAPI, BillingTier: BillingTierFree, ManualOnly: true, RemainderUnreadable: true}
	unmeasuredKey := apiKey
	unmeasuredKey.ManualOnly = false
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
		{"unread free opts in", optedOut, nil, "manual", "auto", []ToolAccountChoiceWrite{set(ChoiceAutoPick)}},
		{"unread free marked manual", optedIn, nil, "auto", "manual", []ToolAccountChoiceWrite{set(ChoiceManualOnly)}},
		{"unread free opted out marked manual", optedOut, nil, "manual", "manual", []ToolAccountChoiceWrite{set(ChoiceManualOnly)}},
		{"unread paid opts in", unread, nil, "manual", "auto", []ToolAccountChoiceWrite{set(ChoiceAutoPick)}},
		{"reading measures it", optedOut, []QuotaWindow{{ToolAccountID: 1, Utilization: &used, ResetsAt: &later}}, "auto", "auto", nil},
		{"api key follows its manual mark", apiKey, nil, "manual", "auto", []ToolAccountChoiceWrite{lift(ChoiceManualOnly), set(ChoiceAutoPick)}},
		{"unmeasured api account", unmeasuredKey, nil, "manual", "auto", []ToolAccountChoiceWrite{set(ChoiceAutoPick)}},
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
