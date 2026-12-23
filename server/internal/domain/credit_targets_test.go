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
			targets := NewCreditTargets(accounts, insts, tc.source, tc.tried, NewCreditBoard(accounts, nil, tc.outcomes, now), now)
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
	targets := NewCreditTargets(accounts, insts, SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}, nil, NewCreditBoard(accounts, nil, nil, now), now)
	model := AvailableModel{ID: "m", Account: "openrouter"}
	if targets.Serves(targets.Installations[0], model) || !targets.Serves(targets.Installations[1], model) {
		t.Fatal("want the installation of B as the only target")
	}
}
