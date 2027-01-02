package grammar

import (
	"strings"
	"testing"
)

func TestHelpHandoffAndSpawnSummaries(t *testing.T) {
	g := testGrammar(t)

	general, err := g.Help("")
	if err != nil {
		t.Fatalf("Help(\"\"): %v", err)
	}
	for _, want := range []string{
		"change a session's level, model, or tool",
		"use handoff to change your own session's level, model, or tool",
	} {
		if !strings.Contains(general, want) {
			t.Errorf("odea help does not contain %q", want)
		}
	}

	handoffHelp, err := g.Help("handoff")
	if err != nil {
		t.Fatalf("Help(\"handoff\"): %v", err)
	}
	handoffLines := strings.Split(handoffHelp, "\n")
	if len(handoffLines) < 2 {
		t.Fatalf("odea help handoff too short:\n%s", handoffHelp)
	}
	for _, want := range []string{"level", "model", "tool"} {
		if !strings.Contains(handoffLines[1], want) {
			t.Errorf("odea help handoff summary line %q missing %q", handoffLines[1], want)
		}
	}

	spawnHelp, err := g.Help("spawn")
	if err != nil {
		t.Fatalf("Help(\"spawn\"): %v", err)
	}
	spawnLines := strings.Split(spawnHelp, "\n")
	if len(spawnLines) < 2 {
		t.Fatalf("odea help spawn too short:\n%s", spawnHelp)
	}
	for _, want := range []string{"another session", "handoff"} {
		if !strings.Contains(spawnLines[1], want) {
			t.Errorf("odea help spawn summary line %q missing %q", spawnLines[1], want)
		}
	}
	if !strings.Contains(spawnHelp, "--seat <key>") {
		t.Errorf("odea help spawn missing --seat <key>:\n%s", spawnHelp)
	}
}
