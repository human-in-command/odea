package main

import (
	"encoding/json"
	"testing"

	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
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

func TestUnreadableSignalCarriesNothingTyped(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"read", "5", "--s3cr3t=hunter2"}, `{"command":"read","reason":"unknown_option","hints":null}`},
		{[]string{"read", "hunter2"}, `{"command":"read","reason":"not_an_integer","name":"thread","hints":null}`},
		{[]string{"s3cr3t"}, `{"command":"","reason":"unknown_command","hints":null}`},
	} {
		_, why := g.Parse(c.argv)
		got, err := json.Marshal(unreadableSignal(g, c.argv, why))
		if err != nil || string(got) != c.want {
			t.Errorf("%v: %s, %v", c.argv, got, err)
		}
	}
}

func TestMissingTextIsItsOwnReason(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	_, why := readText(g, g.Command("write"), nil, grammar.Args{})
	got := unreadableSignal(g, []string{"write", "5"}, why)
	if got.Command != "write" || got.Reason != apiv3.UsageTextMissing || got.Name != "" {
		t.Fatalf("got %+v", got)
	}
}
