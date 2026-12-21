package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestYesViewAndDeclarationPresence(t *testing.T) {
	minimal := Yes{Via: "transcript", Reliability: Observed}.View()
	b, err := json.Marshal(minimal)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, `"precision"`) || strings.Contains(s, `"modes"`) {
		t.Fatalf("empty precision/modes must be omitted, got %s", s)
	}

	full := Yes{
		Via:         "cli",
		Reliability: Observed,
		Detail:      "with detail",
		Modes:       []string{ModeKey, ModePID},
	}.View()
	b, err = json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	s = string(b)
	if !strings.Contains(s, `"precision":"with detail"`) || !strings.Contains(s, `"modes":["key","pid"]`) {
		t.Fatalf("expected precision and modes in %s", s)
	}

	decl := ToDeclaration(map[string]State{
		"odea/session.terminate": Yes{Via: "cli", Reliability: Observed, Modes: []string{ModeKey}},
		"odea/session.compact":   No{Reason: "unsupported"},
	})
	if len(decl.Present) != 1 || decl.Present["odea/session.terminate"].Via != "cli" {
		t.Fatalf("unexpected declaration present: %+v", decl.Present)
	}
	if decl.Missing["odea/session.compact"] != "unsupported" {
		t.Fatalf("unexpected declaration missing: %+v", decl.Missing)
	}
}
