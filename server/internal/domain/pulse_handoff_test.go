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
