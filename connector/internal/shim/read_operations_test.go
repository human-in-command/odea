package shim

import (
	"testing"

	"odea/connector/internal/grammar"
)

// The operation comes from the grammar's analysis, not from the first word: an option value equal to `lire` is not a read.
func TestSubagentReadOperations(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	written := func(argv []string, name string) bool { return g.Writing(name, argv) }
	for _, c := range []struct {
		cmd     string
		refused bool
	}{
		{"odea travail liste 88", false},
		{"odea travail lire 88 7 --archives", false},
		{"odea --json travail lire 88 7", false},
		{"odea bloc lire 88 412", false},
		{"odea bloc lire 88 412 --versions", false},
		{"odea -s ab12 bloc lire 88 412", false},
		{"odea travail ouvrir 88 --titre Plan", true},
		{"odea bloc ajouter 88 7 <<'FIN'\ntexte\nFIN", true},
		{"odea bloc modifier 88 412 --version 3 --legende lire", true},
		{"odea bloc --legende lire modifier 88 412 --version 3", true},
		{"odea bloc archiver 88 412 --version 3", true},
		{"odea bloc remarque 88 412 <<'FIN'\nflou\nFIN", true},
		{"odea accept-tool tool-b --machine box", true},
		{"odea bloc lire", true}, // unreadable: fail closed, like a write
		{"odea fil 88", false},
		{"odea message 335624", false},
		{"odea structure", false},
		{"odea structure 5 --json", false},
		{"odea structure \"Night edit\" --version 3", false},
		{"odea structure new --file plan.json", true},
		{"odea structure edit 5 --version 3 --reason why --file plan.json", true},
		{"odea structure validate 5 --version 3 --reason why", true},
		{"odea structure install 5 --version 3 --name Shop", true},
		{"odea ecrire 88 <<'FIN'\nx\nFIN", true},
	} {
		in := subagentInput{AgentID: "a1", ToolName: "Bash", ToolInput: subagentToolInput{Command: c.cmd}}
		if got := subagentRefusal(in, written) != ""; got != c.refused {
			t.Errorf("%q : refusé %v, attendu %v", c.cmd, got, c.refused)
		}
	}
}
