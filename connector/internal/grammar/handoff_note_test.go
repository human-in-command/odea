package grammar

import (
	"strings"
	"testing"
)

// A handoff copies no thread content to the successor: the help of the note says
// what the successor gets and where it reads the rest.
func TestHandoffNoteHelpSaysWhatTheSuccessorGets(t *testing.T) {
	example := testGrammar(t).Command("handoff-note").Example
	for _, want := range []string{
		"the list of your open threads",
		"your relay reads their content from Odea",
	} {
		if !strings.Contains(example, want) {
			t.Errorf("the handoff-note help does not say %q", want)
		}
	}
	if strings.Contains(example, "inventory") {
		t.Error("the handoff-note help still promises an inventory attached to the relay")
	}
}
