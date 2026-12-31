package domain

import (
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestCredentialProbeDue(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	recent, old := now.Add(-time.Minute), now.Add(-time.Hour)
	for name, tc := range map[string]struct {
		state CredentialState
		last  *time.Time
		want  bool
	}{
		"new key":                  {CredentialStateUnverified, nil, true},
		"new key just asked":       {CredentialStateUnverified, &recent, false},
		"new key still unanswered": {CredentialStateUnverified, &old, true},
		"valid key":                {CredentialStateValid, nil, false},
		"refused key":              {CredentialStateRevokedByProvider, nil, false},
		"exhausted a minute ago":   {CredentialStateExhausted, &recent, false},
		"exhausted since an hour":  {CredentialStateExhausted, &old, true},
		"exhausted by a turn only": {CredentialStateExhausted, nil, true},
	} {
		if got := CredentialProbeDue(tc.state, tc.last, now); got != tc.want {
			t.Errorf("%s = %v, want %v", name, got, tc.want)
		}
	}
}

func TestCredentialProbeMachineIsAllowedAndOnline(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	seen := func(ago time.Duration) *time.Time { at := now.Add(-ago); return &at }
	acc := ToolAccount{
		ID: 30, Key: "google:odea:1", AccessMode: AccessModeAPIKey,
		CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: CredentialStateUnverified,
	}
	machines := []MachineLastSeen{
		{ID: 1, Name: "older", SeenAt: seen(time.Minute)},
		{ID: 2, Name: "latest", SeenAt: seen(time.Second)},
		{ID: 3, Name: "offline", SeenAt: seen(time.Hour)},
		{ID: 4, Name: "never"},
	}
	if got, ok := CredentialProbeMachine(acc, machines, nil, now); !ok || got.ID != 2 {
		t.Fatalf("machine = %+v, %v, want the latest", got, ok)
	}
	excluded := map[int64][]InventoryChoice{2: {{Kind: "tool_account", Key: acc.Key, State: "excluded"}}}
	if got, ok := CredentialProbeMachine(acc, machines, excluded, now); !ok || got.ID != 1 {
		t.Fatalf("machine = %+v, %v, want the allowed one", got, ok)
	}
	if _, ok := CredentialProbeMachine(acc, machines[2:], nil, now); ok {
		t.Error("an offline machine is asked")
	}
	acc.Suspended = true
	if _, ok := CredentialProbeMachine(acc, machines, nil, now); ok {
		t.Error("a suspended account is probed")
	}
}

func TestCredentialStateFollowsWhatTheProviderSays(t *testing.T) {
	for status, want := range map[apiv3.CredentialProbeStatus]CredentialState{
		apiv3.CredentialProbeValid: CredentialStateValid, apiv3.CredentialProbeRefused: CredentialStateRevokedByProvider,
		apiv3.CredentialProbeExhausted: CredentialStateExhausted, apiv3.CredentialProbeTransientError: "",
	} {
		if got, said := CredentialStateAfterProbe(status); got != want || said != (want != "") {
			t.Errorf("probe %s = %q, %v", status, got, said)
		}
	}
	for kind, want := range map[apiv3.TurnFailureKind]CredentialState{
		apiv3.TurnFailureCredential: CredentialStateRevokedByProvider, apiv3.TurnFailureQuota: CredentialStateExhausted,
		apiv3.TurnFailureNetwork: "", apiv3.TurnFailureOther: "",
	} {
		if got, said := CredentialStateAfterTurnFailure(kind); got != want || said != (want != "") {
			t.Errorf("turn %s = %q, %v", kind, got, said)
		}
	}
}
