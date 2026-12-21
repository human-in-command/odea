package main

import (
	"encoding/json"
	"testing"
)

func TestSocketSignalStructsJSON(t *testing.T) {
	emptyTurns, err := json.Marshal(turnsInFlightSignalPayload{})
	if err != nil || string(emptyTurns) != `{}` {
		t.Fatalf("empty turnsInFlightSignalPayload = %s, %v", emptyTurns, err)
	}
	emptySuspend, err := json.Marshal(suspendSignal{})
	if err != nil || string(emptySuspend) != `{}` {
		t.Fatalf("empty suspendSignal = %s, %v", emptySuspend, err)
	}
	emptyHints := map[string]string{}
	offWithHints, err := json.Marshal(offSignal{Hints: &emptyHints})
	if err != nil || string(offWithHints) != `{"hints":{}}` {
		t.Fatalf("offSignal with empty hints = %s, %v", offWithHints, err)
	}
	inc, err := json.Marshal(shimIncidentSignal{
		Kind:     "k",
		Severity: "s",
		Tool:     "claude",
		Message:  "m",
	})
	if err != nil || string(inc) != `{"kind":"k","severity":"s","tool":"claude","message":"m"}` {
		t.Fatalf("shimIncidentSignal = %s, %v", inc, err)
	}
	usage, err := json.Marshal(usageSignal{Command: "threads", Hints: map[string]string{"K": "V"}})
	if err != nil || string(usage) != `{"command":"threads","hints":{"K":"V"}}` {
		t.Fatalf("usageSignal = %s, %v", usage, err)
	}
}
