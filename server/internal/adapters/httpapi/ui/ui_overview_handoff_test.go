package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/server/internal/domain"
)

func TestOverviewSessionHandoffWireForm(t *testing.T) {
	awaited, err := json.Marshal(OverviewSession{SessionID: 1, Handoff: domain.PulseHandoffOf(domain.HandoffStateNote)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(awaited), `"handoff":{"state":"handoff_note"}`) {
		t.Fatalf("awaited note: handoff missing from %s", awaited)
	}
	none, err := json.Marshal(OverviewSession{SessionID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(none), `"handoff":`) {
		t.Fatalf("no open handoff: key present in %s", none)
	}
}
