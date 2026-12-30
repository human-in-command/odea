package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestSessionEndCardOf(t *testing.T) {
	cases := []struct {
		name      string
		request   SessionTerminationRequestState
		open      bool
		step      SessionEndStep
		wantState SessionEndCardState
		wantShown bool
	}{
		{"pending open", SessionTerminationRequestPending, true, SessionEndStepNone, SessionEndCardPending, true},
		{"pending ended", SessionTerminationRequestPending, false, SessionEndStepNone, "", false},
		{"approved requested", SessionTerminationRequestApproved, true, SessionEndStepRequested, SessionEndCardEnding, true},
		{"approved in progress", SessionTerminationRequestApproved, true, SessionEndStepInProgress, SessionEndCardEnding, true},
		{"approved done still open", SessionTerminationRequestApproved, true, SessionEndStepDone, SessionEndCardEnding, true},
		{"approved failed", SessionTerminationRequestApproved, true, SessionEndStepFailed, SessionEndCardStalled, true},
		{"approved rejected", SessionTerminationRequestApproved, true, SessionEndStepRejected, SessionEndCardStalled, true},
		{"approved cancelled", SessionTerminationRequestApproved, true, SessionEndStepCancelled, SessionEndCardStalled, true},
		{"approved without action", SessionTerminationRequestApproved, true, SessionEndStepNone, SessionEndCardStalled, true},
		{"approved ended elsewhere", SessionTerminationRequestApproved, false, SessionEndStepDone, "", false},
		{"refused", SessionTerminationRequestRefused, true, SessionEndStepNone, "", false},
		{"withdrawn", SessionTerminationRequestWithdrawn, true, SessionEndStepNone, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, shown := SessionEndCardOf(tc.request, tc.open, tc.step)
			if shown != tc.wantShown || state != tc.wantState {
				t.Fatalf("SessionEndCardOf = (%q, %v), want (%q, %v)", state, shown, tc.wantState, tc.wantShown)
			}
		})
	}
}

func TestSessionEndStepOf(t *testing.T) {
	cases := map[apiv3.ActionState]SessionEndStep{
		apiv3.ActionStateRequested:  SessionEndStepRequested,
		apiv3.ActionStateInProgress: SessionEndStepInProgress,
		apiv3.ActionStateDone:       SessionEndStepDone,
		apiv3.ActionStateFailed:     SessionEndStepFailed,
		apiv3.ActionStateRejected:   SessionEndStepRejected,
		apiv3.ActionStateCancelled:  SessionEndStepCancelled,
		"":                          SessionEndStepNone,
	}
	for state, want := range cases {
		if got := SessionEndStepOf(state); got != want {
			t.Fatalf("SessionEndStepOf(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestSessionEndNeedsAttention(t *testing.T) {
	cases := map[SessionEndCardState]bool{
		SessionEndCardPending: true,
		SessionEndCardStalled: true,
		SessionEndCardEnding:  false,
	}
	for state, want := range cases {
		if got := SessionEndNeedsAttention(state); got != want {
			t.Fatalf("SessionEndNeedsAttention(%q) = %v, want %v", state, got, want)
		}
	}
}
