package domain

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"odea/shared/apiv3"
)

const leaseCaps = `{"accepted_access":[{"provider":"google","access_mode":"api_key","delivery":"per_process_env"}]}`

func leaseFacts(t *testing.T, purpose apiv3.CredentialLeasePurpose) CredentialLeaseFacts {
	t.Helper()
	accountID := int64(30)
	facts := CredentialLeaseFacts{
		Request: apiv3.CredentialLeaseRequest{Purpose: purpose, ActionID: 5, SessionID: 6, Tool: "pi"},
		Account: ToolAccount{
			ID: accountID, Provider: "google", Label: "Work", Type: AccountTypeAPI, AccessMode: AccessModeAPIKey,
			CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: CredentialStateUnverified,
		},
		MachineID: 10, MachineAllowed: true, ActionMachineID: 10, ReadingSlot: true,
		Installations: []Installation{
			{ID: 1, MachineID: 10, Tool: "pi", Capabilities: []byte(leaseCaps)},
			{ID: 2, MachineID: 10, Tool: "codex", Capabilities: []byte(`{"accepted_access":[]}`)},
		},
		Session: &SessionDetail{Session: Session{ToolAccountID: &accountID, Adapter: "pi"}, AgentType: "pi", MachineID: 10},
	}
	params, err := json.Marshal(apiv3.SpawnParameters{Tool: "pi"})
	if err != nil {
		t.Fatal(err)
	}
	facts.Action = &Action{ID: 5, Type: ActionTypeSessionSpawn, State: ActionStateInProgress, TargetToolAccountID: &accountID, Parameters: params}
	if purpose == apiv3.CredentialLeaseProbe {
		facts.Action.Type = apiv3.ActionAccountCredentialProbe
	}
	return facts
}

func TestCredentialLeaseIsGivenForItsNeed(t *testing.T) {
	for _, purpose := range apiv3.AllCredentialLeasePurposes() {
		if ref := CheckCredentialLease(leaseFacts(t, purpose)); ref != nil {
			t.Errorf("%s refused: %s", purpose, ref.Why)
		}
	}
	for _, purpose := range []apiv3.CredentialLeasePurpose{apiv3.CredentialLeaseProbe, apiv3.CredentialLeaseQuotaRead} {
		facts := leaseFacts(t, purpose)
		facts.Account.CredentialState = CredentialStateRevokedByProvider
		if ref := CheckCredentialLease(facts); ref != nil {
			t.Errorf("%s of a refused key: %s", purpose, ref.Why)
		}
	}
}

func TestCredentialLeaseRefusals(t *testing.T) {
	other, now := int64(31), time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	everyPurpose := map[string]func(*CredentialLeaseFacts){
		"suspended":         func(f *CredentialLeaseFacts) { f.Account.Suspended = true },
		"no key":            func(f *CredentialLeaseFacts) { f.Account.CredentialState = CredentialStateAbsent },
		"key on a machine":  func(f *CredentialLeaseFacts) { f.Account.CredentialCustody = CredentialCustodyExternalTool },
		"login":             func(f *CredentialLeaseFacts) { f.Account.AccessMode = AccessModeLogin },
		"excluded machine":  func(f *CredentialLeaseFacts) { f.MachineAllowed = false },
		"nothing asked for": func(f *CredentialLeaseFacts) { f.Action, f.Session, f.ReadingSlot = nil, nil, false },
	}
	for _, purpose := range apiv3.AllCredentialLeasePurposes() {
		for name, change := range everyPurpose {
			facts := leaseFacts(t, purpose)
			change(&facts)
			if ref := CheckCredentialLease(facts); ref == nil || ref.HTTPStatus() != http.StatusConflict {
				t.Errorf("%s, %s = %v, want a 409", purpose, name, ref)
			}
		}
		facts := leaseFacts(t, purpose)
		facts.Account.EndedAt = &now
		if ref := CheckCredentialLease(facts); ref == nil || ref.HTTPStatus() != http.StatusNotFound {
			t.Errorf("%s, ended = %v, want a 404", purpose, ref)
		}
	}
	for name, tc := range map[string]struct {
		purpose apiv3.CredentialLeasePurpose
		change  func(*CredentialLeaseFacts)
	}{
		"launch of a refused key":    {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.Account.CredentialState = CredentialStateRevokedByProvider }},
		"wake on a refused key":      {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Account.CredentialState = CredentialStateRevokedByProvider }},
		"action of another machine":  {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.ActionMachineID = 11 }},
		"action of another account":  {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.Action.TargetToolAccountID = &other }},
		"action already finished":    {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.Action.State = ActionStateDone }},
		"action of another kind":     {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.Action.Type = ActionTypeSessionTerminate }},
		"launch with another tool":   {apiv3.CredentialLeaseLaunch, func(f *CredentialLeaseFacts) { f.Request.Tool = "codex" }},
		"probe of another account":   {apiv3.CredentialLeaseProbe, func(f *CredentialLeaseFacts) { f.Action.TargetToolAccountID = &other }},
		"session of another machine": {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Session.MachineID = 11 }},
		"session of another account": {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Session.ToolAccountID = &other }},
		"session ended":              {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Session.EndedAt = &now }},
		"wake of another tool":       {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Request.Tool = "codex" }},
		"tool without injection":     {apiv3.CredentialLeaseWake, func(f *CredentialLeaseFacts) { f.Installations[0].Capabilities = []byte(`{}`) }},
	} {
		facts := leaseFacts(t, tc.purpose)
		tc.change(&facts)
		if ref := CheckCredentialLease(facts); ref == nil || ref.HTTPStatus() != http.StatusConflict {
			t.Errorf("%s = %v, want a 409", name, ref)
		}
	}
}

func TestCredentialLeaseRequestNamesItsWork(t *testing.T) {
	for name, request := range map[string]apiv3.CredentialLeaseRequest{
		"no purpose":        {},
		"unknown purpose":   {Purpose: "read"},
		"launch, no action": {Purpose: apiv3.CredentialLeaseLaunch, Tool: "pi"},
		"launch, no tool":   {Purpose: apiv3.CredentialLeaseLaunch, ActionID: 1},
		"wake, no session":  {Purpose: apiv3.CredentialLeaseWake, Tool: "pi"},
		"probe, no action":  {Purpose: apiv3.CredentialLeaseProbe},
	} {
		if ref := CheckCredentialLeaseRequest(request); ref == nil || ref.HTTPStatus() != http.StatusUnprocessableEntity {
			t.Errorf("%s = %v, want a 422", name, ref)
		}
	}
	if ref := CheckCredentialLeaseRequest(apiv3.CredentialLeaseRequest{Purpose: apiv3.CredentialLeaseQuotaRead}); ref != nil {
		t.Errorf("quota reading = %v", ref)
	}
}
