package domain

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func terminationAsk() TerminationAsk {
	return TerminationAsk{
		RequesterOpen:          true,
		TargetSessionID:        100,
		TargetMachineID:        5,
		TargetOwnerUserID:      1,
		TargetOpen:             true,
		TargetLaunchRequesters: []int64{50},
	}
}

func TestCheckTerminationAsk(t *testing.T) {
	stranger := Actor{Kind: ActorSession, UserID: 1, SessionID: 999}
	cases := []struct {
		name  string
		actor Actor
		edit  func(*TerminationAsk)
		want  apiv3.RefusalCode
	}{
		{"a session that may not end it", stranger, nil, ""},
		{"the launcher ends it itself", Actor{Kind: ActorSession, UserID: 1, SessionID: 50}, func(a *TerminationAsk) { a.ActorLineage = []int64{50} }, apiv3.CodeTerminationAllowed},
		{"the session itself", Actor{Kind: ActorSession, UserID: 1, SessionID: 100}, nil, apiv3.CodeTerminationAllowed},
		{"another owner", Actor{Kind: ActorSession, UserID: 2, SessionID: 999}, nil, apiv3.CodeUnknownSession},
		{"an ended target", stranger, func(a *TerminationAsk) { a.TargetOpen = false }, apiv3.CodeSessionEnded},
		{"an ended requester", stranger, func(a *TerminationAsk) { a.RequesterOpen = false }, apiv3.CodeSessionRequired},
		{"a machine", Actor{Kind: ActorMachine, UserID: 1, MachineID: 6}, nil, apiv3.CodeSessionRequired},
		{"a person", Actor{Kind: ActorOperator, UserID: 1}, nil, apiv3.CodeSessionRequired},
	}
	for _, tc := range cases {
		ask := terminationAsk()
		if tc.edit != nil {
			tc.edit(&ask)
		}
		var got apiv3.RefusalCode
		if refusal := CheckTerminationAsk(tc.actor, ask); refusal != nil {
			got = refusal.Code
		}
		if got != tc.want {
			t.Errorf("%s: code = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCheckTerminationAnswerer(t *testing.T) {
	if CheckTerminationAnswerer(Actor{Kind: ActorOperator, UserID: 1}) != nil {
		t.Fatal("the signed-in person must answer")
	}
	for _, actor := range []Actor{
		{Kind: ActorSession, UserID: 1, SessionID: 3},
		{Kind: ActorMachine, UserID: 1, MachineID: 4},
		{Kind: ActorOperator},
	} {
		if CheckTerminationAnswerer(actor) == nil {
			t.Fatalf("%s must not answer", actor.Kind)
		}
	}
}

func TestCheckTerminationAnswer(t *testing.T) {
	for _, state := range apiv3.AllSessionTerminationRequestStates() {
		if got := CheckTerminationAnswer(state) == nil; got != (state == SessionTerminationRequestPending) {
			t.Errorf("%s answerable = %v", state, got)
		}
	}
}

func TestNormalizeTerminationRequestReason(t *testing.T) {
	if got, refusal := NormalizeTerminationRequestReason("  stuck  "); refusal != nil || got != "stuck" {
		t.Fatalf("got %q, %v", got, refusal)
	}
	for _, raw := range []string{"  ", strings.Repeat("é", SessionTerminationRequestReasonMaxRunes+1)} {
		if _, refusal := NormalizeTerminationRequestReason(raw); refusal == nil {
			t.Fatalf("%d bytes must be refused", len(raw))
		}
	}
}
