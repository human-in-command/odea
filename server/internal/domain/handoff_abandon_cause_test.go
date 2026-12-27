package domain

import "testing"

func TestHandoffAbandonCauseClosedList(t *testing.T) {
	want := []HandoffAbandonCause{
		"note_expired", "launch_refused", "launch_failed",
		"successor_not_declared", "session_ended", "sleep_cancelled", "other",
	}
	if len(AllHandoffAbandonCauses()) != len(want) {
		t.Fatalf("closed list has %d values, want %d", len(AllHandoffAbandonCauses()), len(want))
	}
	for i, c := range want {
		if AllHandoffAbandonCauses()[i] != c {
			t.Fatalf("value %d = %q, want %q", i, AllHandoffAbandonCauses()[i], c)
		}
		if !c.Valid() {
			t.Fatalf("%q must be valid", c)
		}
	}
	for _, bad := range []HandoffAbandonCause{"", "expired", "Note_Expired"} {
		if bad.Valid() {
			t.Fatalf("%q must not be valid", bad)
		}
	}
}

func TestHandoffAbandonCauseOfReadsUnknownAsOther(t *testing.T) {
	cases := map[string]HandoffAbandonCause{
		"":                HandoffAbandonOther,
		"not-a-cause":     HandoffAbandonOther,
		"session_ended":   HandoffAbandonSessionEnded,
		"sleep_cancelled": HandoffAbandonSleepCancelled,
	}
	for stored, want := range cases {
		if got := HandoffAbandonCauseOf(stored); got != want {
			t.Errorf("HandoffAbandonCauseOf(%q) = %q, want %q", stored, got, want)
		}
	}
}

func TestLaunchAbandonCauseSeparatesRefusalFromFailure(t *testing.T) {
	if got := LaunchAbandonCause(ActionStateRejected); got != HandoffAbandonLaunchRefused {
		t.Errorf("rejected launch = %q, want launch_refused", got)
	}
	for _, state := range []string{ActionStateFailed, ActionStateCancelled, "expired"} {
		if got := LaunchAbandonCause(state); got != HandoffAbandonLaunchFailed {
			t.Errorf("launch in state %q = %q, want launch_failed", state, got)
		}
	}
}
