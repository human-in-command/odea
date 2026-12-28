package ui

import (
	"testing"

	"odea/server/internal/domain"
)

func TestCountDeckViewsNewOnlyCountsWhatIsInForMe(t *testing.T) {
	two := 2
	answered := DeckInboxItem{
		row:    DeckInboxRow{ID: 1, Nature: "decide", Audience: "human", DeckState: "reviewed", Round: 2, AnsweredRound: &two},
		turn:   domain.DeckTurnAgent,
		reader: domain.DeckReader{State: domain.DeckReaderAnswered},
	}
	if keepDeckView(answered, "for_me") {
		t.Fatalf("an answered deck must not be in For me")
	}

	c := countDeckViews([]DeckInboxItem{answered})
	if c.New != 0 || c.ForMe != 0 {
		t.Fatalf("answered unopened deck: counts.New = %d, counts.ForMe = %d, want 0 and 0", c.New, c.ForMe)
	}
}

func TestCountDeckViewsNewStaysWithinForMe(t *testing.T) {
	two := 2
	items := []DeckInboxItem{
		{row: DeckInboxRow{ID: 1, Nature: "decide", Audience: "human"}, turn: domain.DeckTurnHuman, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToAnswer, Unread: true}},
		{row: DeckInboxRow{ID: 2, Nature: "decide", Audience: "human", DeckState: "reviewed", Round: 2, AnsweredRound: &two}, turn: domain.DeckTurnAgent, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderAnswered}},
		{row: DeckInboxRow{ID: 3, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToRead, Unread: true}},
		{row: DeckInboxRow{ID: 4, Nature: "read", Audience: "agents"}, reader: domain.DeckReader{Inbox: "new", State: domain.DeckReaderToRead, Unread: true}},
	}

	c := countDeckViews(items)
	if c.New != 2 || c.ForMe != 2 {
		t.Fatalf("counts.New = %d, counts.ForMe = %d, want 2 and 2", c.New, c.ForMe)
	}
	if c.New > c.ForMe {
		t.Fatalf("counts.New = %d exceeds counts.ForMe = %d", c.New, c.ForMe)
	}
}
