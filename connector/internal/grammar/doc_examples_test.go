package grammar

import (
	"strings"
	"testing"
)

// splitShellWords splits a command line the way a shell would for the
// double-quoted arguments used in the help examples.
func splitShellWords(line string) []string {
	var out []string
	var cur strings.Builder
	inQuotes, started := false, false
	for _, r := range line {
		switch {
		case r == '"':
			inQuotes = !inQuotes
			started = true
		case r == ' ' && !inQuotes:
			if started {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		out = append(out, cur.String())
	}
	return out
}

// Every command line of the `doc` help example parses with the grammar: the
// examples cannot name a command, a flag or a form that does not exist.
func TestDocHelpExamplesParse(t *testing.T) {
	g := testGrammar(t)
	help, err := g.Help("doc")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, line := range strings.Split(help, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "odea doc add ") && !strings.HasPrefix(trimmed, "odea doc new ") {
			continue
		}
		if i := strings.Index(trimmed, "<<"); i >= 0 {
			trimmed = strings.TrimSpace(trimmed[:i])
		}
		argv := splitShellWords(trimmed)[1:]
		if _, err := g.Parse(argv); err != nil {
			t.Errorf("example %q does not parse: %v", trimmed, err)
		}
		checked++
	}
	if checked < 4 {
		t.Fatalf("only %d examples checked in the help:\n%s", checked, help)
	}
}
