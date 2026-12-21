package shim

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"odea/connector"
	"odea/connector/internal/grammar"
)

// The witnesses produced once by `agora-hook` (Python): the analysis of the
// Bash line and the refusal of a sub-agent's writes.
func TestWitnessesBeforeTool(t *testing.T) {
	b, err := os.ReadFile("testdata/temoins_python.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			Command     string     `json:"commande"`
			Invocations [][]string `json:"invocations"`
			NoAgent     bool       `json:"sans_agent"`
			Refusal     string     `json:"refus"`
		} `json:"cas"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	g, err := grammar.Load(poste.Grammaire)
	if err != nil {
		t.Fatal(err)
	}
	written := func(argv []string, n string) bool { return g.Writing(n, argv) }
	for _, c := range doc.Cases {
		inv := AgoraInvocations(c.Command, 0)
		if inv == nil {
			inv = [][]string{}
		}
		for i := range inv {
			if inv[i] == nil {
				inv[i] = []string{}
			}
		}
		if !reflect.DeepEqual(inv, c.Invocations) {
			t.Errorf("invocations %q\n go : %#v\n py : %#v", c.Command, inv, c.Invocations)
		}
		in := subagentInput{AgentID: "a1", ToolName: "Bash", ToolInput: subagentToolInput{Command: c.Command}}
		if c.NoAgent {
			in.AgentID = nil
		}
		if got := subagentRefusal(in, written); got != c.Refusal {
			t.Errorf("refus %q\n go : %q\n py : %q", c.Command, got, c.Refusal)
		}
	}
}
