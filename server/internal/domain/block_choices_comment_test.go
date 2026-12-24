package domain

import (
	"testing"
	"time"
)

func TestDeckFeedbackCommentOf(t *testing.T) {
	t.Parallel()
	open, made := "to_review", "keep"
	gone := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	panel := func(status *string) Block { return Block{Type: "text", Choices: DefaultDeckChoices(), Status: status} }
	dropped := panel(&made)
	dropped.ArchivedAt = &gone
	for _, c := range []struct {
		name string
		deck Deck
		want DeckFeedbackComment
	}{
		{"no choice made", Deck{Nature: "decide", Blocks: []Block{panel(&open), panel(nil), dropped}}, DeckFeedbackCommentRead},
		{"one choice made", Deck{Nature: "decide", Blocks: []Block{panel(&open), panel(&made)}}, DeckFeedbackCommentDecided},
		{"a document to read", Deck{Nature: "read", Blocks: []Block{{Type: "text"}}}, DeckFeedbackCommentRead},
	} {
		if got := DeckFeedbackCommentOf(c.deck); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
