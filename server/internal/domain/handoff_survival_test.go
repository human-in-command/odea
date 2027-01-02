package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func TestHandoffSurvivesSessionEnd(t *testing.T) {
	want := map[apiv3.SessionEndReason]bool{
		apiv3.SessionEndStopRequested: false,
		apiv3.SessionEndHandoff:       false,
		apiv3.SessionEndHibernated:    false,
		apiv3.SessionEndSessionLeft:   true,
		apiv3.SessionEndFailed:        true,
		apiv3.SessionEndExpired:       true,
		apiv3.SessionEndTokenRevoked:  false,
		apiv3.SessionEndDetached:      true,
		apiv3.SessionEndRestarted:     false,
	}
	for _, reason := range apiv3.AllSessionEndReasons() {
		expected, listed := want[reason]
		if !listed {
			t.Fatalf("missing expectation for session end reason %q", reason)
		}
		if got := HandoffSurvivesSessionEnd(reason); got != expected {
			t.Errorf("HandoffSurvivesSessionEnd(%q) = %v, want %v", reason, got, expected)
		}
	}
	if HandoffSurvivesSessionEnd("") || HandoffSurvivesSessionEnd("unknown") {
		t.Error("empty or unknown end reason must not survive")
	}
}
