package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestAutoPickableFollowsTheManualMode(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{AccountTypeSubscription, AccountTypeLocal, " API "} {
		if !IsAutoPickableAccount(ToolAccount{Type: kind}) {
			t.Fatalf("%q account in Auto must be auto-pickable", kind)
		}
	}
	if IsAutoPickableAccount(ToolAccount{Type: AccountTypeAPI, ManualOnly: true}) {
		t.Fatal("an API account in Manual must not be auto-pickable")
	}
}

func TestCheckAPIAccountDeclaration_RejectsRawSecrets(t *testing.T) {
	t.Parallel()
	if ref := CheckAPIAccountDeclaration("google:api:fp-0123456789abcdef", "Google API #1"); ref != nil {
		t.Fatalf("unexpected refusal for valid fingerprint key: %+v", ref)
	}
	if ref := CheckAPIAccountDeclaration("google:api:fp-fedcba9876543210", "Google API #2"); ref != nil {
		t.Fatalf("unexpected refusal for second fingerprint key: %+v", ref)
	}
	badKeys := []string{
		"",
		"AIza" + "SyDummySecretValueForTesting123456",
		"sk-" + "proj-DummySecretValueForTesting1234",
		"sk_" + "live_DummySecretValueForTesting1234",
		"gsk_" + "DummySecretValueForTesting12345678",
		"xai-" + "DummySecretValueForTesting12345678",
		"Bearer " + "AIza" + "SyDummySecret",
		"google:api:" + "AIza" + "SyDummySecret",
	}
	for _, k := range badKeys {
		if ref := CheckAPIAccountDeclaration(k, "Label"); ref == nil || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("CheckAPIAccountDeclaration(%q) = %+v, want invalid_field refusal", k, ref)
		}
	}
	if ref := CheckAPIAccountDeclaration("google:api:fp-1", "AIza"+"SyDummySecret"); ref == nil || ref.Code != apiv3.CodeInvalidField {
		t.Fatalf("expected invalid_field refusal when label contains raw API key, got %+v", ref)
	}
}

func TestArbiterAutoPicksAPIAccountOnlyInAuto(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	apiAcc := ToolAccount{
		ID:           10,
		Provider:     "google",
		Label:        "Google API",
		Type:         AccountTypeAPI,
		BillingTier:  BillingTierFree,
		ManualOnly:   true,
		Capabilities: []byte(`{"present":{"odea/account.quota.read":{"via":"api"}}}`),
	}
	util := 10.0
	quotas := []QuotaWindow{{ToolAccountID: 10, Scope: "all", WindowName: "5h", Utilization: &util, MeasuredAt: now}}

	manual := ManualOnlyAccounts([]ToolAccount{apiAcc})
	if !manual[SubscriptionKey(10, "google")] || !manual["google"] {
		t.Fatalf("ManualOnlyAccounts(%v) did not exclude API account", manual)
	}
	unknown := UnknownFillings([]ToolAccount{apiAcc}, quotas, now)
	if unknown[SubscriptionKey(10, "google")] {
		t.Fatalf("UnknownFillings(%v) must leave an API account to its mode", unknown)
	}

	arb := NewDefaultArbiter()
	arb.ManualOnly = manual
	arb.Unknown = unknown
	arb.AccountTiers = BillingTiersOf([]ToolAccount{apiAcc})
	models := []AvailableModel{{
		ID:            "gemini-2.5-pro",
		Tool:          "pi",
		Account:       "google",
		ToolAccountID: 10,
		Rank:          StandardRank,
	}}
	if choice := arb.Choose(models, nil, StandardRank, nil); choice != nil {
		t.Fatalf("Arbiter.Choose picked API account automatically: %+v", choice)
	}
	if choice := arb.Fallback(models, nil, BasicRank, nil); choice != nil {
		t.Fatalf("Arbiter.Fallback picked API account automatically: %+v", choice)
	}

	subAcc := ToolAccount{ID: 20, Provider: "google", Label: "Google Plan", Type: AccountTypeSubscription, BillingTier: BillingTierPaid}
	both := []ToolAccount{apiAcc, subAcc}
	arb.ManualOnly = ManualOnlyAccounts(both)
	arb.Unknown = UnknownFillings(both, quotas, now)
	arb.AccountTiers = BillingTiersOf(both)
	modelsBoth := []AvailableModel{
		models[0],
		{ID: "gemini-2.5-pro", Tool: "pi", Account: "google", ToolAccountID: 20, Rank: StandardRank},
	}
	choice := arb.Choose(modelsBoth, nil, StandardRank, nil)
	if choice == nil || choice.Model.ToolAccountID != 20 {
		t.Fatalf("Arbiter.Choose = %+v, want subscription account 20", choice)
	}

	insts := []Installation{{ID: 1, Tool: "pi", Accounts: []InstallationAccount{{InstallationID: 1, ToolAccountID: 10, Provider: "google"}}}}
	if idx := FirstPickable(insts, []ToolAccount{apiAcc}, manual); idx != -1 {
		t.Fatalf("FirstPickable = %d, want -1 when only a Manual API account exists", idx)
	}

	apiAcc.ManualOnly = false
	arb.ManualOnly = ManualOnlyAccounts([]ToolAccount{apiAcc})
	arb.Unknown = UnknownFillings([]ToolAccount{apiAcc}, nil, now)
	arb.AccountTiers = BillingTiersOf([]ToolAccount{apiAcc})
	if choice := arb.Choose(models, nil, StandardRank, nil); choice == nil || choice.Model.ToolAccountID != 10 {
		t.Fatalf("Arbiter.Choose = %+v, want the API account in Auto", choice)
	}
}

func TestResolveLaunchAccount_ExplicitAPIOnly(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	apiAcc := ToolAccount{ID: 10, Provider: "google", Label: "API Key", Type: AccountTypeAPI, Key: "google:api:fp-1", ManualOnly: true}
	subAcc := ToolAccount{ID: 20, Provider: "google", Label: "Plan", Type: AccountTypeSubscription, Key: "google:plan"}
	instOnlyAPI := Installation{
		ID:          1,
		MachineName: "nomade",
		Tool:        "pi",
		Accounts: []InstallationAccount{
			{InstallationID: 1, ToolAccountID: 10, Provider: "google", Models: json.RawMessage(`["gemini-2.5-pro"]`)},
		},
	}

	res := ResolveLaunchAccount(LaunchAccountInput{
		Installation: instOnlyAPI,
		ModelID:      "gemini-2.5-pro",
		Accounts:     []ToolAccount{apiAcc},
		Now:          now,
	})
	if res.AccountID != nil || res.OutOfCatalog == nil || res.OutOfCatalog.Code != apiv3.CodeExplicitAccountRequired {
		t.Fatalf("expected explicit_account_required without PreferredAccountID, got %+v", res)
	}

	autoAcc := apiAcc
	autoAcc.ManualOnly = false
	res = ResolveLaunchAccount(LaunchAccountInput{
		Installation: instOnlyAPI,
		ModelID:      "gemini-2.5-pro",
		Accounts:     []ToolAccount{autoAcc},
		Now:          now,
	})
	if res.AccountID == nil || *res.AccountID != 10 {
		t.Fatalf("expected the API account in Auto, got %+v", res)
	}

	prefAPI := int64(10)
	res = ResolveLaunchAccount(LaunchAccountInput{
		Installation:       instOnlyAPI,
		ModelID:            "gemini-2.5-pro",
		PreferredAccountID: &prefAPI,
		Accounts:           []ToolAccount{apiAcc},
		Now:                now,
	})
	if res.AccountID == nil || *res.AccountID != 10 || res.Provider != "google" {
		t.Fatalf("expected account 10, got %+v", res)
	}

	prefOther := int64(999)
	res = ResolveLaunchAccount(LaunchAccountInput{
		Installation:       instOnlyAPI,
		ModelID:            "gemini-2.5-pro",
		PreferredAccountID: &prefOther,
		Accounts:           []ToolAccount{apiAcc, subAcc},
		Now:                now,
	})
	if res.AccountID != nil {
		t.Fatalf("expected nil AccountID on unbound PreferredAccountID, got %+v", res)
	}
}

func TestCheckExplicitAccountLaunch_Refusals(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

	susp := ToolAccount{ID: 1, Provider: "google", Type: AccountTypeAPI, Suspended: true}
	if ref := CheckExplicitAccountLaunch(susp, "nomade", "pi", "gemini-2.5-pro", nil, now); ref == nil || ref.Code != CodeAccountSuspended {
		t.Fatalf("expected account_suspended, got %+v", ref)
	}

	authFail := ToolAccount{
		ID: 2, Provider: "google", Label: "API", Type: AccountTypeAPI,
		Capabilities: []byte(`{"machines":{"nomade":{"key":"google:api:fp-1","state":"confirmed","error":"missing key","error_code":"auth_failed"}}}`),
	}
	if ref := CheckExplicitAccountLaunch(authFail, "nomade", "pi", "gemini-2.5-pro", nil, now); ref == nil || ref.Code != apiv3.CodeAccountCredentialUnavailable {
		t.Fatalf("expected account_credential_unavailable, got %+v", ref)
	}

	rateLim := ToolAccount{
		ID: 3, Provider: "google", Label: "API", Type: AccountTypeAPI,
		Capabilities: []byte(`{"machines":{"nomade":{"key":"google:api:fp-1","state":"confirmed","error":"429","error_code":"rate_limited"}}}`),
	}
	if ref := CheckExplicitAccountLaunch(rateLim, "nomade", "pi", "gemini-2.5-pro", nil, now); ref == nil || ref.Code != apiv3.CodeAccountExhausted {
		t.Fatalf("expected account_exhausted, got %+v", ref)
	}

	util := 100.0
	resets := now.Add(time.Hour)
	exhausted := ToolAccount{ID: 4, Provider: "google", Label: "API", Type: AccountTypeAPI}
	quotas := []QuotaWindow{{ToolAccountID: 4, Scope: "gemini", WindowName: "5h", Utilization: &util, ResetsAt: &resets, MeasuredAt: now}}
	if ref := CheckExplicitAccountLaunch(exhausted, "nomade", "pi", "gemini-2.5-pro", quotas, now); ref == nil || ref.Code != apiv3.CodeAccountExhausted {
		t.Fatalf("expected account_exhausted from quota, got %+v", ref)
	}

	healthy := ToolAccount{ID: 5, Provider: "google", Label: "API", Type: AccountTypeAPI}
	if ref := CheckExplicitAccountLaunch(healthy, "nomade", "pi", "gemini-2.5-pro", nil, now); ref != nil {
		t.Fatalf("expected nil refusal for healthy API account, got %+v", ref)
	}
}

func TestDefaultAccountMergeAndSoleAccountID_IgnoreAPIAccounts(t *testing.T) {
	t.Parallel()
	if id, ok := SoleAccountID([]AccountMergeFacts{{ID: 1, Key: "google:api:fp-1", Type: AccountTypeAPI}}); ok || id != 0 {
		t.Fatalf("SoleAccountID returned (%d, %v) for API account, want (0, false)", id, ok)
	}
	_, ok := PlanDefaultAccountMerge("google", []AccountMergeFacts{
		{ID: 1, Key: "google:default", Type: AccountTypeSubscription, Carried: false},
		{ID: 2, Key: "google:api:fp-1", Type: AccountTypeAPI, Carried: true},
	})
	if ok {
		t.Fatal("PlanDefaultAccountMerge must not merge default subscription into an API account")
	}
}

func TestExplicitAccountModelRequiredRefusalHints(t *testing.T) {
	t.Parallel()
	acc := ToolAccount{ID: 7, Provider: "google", Label: "Google API", Type: AccountTypeAPI}
	ref := ExplicitAccountModelRequiredRefusal(acc, "nomade", "pi", []string{"default", "m1", "m1", "m2", "m3", "m4", "m5", "m6"})
	if ref.Code != apiv3.CodeExplicitAccountModelRequired || !strings.Contains(ref.WhatToDo, "one of: m1, m2, m3, m4, m5 (") {
		t.Fatalf("unexpected refusal: %+v", ref)
	}
	bare := ExplicitAccountModelRequiredRefusal(acc, "nomade", "pi", nil)
	if strings.Contains(bare.WhatToDo, "one of") || !strings.Contains(bare.WhatToDo, "odea machines") {
		t.Fatalf("unexpected what_to_do without declared models: %q", bare.WhatToDo)
	}
}
