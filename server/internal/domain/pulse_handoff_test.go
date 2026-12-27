package domain

import "testing"

func TestPulseHandoffOf(t *testing.T) {
	if got := PulseHandoffOf(""); got != nil {
		t.Fatalf("no open handoff: got %+v, want nil", got)
	}
	got := PulseHandoffOf(HandoffStateNote)
	if got == nil || got.State != HandoffStateNote {
		t.Fatalf("awaited note: got %+v, want state %q", got, HandoffStateNote)
	}
}

func TestIsSessionHandingOver(t *testing.T) {
	cases := []struct {
		ended bool
		state HandoffState
		want  bool
	}{
		{false, HandoffStateNote, true},
		{false, HandoffStateLaunch, true},
		{true, HandoffStateNote, false},
		{true, HandoffStateLaunch, false},
		{false, HandoffStateHibernated, false},
		{false, HandoffStateDone, false},
		{false, HandoffStateAbandoned, false},
		{false, "", false},
	}
	for _, tc := range cases {
		if got := IsSessionHandingOver(tc.ended, tc.state); got != tc.want {
			t.Errorf("IsSessionHandingOver(%v, %q) = %v, want %v", tc.ended, tc.state, got, tc.want)
		}
	}
}
