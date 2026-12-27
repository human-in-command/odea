package domain

import (
	"testing"
	"time"
)

func twoLinkedAccounts() []Installation {
	return []Installation{
		{ID: 1, MachineID: 5, Tool: "opencode", ToolAccountID: idPtr(accountA), Accounts: []InstallationAccount{link(accountA, `["m"]`), link(accountB, `["m"]`)}},
		{ID: 2, MachineID: 5, Tool: "zcode", ToolAccountID: idPtr(accountOther)},
	}
}

func TestCreditTargets(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	fromA := SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}
	router := AvailableModel{ID: "m", Tool: "opencode", Account: "openrouter"}
	for _, tc := range []struct {
		name     string
		source   SessionCreditAccount
		tried    []TriedAttempt
		mutate   func([]ToolAccount, []Installation)
		outcomes []ProviderLaunchOutcome
		want     bool // the other account of the provider can take the session
	}{
		{name: "the other account", source: fromA, want: true},
		{name: "unknown account: its whole provider is out", source: SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
		{name: "other suspended", source: fromA, mutate: func(a []ToolAccount, _ []Installation) { a[0].Resumed, a[1].Suspended = true, true }},
		{name: "other manual only", source: fromA, mutate: func(a []ToolAccount, _ []Installation) { a[1].ManualOnly = true }},
		{name: "other already left by the lineage", source: fromA, tried: []TriedAttempt{{Account: accountB}}},
		{name: "other lacks one model, not this one", source: fromA, tried: []TriedAttempt{{Account: accountB, Model: "x"}}, want: true},
		{name: "launches fail on the other", source: fromA, outcomes: failedLaunches(LaunchFailureThreshold, "openrouter", accountB, now)},
		{name: "launches fail on no known account", source: fromA, outcomes: failedLaunches(LaunchFailureThreshold, "openrouter", 0, now)},
		{name: "other not linked on this machine", source: fromA, mutate: func(_ []ToolAccount, i []Installation) { i[0].Accounts = i[0].Accounts[:1] }},
		{name: "other does not serve the model", source: fromA, mutate: func(_ []ToolAccount, i []Installation) { i[0].Accounts[1].Models = []byte(`["x"]`) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts, insts := twoAccountsOfOneProvider(), twoLinkedAccounts()
			if tc.mutate != nil {
				tc.mutate(accounts, insts)
			}
			targets := NewCreditTargets(accounts, insts, tc.source, nil, UnavailableCauseExhausted, tc.tried, NewCreditBoard(accounts, nil, tc.outcomes, now), now)
			if got := targets.Serves(targets.Installations[0], router); got != tc.want {
				t.Fatalf("another account of the provider can serve = %v, want %v", got, tc.want)
			}
			if !targets.Serves(targets.Installations[1], AvailableModel{ID: "glm", Tool: "zcode", Account: "zai"}) {
				t.Fatal("another provider must stay a target")
			}
			if tc.want {
				for _, acc := range targets.AccountsFor(targets.Installations[0], "openrouter") {
					if acc.ID == accountA {
						t.Fatal("the account the session leaves must not be a launch account")
					}
				}
			}
		})
	}
}

// An installation that lists no account runs on its own one only.
func TestCreditTargetsOfAnInstallationWithoutLinks(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	accounts := twoAccountsOfOneProvider()
	insts := []Installation{
		{ID: 1, MachineID: 5, Tool: "opencode", ToolAccountID: idPtr(accountA)},
		{ID: 2, MachineID: 5, Tool: "pi", ToolAccountID: idPtr(accountB)},
	}
	targets := NewCreditTargets(accounts, insts, SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}, nil, UnavailableCauseExhausted, nil, NewCreditBoard(accounts, nil, nil, now), now)
	model := AvailableModel{ID: "m", Account: "openrouter"}
	if targets.Serves(targets.Installations[0], model) || !targets.Serves(targets.Installations[1], model) {
		t.Fatal("want the installation of B as the only target")
	}
}

func TestCreditTargetsScopedExclusion(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	googID := int64(10)
	fromGoogle := SessionCreditAccount{googID, "google", CreditBasisAccount}
	claudeOnGoogle := AvailableModel{ID: "claude-opus-5-5", Tool: "gemini", Account: "google"}
	geminiOnGoogle := AvailableModel{ID: "gemini-4-hydrogen-medium", Tool: "gemini", Account: "google"}
	unknownOnGoogle := AvailableModel{ID: "", Tool: "gemini", Account: "google"}
	claudeScopes := ScopesForModel("gemini", "claude-opus-5-5", "google")

	baseAccounts := func() []ToolAccount {
		return []ToolAccount{{ID: googID, Provider: "google"}}
	}
	baseInsts := func() []Installation {
		return []Installation{{ID: 1, MachineID: 5, Tool: "gemini", ToolAccountID: &googID}}
	}

	t.Run("exhausted scope excludes same scope and unknown scope but allows healthy scope on same account", func(t *testing.T) {
		targets := NewCreditTargets(baseAccounts(), baseInsts(), fromGoogle, claudeScopes, UnavailableCauseExhausted, nil, NewCreditBoard(baseAccounts(), nil, nil, now), now)
		if targets.Serves(targets.Installations[0], claudeOnGoogle) {
			t.Fatal("same excluded scope must be refused")
		}
		if targets.Serves(targets.Installations[0], unknownOnGoogle) {
			t.Fatal("unknown/empty scope must be refused when account has excluded scopes")
		}
		if !targets.Serves(targets.Installations[0], geminiOnGoogle) {
			t.Fatal("disjoint healthy scope on same account must be allowed")
		}
		if got := targets.AccountsForModel(targets.Installations[0], claudeOnGoogle); len(got) != 0 {
			t.Fatalf("AccountsForModel for excluded scope = %v, want empty", got)
		}
		if got := targets.AccountsForModel(targets.Installations[0], geminiOnGoogle); len(got) != 1 || got[0].ID != googID {
			t.Fatalf("AccountsForModel for healthy scope = %v, want [%d]", got, googID)
		}
	})

	t.Run("turn cut excludes only its scope", func(t *testing.T) {
		targets := NewCreditTargets(baseAccounts(), baseInsts(), fromGoogle, claudeScopes, UnavailableCauseTurnCut, nil, NewCreditBoard(baseAccounts(), nil, nil, now), now)
		if targets.Serves(targets.Installations[0], claudeOnGoogle) || !targets.Serves(targets.Installations[0], geminiOnGoogle) {
			t.Fatal("turn cut must exclude only the cut scope")
		}
	})

	t.Run("whole-account exclusion on suspended, failing, manual, quota-paused, unknown-scope, or tried without model", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			cause    UnavailableCause
			scopes   []string
			tried    []TriedAttempt
			mutate   func([]ToolAccount)
			outcomes []ProviderLaunchOutcome
		}{
			{name: "suspended cause", cause: UnavailableCauseSuspended, scopes: claudeScopes},
			{name: "launch failures cause", cause: UnavailableCauseLaunchFailures, scopes: claudeScopes},
			{name: "empty source scopes", cause: UnavailableCauseExhausted, scopes: nil},
			{name: "account-wide only scope", cause: UnavailableCauseExhausted, scopes: []string{""}},
			{name: "account suspended", cause: UnavailableCauseExhausted, scopes: claudeScopes, mutate: func(a []ToolAccount) { a[0].Suspended = true }},
			{name: "account manual only", cause: UnavailableCauseExhausted, scopes: claudeScopes, mutate: func(a []ToolAccount) { a[0].ManualOnly = true }},
			{name: "account quota paused", cause: UnavailableCauseExhausted, scopes: claudeScopes, mutate: func(a []ToolAccount) {
				a[0].BillingTier = BillingTierFree
				a[0].Capabilities = WriteAccountBackoff(nil, "", &AccountBackoff{N: 1, Until: now.Add(time.Hour)})
			}},
			{name: "account failing", cause: UnavailableCauseExhausted, scopes: claudeScopes, outcomes: failedLaunches(LaunchFailureThreshold, "google", googID, now)},
			{name: "tried without model", cause: UnavailableCauseExhausted, scopes: claudeScopes, tried: []TriedAttempt{{Account: googID}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				accs := baseAccounts()
				if tc.mutate != nil {
					tc.mutate(accs)
				}
				targets := NewCreditTargets(accs, baseInsts(), fromGoogle, tc.scopes, tc.cause, tc.tried, NewCreditBoard(accs, nil, tc.outcomes, now), now)
				if targets.Serves(targets.Installations[0], geminiOnGoogle) {
					t.Fatal("whole-account exclusion must refuse all scopes on the account")
				}
			})
		}
	})

	t.Run("tried with model excludes only its scope on that account", func(t *testing.T) {
		targets := NewCreditTargets(
			baseAccounts(), baseInsts(),
			SessionCreditAccount{99, "anthropic", CreditBasisAccount},
			nil, UnavailableCauseExhausted,
			[]TriedAttempt{{Account: googID, Model: "claude-opus-5-5"}},
			NewCreditBoard(baseAccounts(), nil, nil, now), now,
		)
		if targets.Serves(targets.Installations[0], claudeOnGoogle) {
			t.Fatal("scope of tried model must be excluded")
		}
		if !targets.Serves(targets.Installations[0], geminiOnGoogle) {
			t.Fatal("other healthy scope on same account must remain available")
		}
	})
}

func TestCreditTargetsExcludesOneQuotaOfAnAccount(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	const id = int64(10)
	for _, tc := range []struct {
		name     string
		provider string
		tool     string
		refused  string
		next     string
		want     bool
	}{
		{"a Gemini refusal leaves Claude open on Google", "google", "gemini", "gemini-4-neon-high", "claude-opus-5-5", true},
		{"an Opus refusal leaves Sonnet open on Anthropic", "anthropic", "claude-code", "claude-opus-5-5", "claude-sonnet-4-5", true},
		{"an Opus refusal closes Opus", "anthropic", "claude-code", "claude-opus-5-5", "claude-opus-5-5", false},
		{"a model without a sublimit stays excluded", "anthropic", "claude-code", "claude-opus-5-5", "claude-haiku-5-5", false},
		{"the tool's own choice stays excluded", "anthropic", "claude-code", "claude-opus-5-5", "auto", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := []ToolAccount{{ID: id, Provider: tc.provider}}
			insts := []Installation{{ID: 1, MachineID: 5, Tool: tc.tool, ToolAccountID: idPtr(id)}}
			targets := NewCreditTargets(accounts, insts, SessionCreditAccount{id, tc.provider, CreditBasisAccount},
				ScopesForModel(tc.tool, tc.refused, tc.provider), UnavailableCauseExhausted, nil, NewCreditBoard(accounts, nil, nil, now), now)
			next := AvailableModel{ID: tc.next, Tool: tc.tool, Account: tc.provider}
			if got := targets.Serves(targets.Installations[0], next); got != tc.want {
				t.Fatalf("Serves(%q) after a refusal of %q = %v, want %v", tc.next, tc.refused, got, tc.want)
			}
		})
	}
}
