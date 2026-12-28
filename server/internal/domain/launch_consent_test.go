package domain

import (
	"errors"
	"testing"
	"time"

	"odea/shared/apiv3"
)

const awaitingConsentCaps = `{"launch_consent":{"kind":"unprompted_actions","state":"required"}}`

func TestInstallationAwaitsConsent(t *testing.T) {
	t.Parallel()
	for caps, want := range map[string]bool{
		awaitingConsentCaps: true,
		`{"launch_consent":{"kind":"unprompted_actions","state":"given"}}`: false,
		`{}`:                            false,
		``:                              false,
		`{"launch_consent":"required"}`: false,
	} {
		inst := Installation{Tool: "t", Capabilities: []byte(caps)}
		if got := InstallationAwaitsConsent(inst); got != want {
			t.Errorf("InstallationAwaitsConsent(%s) = %v, want %v", caps, got, want)
		}
	}
	typedRequired := &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: apiv3.LaunchConsentRequired}
	typedGiven := &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: apiv3.LaunchConsentGiven}
	if !InstallationAwaitsConsent(Installation{Tool: "t", LaunchConsent: typedRequired}) {
		t.Error("typed required launch consent must await consent")
	}
	if InstallationAwaitsConsent(Installation{Tool: "t", LaunchConsent: typedGiven, Capabilities: []byte(awaitingConsentCaps)}) {
		t.Error("typed given launch consent must override stale capabilities JSON")
	}
}

func TestConsentRequiredRefusalTellsEachActorWhoCanGiveIt(t *testing.T) {
	t.Parallel()
	agent := ConsentRequiredRefusal(ActorSession, "box", "t")
	human := ConsentRequiredRefusal(ActorOperator, "box", "t")
	if !errors.Is(agent, ErrForbidden) || !errors.Is(human, ErrConflict) {
		t.Fatalf("agent = %v, human = %v; want forbidden and conflict", agent, human)
	}
	for _, ref := range []*Refusal{agent, human} {
		if ref.Code != apiv3.CodeToolConsentRequired || ref.Details["tool"] != "t" || ref.Details["machine"] != "box" {
			t.Errorf("refusal = %+v", ref)
		}
	}
}

func TestCheckGenericActionTypeKeepsTheConsentOut(t *testing.T) {
	t.Parallel()
	if err := CheckGenericActionType(apiv3.ActionLaunchConsentGive); !errors.Is(err, ErrForbidden) {
		t.Fatalf("consent type: %v, want forbidden", err)
	}
	if err := CheckGenericActionType(ActionTypeSessionSpawn); err != nil {
		t.Fatalf("spawn type: %v", err)
	}
}

func TestLaunchConsentRequestOf(t *testing.T) {
	t.Parallel()
	finished := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	before, after := finished.Add(-time.Minute), finished.Add(time.Minute)
	pending := apiv3.LaunchConsentRequestPending
	failed := apiv3.LaunchConsentRequestFailed
	cases := []struct {
		name     string
		state    string
		measured *time.Time
		result   string
		want     apiv3.LaunchConsentRequestState
		reason   string
	}{
		{"not taken yet", ActionStateRequested, &before, "", pending, ""},
		{"being done", ActionStateInProgress, &before, "", pending, ""},
		{"done, not declared back", ActionStateDone, &before, "", pending, ""},
		{"done, declared since and still awaited", ActionStateDone, &after, "", "", ""},
		{"failed", ActionStateFailed, &before, `{"detail":"invalid settings"}`, failed, "invalid settings"},
		{"rejected", ActionStateRejected, &before, `{"error":"excluded"}`, failed, "excluded"},
		{"cancelled", ActionStateCancelled, &before, "", "", ""},
	}
	for _, tc := range cases {
		got := LaunchConsentRequestOf(7, tc.state, &finished, tc.measured, []byte(tc.result))
		if tc.want == "" {
			if got != nil {
				t.Errorf("%s: %+v, want none", tc.name, got)
			}
			continue
		}
		if got == nil || got.State != tc.want || got.Reason != tc.reason || got.ActionID != 7 {
			t.Errorf("%s: %+v, want %s %q", tc.name, got, tc.want, tc.reason)
		}
	}
}
