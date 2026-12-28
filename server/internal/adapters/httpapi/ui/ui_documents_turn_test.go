package ui

import (
	"testing"

	"odea/server/internal/domain"
)

// A deck is in "To decide" only while its turn is the human's: a deck the human answered
// (turn agent or none) leaves it, whatever its nature.
func TestToDecideFollowsTheTurnNotTheNature(t *testing.T) {
	waitingHuman := DeckInboxItem{row: DeckInboxRow{ID: 1, Nature: "decide", Audience: "human"}, toReview: 1, turn: domain.DeckTurnHuman, reader: domain.DeckReader{Inbox: "open", State: domain.DeckReaderToAnswer}}
	answered := DeckInboxItem{row: DeckInboxRow{ID: 2, Nature: "decide", Audience: "human"}, toReview: 1, reader: domain.DeckReader{Inbox: "open"}, turn: domain.DeckTurnAgent}
	noTurn := DeckInboxItem{row: DeckInboxRow{ID: 3, Nature: "decide", Audience: "human"}, toReview: 1, reader: domain.DeckReader{Inbox: "open"}, turn: domain.DeckTurnNone}

	if !keepDeckView(waitingHuman, "to_decide") {
		t.Fatalf("a deck whose turn is the human's must be in To decide")
	}
	if keepDeckView(answered, "to_decide") || keepDeckView(noTurn, "to_decide") {
		t.Fatalf("a deck the human answered must leave To decide")
	}
	if !keepDeckFilters(waitingHuman, scopeTestNow, true, false, false, nil) {
		t.Fatalf("to_decide filter must keep a deck whose turn is the human's")
	}
	if keepDeckFilters(answered, scopeTestNow, true, false, false, nil) {
		t.Fatalf("to_decide filter must drop a deck answered by the human")
	}
}

// For me includes the decks waiting for the human, and those come first.
func TestForMeListsHumanTurnFirst(t *testing.T) {
	reading := DeckInboxItem{row: DeckInboxRow{ID: 10, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Inbox: "open"}, turn: domain.DeckTurnNone}
	decision := DeckInboxItem{row: DeckInboxRow{ID: 11, Nature: "decide", Audience: "human"}, turn: domain.DeckTurnHuman, reader: domain.DeckReader{Inbox: "open", State: domain.DeckReaderToAnswer}}
	agentTurn := DeckInboxItem{row: DeckInboxRow{ID: 12, Nature: "read", Audience: "human"}, reader: domain.DeckReader{Inbox: "open"}, turn: domain.DeckTurnAgent}

	if !keepDeckView(decision, "for_me") {
		t.Fatalf("a decision waiting for the human must be in For me")
	}
	if keepDeckView(DeckInboxItem{row: DeckInboxRow{ID: 13, Nature: "decide", Audience: "human"}, reader: domain.DeckReader{Inbox: "open"}, turn: domain.DeckTurnNone}, "for_me") {
		t.Fatalf("a decision the human does not owe must stay out of For me")
	}

	items := []DeckInboxItem{reading, agentTurn, decision}
	toAnswerFirst(items)
	if items[0].row.ID != 11 {
		t.Fatalf("first item = %d, want the decision waiting for the human (11)", items[0].row.ID)
	}
	if items[1].row.ID != 10 || items[2].row.ID != 12 {
		t.Fatalf("the other items must keep their order: got %d, %d", items[1].row.ID, items[2].row.ID)
	}
}

func TestDeckTurnDefaultsToNoneOnTheWire(t *testing.T) {
	if got := turnOrNone(""); got != domain.DeckTurnNone {
		t.Fatalf("turnOrNone(\"\") = %q, want %q", got, domain.DeckTurnNone)
	}
	if got := turnOrNone(domain.DeckTurnHuman); got != domain.DeckTurnHuman {
		t.Fatalf("turnOrNone(human) = %q, want human", got)
	}
}

func TestAnsweredDeckLeavesTheWaitingListsAndShowsAmongTheFiled(t *testing.T) {
	two := 2
	for name, nature := range map[string]string{"deck": "decide", "document": "read"} {
		sent := DeckInboxItem{row: DeckInboxRow{ID: 1, Nature: nature, Audience: "human", DeckState: "reviewed", Round: 2, AnsweredRound: &two}, turn: domain.DeckTurnAgent, reader: domain.DeckReader{Inbox: "open", State: domain.DeckReaderAnswered}}
		for view, want := range map[string]bool{"for_me": false, "to_decide": false, "filed": true, "all": true} {
			if got := keepDeckView(sent, view); got != want {
				t.Errorf("answered %s in %s: %v", name, view, got)
			}
		}
		unanswered := sent
		unanswered.row.AnsweredRound = nil
		unanswered.reader = domain.DeckReader{State: domain.DeckReaderToRead}
		if keepDeckView(unanswered, "filed") {
			t.Errorf("unanswered %s listed as filed", name)
		}
	}
}
