package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestKeyFactsDecideItsPlace(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	others := []struct {
		name    string
		account ToolAccount
		filling float64
	}{
		{"local server", ToolAccount{Type: AccountTypeLocal, BillingTier: BillingTierLocal}, -1},
		{"free subscription", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierFree}, 10},
		{"paid at 50%", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierPaid}, 50},
		{"paid at 91%", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierPaid}, 91},
		{"paid full", ToolAccount{Type: AccountTypeSubscription, BillingTier: BillingTierPaid}, 100},
	}
	const keyID, otherID = 2, 1
	for _, other := range others {
		for _, unused := range append(apiv3.AllUnusedCredits(), "") {
			for _, atZero := range append(apiv3.AllAtZeros(), "") {
				other.account.ID, other.account.Provider = otherID, "anthropic"
				key := ToolAccount{ID: keyID, Provider: "openai", Type: AccountTypeAPI, BillingTier: BillingTierPaid, UnusedCredit: unused, AtZero: atZero}
				accounts := []ToolAccount{other.account, key}
				full := other.filling >= 100
				want := int64(otherID)
				switch {
				case atZero == apiv3.AtZeroBills:
				case full:
					want = keyID
				case unused == apiv3.UnusedCreditLost && other.account.BillingTier == BillingTierPaid:
					want = keyID
				}
				models := []AvailableModel{
					{ID: "claude-sonnet-5-5", Rank: StandardRank, Account: "anthropic", ToolAccountID: otherID, Tool: "claude-code"},
					{ID: "gpt-6.1-codex", Rank: StandardRank, Account: "openai", ToolAccountID: keyID, Tool: "codex"},
				}
				readings := map[string]QuotaAccount{}
				windows := map[string][]QuotaWindow{}
				if other.filling >= 0 {
					used := other.filling
					readings[models[0].DecisionKey()] = filled(used)
					windows[models[0].DecisionKey()] = []QuotaWindow{{ToolAccountID: otherID, WindowName: "week", Utilization: &used, MeasuredAt: now}}
				}
				arbiter := NewDefaultArbiter()
				arbiter.AccountTiers = BillingTiersOf(accounts)
				arbiter.ReadKeyFacts(accounts)
				arbiter.Unreadable = map[string]bool{models[1].DecisionKey(): true}
				for name, decision := range map[string]*ArbitrationChoice{
					"launch":              arbiter.Choose(models, readings, StandardRank, nil),
					"launch, tool named":  arbiter.ToolNamed().Choose(models, readings, StandardRank, nil),
					"replacement session": arbiter.ChooseCreditSwitchTarget(models, readings, windows, nil, StandardRank, UnavailableCauseExhausted, now),
				} {
					got := int64(0)
					if decision != nil {
						got = decision.Model.ToolAccountID
					}
					expected := want
					if name == "replacement session" && full && want == otherID {
						expected = 0
					}
					if got != expected {
						t.Errorf("%s, %s, unused=%q at_zero=%q: account %d, want %d", name, other.name, unused, atZero, got, expected)
					}
				}
			}
		}
	}
}

func TestKeyFactsOfAnotherSubscriptionHaveNoEffect(t *testing.T) {
	for _, accType := range []string{AccountTypeSubscription, AccountTypeLocal} {
		acc := ToolAccount{ID: 1, Provider: "anthropic", Type: accType, BillingTier: BillingTierPaid, ManualOnly: false,
			UnusedCredit: apiv3.UnusedCreditLost, AtZero: apiv3.AtZeroBills}
		if BillsAtZero(acc) || LosesUnusedCredit(acc) || !IsAutoPickableAccount(acc) {
			t.Errorf("a %s account follows the facts of a key left by a merge", accType)
		}
	}
}

func TestKeyFactsAmongTheAccountsOfOneModel(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	key := ToolAccount{ID: 2, Provider: "openai", Type: AccountTypeAPI, BillingTier: BillingTierPaid, UnusedCredit: apiv3.UnusedCreditLost}
	for _, step := range []struct {
		name  string
		other BillingTier
		want  int64
	}{{"free subscription", BillingTierFree, 1}, {"paid subscription", BillingTierPaid, 2}} {
		other := ToolAccount{ID: 1, Provider: "openai", Type: AccountTypeSubscription, BillingTier: step.other}
		got := pickBestAccountCandidate([]accountCandidate{{acc: other}, {acc: key}}, "codex", "gpt-6.1-codex", nil, nil, now)
		if got.acc.ID != step.want {
			t.Errorf("against a %s: account %d, want %d", step.name, got.acc.ID, step.want)
		}
	}
	key.AtZero = apiv3.AtZeroBills
	if len(filterAutoPickableCandidates([]accountCandidate{{acc: key}})) != 0 {
		t.Error("a key billing at zero is picked automatically")
	}
}

func TestAKeyBillingAtZeroIsRefusedWithItsReasonAndItsWayOut(t *testing.T) {
	key := ToolAccount{ID: 7, Provider: "openai", Label: "Alice", Type: AccountTypeAPI, AtZero: apiv3.AtZeroBills}
	installation := Installation{Tool: "codex", Accounts: []InstallationAccount{{ToolAccountID: 7, Models: json.RawMessage(`["gpt-6.1-codex"]`)}}}
	resolved := ResolveLaunchAccount(LaunchAccountInput{Installation: installation, ModelID: "gpt-6.1-codex", Accounts: []ToolAccount{key}})
	automatic := EvaluateLaunchAccess(LaunchAccessRequest{Installation: installation, Account: key, Automatic: true})
	for name, ref := range map[string]*Refusal{"resolution": resolved.OutOfCatalog, "access": automatic} {
		if ref == nil || ref.Code != apiv3.CodeExplicitAccountRequired {
			t.Fatalf("%s: refusal = %+v", name, ref)
		}
		if !strings.Contains(ref.Why, "bills once at zero") || !strings.Contains(ref.WhatToDo, "--account 7") || strings.Contains(ref.WhatToDo, "Auto") {
			t.Errorf("%s: why %q, what to do %q", name, ref.Why, ref.WhatToDo)
		}
	}
}

func TestAKeyBillingAtZeroIsNoFreeToolToAccept(t *testing.T) {
	account := DelegatedToolAccount{Type: AccountTypeAPI, BillingTier: BillingTierFree, AtZero: apiv3.AtZeroBills}
	if got := EffectiveDelegatedAccountTier(account); got != BillingTierPaid {
		t.Errorf("tier %q, want paid", got)
	}
}
