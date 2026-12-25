package domain

import (
	"strings"
	"testing"
)

func TestTheFilingSignalKeepsItsNoteInALongLine(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("A long title or subject ", 20)
	note := DeckFiledNote(1234567890, 1, 2, true, 13)
	tally := strings.Repeat("7 kept, ", 10)
	for _, line := range []string{
		LineDeckDone("bob", 987654, long, 1234567890, long, &tally, note),
		LineDeckFiledUnanswered("bob", 987654, long, 1234567890, long, 12, note),
	} {
		if len(line) > BreadcrumbLineMax || !strings.Contains(line, "on v1, v2 in draft") || !strings.Contains(line, "13 older choice(s): odea read 1234567890 — odea deck read 1234567890 987654") {
			t.Errorf("%d bytes: %q", len(line), line)
		}
	}
}
