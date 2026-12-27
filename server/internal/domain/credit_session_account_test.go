package domain

import (
	"testing"
	"time"
)

func TestResolveSessionCreditAccount(t *testing.T) {
	const machine = int64(5)
	accounts := twoAccountsOfOneProvider()
	onMachine := func(inst Installation) []Installation {
		inst.ID, inst.MachineID, inst.Tool = 1, machine, "opencode"
		return []Installation{inst}
	}
	both := []InstallationAccount{link(accountA, `["m-shared","m-a"]`), link(accountB, `["m-shared","m-b"]`)}
	parallel := []byte(`{"parallel_accounts":true}`)
	single := []byte(`{"parallel_accounts":false}`)

	for _, tc := range []struct {
		name     string
		recorded *int64
		model    string
		provider string
		insts    []Installation
		want     SessionCreditAccount
	}{
		{"recorded and still linked", idPtr(accountB), "m-shared", "openrouter", onMachine(Installation{Accounts: both}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"recorded and still the installation's own", idPtr(accountB), "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountB)}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"recorded, no installation known", idPtr(accountB), "", "openrouter", nil, SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"recorded, the installation names no account", idPtr(accountB), "", "openrouter", onMachine(Installation{}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"stale: the tool was connected to another account", idPtr(accountA), "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountB)}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"stale: no longer among the linked ones", idPtr(accountA), "m-b", "openrouter", onMachine(Installation{Accounts: both[1:]}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"stale: the linked ones win over the installation's own", idPtr(accountA), "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountA), Accounts: both[1:]}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"recorded account of nobody", idPtr(99), "m-b", "openrouter", onMachine(Installation{Accounts: both}), SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}},
		{"only one linked account serves the model", nil, "m-a", "openrouter", onMachine(Installation{Accounts: both}), SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}},
		{"two linked accounts serve the model", nil, "m-shared", "openrouter", onMachine(Installation{Accounts: both}), SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
		{"a linked account without a model list leaves a doubt", nil, "m-a", "openrouter", onMachine(Installation{Accounts: []InstallationAccount{both[0], link(accountB, "")}}), SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
		{"no model, several linked accounts", nil, "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountA), Accounts: both}), SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
		{"one account at a time", nil, "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountA), Capabilities: single}), SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}},
		{"nothing declared counts as one at a time", nil, "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountA)}), SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}},
		{"several at once: the installation's own is no proof", nil, "", "openrouter", onMachine(Installation{ToolAccountID: idPtr(accountA), Capabilities: parallel}), SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
		{"the model names another provider", nil, "zai/glm", "zai", onMachine(Installation{ToolAccountID: idPtr(accountA)}), SessionCreditAccount{0, "zai", CreditBasisProvider}},
		{"only account at the provider", nil, "", "ZAI", nil, SessionCreditAccount{accountOther, "zai", CreditBasisAccount}},
		{"two accounts at the provider", nil, "", "openrouter", nil, SessionCreditAccount{0, "openrouter", CreditBasisProvider}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sess := CreditSession{ToolAccountID: tc.recorded, MachineID: machine, Tool: "opencode", Model: tc.model}
			if got := ResolveSessionCreditAccount(sess, tc.provider, tc.insts, accounts); got != tc.want {
				t.Fatalf("account = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The recorded installation wins over the one its tool has on the machine.
func TestSessionAccountReadsTheRecordedInstallation(t *testing.T) {
	insts := []Installation{
		{ID: 1, MachineID: 5, Tool: "opencode", ToolAccountID: idPtr(accountA)},
		{ID: 2, MachineID: 6, Tool: "opencode", ToolAccountID: idPtr(accountB)},
	}
	sess := CreditSession{ToolAccountID: idPtr(accountB), InstallationID: idPtr(2), MachineID: 5, Tool: "opencode"}
	if got := ResolveSessionCreditAccount(sess, "openrouter", insts, twoAccountsOfOneProvider()); got.AccountID != accountB {
		t.Fatalf("account = %+v, want the one of installation 2", got)
	}
}

func TestSessionCreditProviderDropsAStaleAccount(t *testing.T) {
	accounts := twoAccountsOfOneProvider()
	insts := []Installation{{ID: 1, MachineID: 5, Tool: "opencode", ToolAccountID: idPtr(accountOther)}}
	sess := CreditSession{ToolAccountID: idPtr(accountA), MachineID: 5, Tool: "opencode"}
	if got := SessionCreditProvider(sess, insts, accounts); got != "zai" {
		t.Fatalf("provider = %q, want zai: the tool was connected to another account", got)
	}
	insts[0].ToolAccountID = idPtr(accountB)
	sess.ToolAccountID = idPtr(accountB)
	if got := SessionCreditProvider(sess, insts, accounts); got != "openrouter" {
		t.Fatalf("provider = %q, want openrouter", got)
	}
}

func creditWindow(account int64, used float64, now time.Time) QuotaWindow {
	return QuotaWindow{ToolAccountID: account, WindowName: "5h", Utilization: &used, MeasuredAt: now}
}

func failedLaunches(n int, provider string, account int64, now time.Time) []ProviderLaunchOutcome {
	var out []ProviderLaunchOutcome
	for i := 1; i <= n; i++ {
		out = append(out, ProviderLaunchOutcome{Provider: provider, AccountID: account, FinishedAt: now.Add(-time.Duration(i) * time.Minute)})
	}
	return out
}

// For each cause, what stops account A leaves the sessions of account B alone, and a
// session of unknown account is stopped by either, as before accounts were told apart.
func TestCreditStateIsReadByAccount(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	room := []QuotaWindow{creditWindow(accountA, 10, now), creditWindow(accountB, 10, now)}
	suspended := twoAccountsOfOneProvider()
	suspended[0].Suspended, suspended[0].SwitchesSessionsSince = true, &since
	suspended[1].Resumed = true
	paused := twoAccountsOfOneProvider()
	paused[0].BillingTier = BillingTierFree
	paused[0].Capabilities = WriteAccountBackoff(nil, "", &AccountBackoff{N: 1, Until: now.Add(30 * time.Minute), Reason: "usage limit"})
	bSucceeds := append(failedLaunches(LaunchFailureThreshold, "openrouter", accountA, now),
		ProviderLaunchOutcome{Provider: "openrouter", AccountID: accountB, Succeeded: true, FinishedAt: now})

	for _, tc := range []struct {
		name         string
		accounts     []ToolAccount
		windows      []QuotaWindow
		outcomes     []ProviderLaunchOutcome
		wantA        UnavailableCause
		wantProvider UnavailableCause
	}{
		{"exhausted", twoAccountsOfOneProvider(), []QuotaWindow{creditWindow(accountA, 100, now), creditWindow(accountB, 10, now)}, nil, UnavailableCauseExhausted, UnavailableCauseExhausted},
		{"suspended", suspended, room, nil, UnavailableCauseSuspended, UnavailableCauseSuspended},
		{"free account paused", paused, BackoffQuotaWindows(paused, now), nil, UnavailableCauseExhausted, UnavailableCauseExhausted},
		{"launch failures", twoAccountsOfOneProvider(), room, failedLaunches(LaunchFailureThreshold, "openrouter", accountA, now), UnavailableCauseLaunchFailures, UnavailableCauseLaunchFailures},
		// The provider as a whole sees the success of B; the failures of A stand.
		{"launch failures while B succeeds", twoAccountsOfOneProvider(), room, bSucceeds, UnavailableCauseLaunchFailures, ""},
		// Launches that name no account say nothing about one of two.
		{"launch failures of no known account", twoAccountsOfOneProvider(), room, failedLaunches(LaunchFailureThreshold, "openrouter", 0, now), "", UnavailableCauseLaunchFailures},
	} {
		t.Run(tc.name, func(t *testing.T) {
			board := NewCreditBoard(tc.accounts, tc.windows, tc.outcomes, now)
			cause := func(a SessionCreditAccount) UnavailableCause {
				if u := board.StateOf(a).Unavailable([]string{""}, false, now); u != nil {
					return u.Cause
				}
				return ""
			}
			if got := cause(SessionCreditAccount{accountA, "openrouter", CreditBasisAccount}); got != tc.wantA {
				t.Errorf("session of A: cause = %q, want %q", got, tc.wantA)
			}
			if got := cause(SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}); got != "" {
				t.Errorf("session of B: cause = %q, want none", got)
			}
			if got := cause(SessionCreditAccount{0, "openrouter", CreditBasisProvider}); got != tc.wantProvider {
				t.Errorf("session of unknown account: cause = %q, want %q", got, tc.wantProvider)
			}
		})
	}
}

func TestLaunchFailuresWithoutAccountCountForTheOnlyOne(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	board := NewCreditBoard(twoAccountsOfOneProvider(), nil, failedLaunches(LaunchFailureThreshold, "zai", 0, now), now)
	if !board.StateOf(SessionCreditAccount{accountOther, "zai", CreditBasisAccount}).Failing {
		t.Fatal("failed launches of a provider with one account must count for it")
	}
}

func TestCreditBoardQuietAndSuspensionDate(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	accounts := twoAccountsOfOneProvider()
	if board := NewCreditBoard(accounts, nil, nil, now); !board.Quiet() || board.EarliestSuspension() != nil {
		t.Fatal("nothing measured, suspended or failing: want a quiet board")
	}
	// Two suspensions of one provider, one older than the switching rule: the provider
	// moves nothing, the account that carries the date does.
	accounts[0].Suspended, accounts[0].SwitchesSessionsSince = true, &since
	accounts[1].Suspended = true
	board := NewCreditBoard(accounts, nil, nil, now)
	if at := board.EarliestSuspension(); board.Quiet() || at == nil || !at.Equal(since) {
		t.Fatalf("quiet = %v, suspension = %v, want the date of account A", board.Quiet(), at)
	}
	if board.StateOf(SessionCreditAccount{accountB, "openrouter", CreditBasisAccount}).SuspendedSince != nil {
		t.Fatal("a suspension older than the switching rule moves no session")
	}
}

// What delivery holds back follows the account of the session; without one, it reads
// the provider of the installation for the credit and that of the tool for a
// suspension, as it always did.
func TestDeliveryCreditOf(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	const machine = int64(5)
	accounts := []ToolAccount{
		{ID: accountA, Provider: "anthropic", Suspended: true, SwitchesSessionsSince: &since},
		{ID: accountB, Provider: "anthropic", Resumed: true},
		{ID: accountOther, Provider: "zai"},
		{ID: accountOther + 1, Provider: "zai"},
	}
	board := NewCreditBoard(accounts, []QuotaWindow{creditWindow(accountA, 100, now)}, nil, now)
	parallel := []byte(`{"parallel_accounts":true}`)
	on := func(own int64, caps []byte) []Installation {
		return []Installation{{ID: 1, MachineID: machine, Tool: "claude-code", ToolAccountID: &own, Capabilities: caps}}
	}
	for _, tc := range []struct {
		name       string
		recorded   *int64
		insts      []Installation
		wantHeld   bool
		wantPaused bool
	}{
		{"session of A", idPtr(accountA), on(accountA, nil), true, true},
		{"session of B", idPtr(accountB), on(accountB, nil), false, false},
		{"stale record: the tool now runs on B", idPtr(accountA), on(accountB, nil), false, false},
		{"stale record: the tool now runs on A", idPtr(accountB), on(accountA, nil), true, true},
		{"tool served by another provider", nil, on(accountOther, nil), false, false},
		{"unknown account", nil, on(accountB, parallel), true, true},
		{"unknown account and installation", nil, nil, true, true},
		{"unknown account, installation of another provider", nil, on(accountOther, parallel), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sess := CreditSession{ToolAccountID: tc.recorded, MachineID: machine, Tool: "claude-code"}
			got := board.DeliveryCreditOf(sess, tc.insts, accounts, now)
			if got.Suspended != tc.wantHeld || (got.Exhausted != nil) != tc.wantPaused {
				t.Fatalf("suspended = %v, exhausted = %v, want %v and %v", got.Suspended, got.Exhausted, tc.wantHeld, tc.wantPaused)
			}
		})
	}
}
