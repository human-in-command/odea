package domain

import (
	"strings"
	"testing"
)

func TestTheFilingSignalKeepsItsNoteInALongLine(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("A long title or subject ", 20)
	note := DeckFiledNote(123456, 1, 2, true, 3)
	tally := "12 yes, 7 no, 3 to redo"
	for _, line := range []string{
		LineDeckDone("bob", 987654, long, 123456, long, &tally, note),
		LineDeckFiledUnanswered("bob", 987654, long, 123456, long, 12, note),
	} {
		if len(line) > BreadcrumbLineMax || !strings.Contains(line, "on v1, v2 in draft") || !strings.Contains(line, "odea read 123456") {
			t.Errorf("%d bytes: %q", len(line), line)
		}
	}
}
