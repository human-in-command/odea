package domain

import (
	"testing"
	"time"
)

func managedKey(id int64, state CredentialState) ToolAccount {
	return ToolAccount{ID: id, Provider: "anthropic", Type: AccountTypeAPI, AccessMode: AccessModeAPIKey,
		CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: state}
}

func TestTheAutomaticChoiceLeavesAnUnusableKeyOut(t *testing.T) {
	models := []AvailableModel{{ID: "claude-sonnet-5-5", Tool: "pi", Account: "anthropic", ToolAccountID: 1, Rank: StandardRank}}
	for state, out := range map[CredentialState]bool{
		CredentialStateAbsent: true, CredentialStateRevokedByProvider: true, CredentialStateExhausted: true,
		CredentialStateUnverified: false,
	} {
		accounts := []ToolAccount{managedKey(1, state)}
		arb := NewDefaultArbiter()
		arb.UnusableKey = UnusableKeyAccounts(accounts)
		if (arb.Choose(models, nil, StandardRank, nil) == nil) != out || (arb.ToolNamed().Choose(models, nil, StandardRank, nil) == nil) != out {
			t.Errorf("%s: left out = %v", state, !out)
		}
		candidates := arb.EvaluateLevelCandidates(models, nil, nil, nil, StandardRank, nil, nil)
		if len(candidates) != 1 || (candidates[0].Reason == "key_unusable") != out {
			t.Errorf("%s: candidates = %+v", state, candidates)
		}
		if StoredChoiceNeedsArbitration(ChoiceOdea, &accounts[0].ID, "anthropic", "pi", "claude-sonnet-5-5", accounts, time.Time{}) != out {
			t.Errorf("%s: stored choice redone = %v", state, !out)
		}
		reason, _ := AccountAvailability(AccountAvailabilityInput{KeyUnusable: KeyUnusable(accounts[0]), Connected: true})
		if reason.Available() == out {
			t.Errorf("%s: ribbon says %s", state, reason)
		}
	}
}

func TestAToolAccountIsPickedPastADeadKey(t *testing.T) {
	accounts := []ToolAccount{managedKey(1, CredentialStateRevokedByProvider), {ID: 2, Provider: "anthropic", Type: AccountTypeSubscription}}
	inst := Installation{ID: 1, Tool: "claude-code", Accounts: []InstallationAccount{{ToolAccountID: 1}, {ToolAccountID: 2}}}
	got := ResolveLaunchAccount(LaunchAccountInput{Installation: inst, Accounts: accounts})
	if got.AccountID == nil || *got.AccountID != 2 {
		t.Fatalf("resolved = %+v", got)
	}
	inst.Accounts = inst.Accounts[:1]
	if got = ResolveLaunchAccount(LaunchAccountInput{Installation: inst, Accounts: accounts}); got.Suspended == nil {
		t.Fatalf("resolved = %+v, want the cause said", got)
	}
}
