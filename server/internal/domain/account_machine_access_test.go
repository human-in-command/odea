package domain

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestAccountMachineAccesses(t *testing.T) {
	t.Parallel()
	login := ToolAccount{ID: 7, Provider: "anthropic", Type: AccountTypeSubscription, AccessMode: AccessModeLogin}
	linked := []Installation{{Tool: "claude-code", Accounts: []InstallationAccount{{ToolAccountID: 7}}}}
	machines := []MachineSnapshot{
		{ID: 1, Name: "alpha", Online: true, Installations: linked},
		{ID: 2, Name: "beta", Online: false, Installations: linked},
		{ID: 3, Name: "gamma", Online: true, Installations: linked, Observed: []MachineAccountAccess{
			{ToolAccountID: 7, State: AccessStateExpired, ReasonCode: AccessReasonLoginExpired},
		}},
		{ID: 4, Name: "unrelated", Online: true},
	}

	got := AccountMachineAccesses(login, nil, machines)

	if len(got) != 3 {
		t.Fatalf("accesses = %+v", got)
	}
	want := []struct {
		state     AccessState
		reconnect string
	}{{AccessStateReady, ""}, {AccessStateOffline, ""}, {AccessStateExpired, "claude-code"}}
	for i, w := range want {
		if got[i].Access.State != w.state || got[i].ReconnectTool != w.reconnect || got[i].Access.MachineID != int64(i+1) {
			t.Errorf("access %d = %+v, want %+v", i, got[i], w)
		}
	}
	if named := AccountMachineAccesses(login, map[string]json.RawMessage{"unrelated": nil}, machines[3:]); len(named) != 1 || named[0].Access.State != AccessStateUnknown {
		t.Errorf("declared machine = %+v", named)
	}
}

func TestAccountMachineAccessesExcludedMachine(t *testing.T) {
	t.Parallel()
	login := ToolAccount{ID: 7, Provider: "anthropic", Type: AccountTypeSubscription, AccessMode: AccessModeLogin}
	machines := []MachineSnapshot{{ID: 1, Name: "alpha", Online: true}}

	got := AccountMachineAccesses(login, map[string]json.RawMessage{"alpha": json.RawMessage(`{"state":"excluded"}`)}, machines)

	if len(got) != 1 || got[0].Access.State != AccessStateMissing || got[0].Access.ReasonCode != AccessReasonMachineNotAllowed {
		t.Fatalf("accesses = %+v", got)
	}
}

func TestAccountMeasurementCapabilities(t *testing.T) {
	t.Parallel()
	account := apiv3.Capabilities{Present: map[string]json.RawMessage{"odea/account.balance.read": json.RawMessage(`{}`)}}
	machines := []MachineSnapshot{{Installations: []Installation{{
		Capabilities: []byte(`{"present":{"odea/host.credential.inject":{}}}`),
		Accounts:     []InstallationAccount{{ToolAccountID: 7}},
	}}}}

	got := AccountMeasurementCapabilities(7, account, machines)
	want := MeasurementCapabilities{BalanceRead: CapabilityAnswerYes, SlotsRead: CapabilityAnswerNo, CredentialInject: CapabilityAnswerYes}
	if got != want {
		t.Fatalf("capabilities = %+v, want %+v", got, want)
	}
	if other := AccountMeasurementCapabilities(8, account, machines); other.CredentialInject != CapabilityAnswerNo {
		t.Fatalf("unbound account = %+v", other)
	}
}
