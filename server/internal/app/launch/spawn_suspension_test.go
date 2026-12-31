package launch

import (
	"testing"

	"odea/server/internal/domain"
)

const suspendedAccountID, otherAccountID = int64(10), int64(11)

// parallelInstallation runs both accounts of one provider at once; own is the account
// it is bound to.
func parallelInstallation(own int64) domain.Installation {
	return domain.Installation{
		ID: 1, MachineID: 5, Tool: "opencode", ToolAccountID: &own,
		Capabilities: []byte(`{"parallel_accounts":true}`),
		Accounts:     []domain.InstallationAccount{{ToolAccountID: suspendedAccountID}, {ToolAccountID: otherAccountID}},
	}
}

// A queued launch that names no account, on a tool that runs several at once, is
// refused as soon as one account of the provider is suspended.
func TestQueuedSpawnOfUnknownAccountIsJudgedByProvider(t *testing.T) {
	accounts := []domain.ToolAccount{
		{ID: suspendedAccountID, Provider: "openrouter", Suspended: true},
		{ID: otherAccountID, Provider: "openrouter"},
		{ID: 20, Provider: "zai"},
	}
	instID := int64(1)
	unbound := parallelInstallation(suspendedAccountID)
	unbound.ToolAccountID = nil
	zai := int64(20)
	mixed := parallelInstallation(zai)
	mixed.Accounts = append(mixed.Accounts, domain.InstallationAccount{ToolAccountID: zai})
	for _, tc := range []struct {
		name    string
		inst    domain.Installation
		refused bool
	}{
		{"bound to the suspended account", parallelInstallation(suspendedAccountID), true},
		{"bound to the other account", parallelInstallation(otherAccountID), true},
		{"bound to none", unbound, true},
		{"bound to another provider", mixed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			action := domain.Action{TargetInstallationID: &instID, Parameters: []byte(`{"tool":"opencode"}`)}
			if ref := suspendedSpawnRefusal(action, []domain.Installation{tc.inst}, unknownAccountMarks(accounts)); (ref != nil) != tc.refused {
				t.Fatalf("refusal = %v, want one: %v", ref, tc.refused)
			}
		})
	}
}

// unknownAccountMarks makes the second account one the human resumed: the only state
// in which an account of a suspended provider is in play.
func unknownAccountMarks(accounts []domain.ToolAccount) []domain.ToolAccount {
	out := append([]domain.ToolAccount(nil), accounts...)
	out[1].Resumed = true
	return out
}

func TestSuspendedSpawnRejectionKeepsItsReason(t *testing.T) {
	ref := &domain.Refusal{Why: "The account is suspended.", WhatToDo: "Resume the account, then spawn again."}
	in := suspendedSpawnRejection(ref)
	if in.State != domain.ActionStateRejected || in.Detail != ref.Why+" "+ref.WhatToDo {
		t.Fatalf("rejection = %+v, want rejected with the refusal text as detail", in)
	}
	payload, _, err := buildActionResultPayload(in)
	if err != nil {
		t.Fatalf("buildActionResultPayload: %v", err)
	}
	if _, has := payload["error"]; has {
		t.Errorf("payload carries an error key: %s", payload["error"])
	}
	if reason := extractActionFailureReason(in, payload); reason != ref.Why+" "+ref.WhatToDo {
		t.Errorf("displayed reason = %q, want %q", reason, ref.Why+" "+ref.WhatToDo)
	}
}

// A launch that names its account is judged on it: the failover sends a session from a
// suspended account to another one of the same provider.
func TestQueuedSpawnIsJudgedOnItsAccount(t *testing.T) {
	accounts := unknownAccountMarks([]domain.ToolAccount{
		{ID: suspendedAccountID, Provider: "openrouter", Suspended: true},
		{ID: otherAccountID, Provider: "openrouter"},
	})
	instID := int64(1)
	for account, refused := range map[int64]bool{suspendedAccountID: true, otherAccountID: false} {
		action := domain.Action{TargetInstallationID: &instID, TargetToolAccountID: &account, Parameters: []byte(`{"tool":"opencode"}`)}
		for _, own := range []int64{suspendedAccountID, otherAccountID} {
			if ref := suspendedSpawnRefusal(action, []domain.Installation{parallelInstallation(own)}, accounts); (ref != nil) != refused {
				t.Errorf("launch on account %d: refusal = %v, want one: %v", account, ref, refused)
			}
		}
	}
}
