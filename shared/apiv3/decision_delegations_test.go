package apiv3

import (
	"encoding/json"
	"testing"
)

func TestDecisionDelegationKindsAndStatuses(t *testing.T) {
	t.Parallel()

	kinds := AllDecisionDelegationKinds()
	if len(kinds) != 1 || kinds[0] != DecisionDelegationAcceptFreeTool {
		t.Fatalf("AllDecisionDelegationKinds() = %v", kinds)
	}
	if parsed, ok := ParseDecisionDelegationKind("  ACCEPT_FREE_TOOL "); !ok || parsed != DecisionDelegationAcceptFreeTool {
		t.Fatalf("ParseDecisionDelegationKind valid = (%q, %v)", parsed, ok)
	}
	if parsed, ok := ParseDecisionDelegationKind("accept_paid_tool"); ok || parsed != "" {
		t.Fatalf("ParseDecisionDelegationKind invalid = (%q, %v)", parsed, ok)
	}

	statuses := AllDecisionDelegationStatuses()
	if len(statuses) != 3 {
		t.Fatalf("AllDecisionDelegationStatuses() = %v", statuses)
	}
	for _, status := range statuses {
		if !status.Valid() {
			t.Fatalf("status %q must be valid", status)
		}
	}
	if DecisionDelegationStatus("revoked").Valid() {
		t.Fatal("unknown status must be invalid")
	}
}

func TestAcceptFreeToolResponseRoundTrip(t *testing.T) {
	t.Parallel()

	want := AcceptFreeToolResponse{
		MachineID:    12,
		Machine:      "workstation",
		Tool:         "tool-a",
		State:        ChoiceStateConfirmed,
		DecidedBy:    "worker@laptop#ab12c",
		DecidedAt:    "2026-12-30T04:15:00Z",
		DelegationID: 7,
	}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got AcceptFreeToolResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got != want {
		t.Fatalf("round-trip = %+v, want %+v", got, want)
	}
}
