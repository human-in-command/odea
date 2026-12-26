package domain

import "testing"

// Two accounts of one provider and one of another, as an owner with two
// subscriptions has them.
const (
	accountA     = int64(10)
	accountB     = int64(11)
	accountOther = int64(20)
)

func twoAccountsOfOneProvider() []ToolAccount {
	return []ToolAccount{
		{ID: accountA, Provider: "openrouter"},
		{ID: accountB, Provider: "openrouter"},
		{ID: accountOther, Provider: "zai"},
	}
}

func idPtr(id int64) *int64 { return &id }

func link(id int64, models string) InstallationAccount {
	return InstallationAccount{ToolAccountID: id, Models: []byte(models)}
}

// Three states of one account next to a suspended one: its own suspension, no mark at
// all (never born suspended — each subscription carries its own decision), and resumed
// by the human.
func TestSuspensionIsReadByAccount(t *testing.T) {
	const other = int64(12)
	for _, tc := range []struct {
		name           string
		b              ToolAccount
		wantB, wantAll bool
	}{
		{"suspended too", ToolAccount{ID: accountB, Provider: "openrouter", Suspended: true}, true, true},
		{"no mark: connected after the suspension", ToolAccount{ID: accountB, Provider: "OpenRouter"}, false, false},
		{"resumed", ToolAccount{ID: accountB, Provider: "openrouter", Resumed: true}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := []ToolAccount{{ID: accountA, Provider: "openrouter", Suspended: true}, tc.b, {ID: other, Provider: "zai"}}
			s := ReadSuspensions(accounts)
			if !s.Any() || !s.Account(accountA) || s.Account(accountB) != tc.wantB || s.Account(other) {
				t.Fatalf("A = %v, B = %v, other = %v, want true, %v, false", s.Account(accountA), s.Account(accountB), s.Account(other), tc.wantB)
			}
			if got := SuspendedProviders(accounts)["openrouter"]; got != tc.wantAll {
				t.Fatalf("whole provider suspended = %v, want %v", got, tc.wantAll)
			}
			// A use whose account is unknown is suspended by either.
			if !s.Provider("openrouter") || s.Provider("zai") {
				t.Fatal("unknown account: one suspended account must count for its provider alone")
			}
			if ref, known := CheckAccountNotSuspended(accountB, "opencode", accounts); !known || (ref != nil) != tc.wantB {
				t.Fatalf("launch on B: refusal = %v, known = %v", ref, known)
			}
			if _, known := CheckAccountNotSuspended(99, "opencode", accounts); known {
				t.Fatal("an account the owner does not have must not be judged")
			}
		})
	}
	if ReadSuspensions([]ToolAccount{{ID: accountA, Provider: "openrouter", Resumed: true}, {ID: accountB, Provider: "openrouter"}}).Any() {
		t.Fatal("a resumed account suspends nothing")
	}
}

// Suspending A leaves the launches B can serve: the installation stays, on B.
func TestLaunchKeepsTheAccountInPlay(t *testing.T) {
	accounts := []ToolAccount{{ID: accountA, Provider: "openrouter", Suspended: true}, {ID: accountB, Provider: "openrouter", Resumed: true}}
	insts := []Installation{
		{ID: 1, Tool: "opencode", ToolAccountID: idPtr(accountA), Accounts: []InstallationAccount{link(accountA, `["m"]`), link(accountB, `["m"]`)}},
		{ID: 2, Tool: "dsh", ToolAccountID: idPtr(accountA)},
		{ID: 3, Tool: "pi", ToolAccountID: idPtr(accountB)},
	}
	got := WithoutSuspendedInstallations(insts, accounts)
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
		t.Fatalf("installations = %+v, want 1 and 3", got)
	}
	if *got[0].ToolAccountID != accountB || len(got[0].Accounts) != 1 || got[0].Accounts[0].ToolAccountID != accountB {
		t.Fatalf("installation 1 = %+v, want account B alone", got[0])
	}
	for tool, refused := range map[string]bool{"opencode": false, "dsh": true, "pi": false} {
		if ref := CheckToolNotSuspended(tool, insts, accounts); (ref != nil) != refused {
			t.Errorf("%s: refusal = %v, want one: %v", tool, ref, refused)
		}
	}
	res := ResolveLaunchAccount(LaunchAccountInput{Installation: insts[0], ModelID: "m", Accounts: accounts})
	if res.AccountID == nil || *res.AccountID != accountB {
		t.Fatalf("launch account = %+v, want B", res)
	}
}
