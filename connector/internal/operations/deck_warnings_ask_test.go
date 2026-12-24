package operations

import (
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestWarningLinesNameOdeaAskForQuestionsWithoutFile(t *testing.T) {
	lines := warningLines(nil, "42", "12", []apiv3.DeckWarning{
		{Code: apiv3.DeckWarningQuestionsWithoutFile, Message: "4 questions and no file: the human answers questions better one by one."},
	})
	if len(lines) != 2 {
		t.Fatalf("want the warning and one fix line, got %q", lines)
	}
	if !strings.HasPrefix(lines[1], "  instead: odea ask 42 --to <person>") {
		t.Fatalf("the fix must name odea ask on the thread: %q", lines[1])
	}
}

func TestWarningLinesNameOdeaDocReadyForAnsweredDraft(t *testing.T) {
	lines := warningLines(nil, "42", "12", []apiv3.DeckWarning{
		{Code: apiv3.DeckWarningNextVersionInDraft, Message: "The human has answered this version."},
	})
	if len(lines) != 2 {
		t.Fatalf("want the warning and one fix line, got %q", lines)
	}
	if lines[1] != "  once all your changes are in: odea doc ready 42 12" {
		t.Fatalf("the fix must name odea doc ready on the deck: %q", lines[1])
	}
}
