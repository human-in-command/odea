package domain

import (
	"strings"
	"testing"
)

func TestDeckAnswered(t *testing.T) {
	t.Parallel()
	two, one := 2, 1
	for _, c := range []struct {
		name  string
		state string
		round int
		at    *int
		want  bool
	}{
		{"answered", "reviewed", 2, &two, true},
		{"filed without answering", "reviewed", 2, nil, false},
		{"answered an earlier round", "reviewed", 2, &one, false},
		{"delivered again", "ready", 2, &two, false},
		{"the next version is in draft", "draft", 3, &two, true},
		{"draft of a version never answered", "draft", 3, &one, false},
		{"draft of the first version", "draft", 1, &one, false},
	} {
		if got := DeckAnswered(c.state, c.round, c.at); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestFiledUnansweredLine(t *testing.T) {
	t.Parallel()
	choices := DefaultDeckChoices()
	kept := "kept"
	panel := int64(1)
	blocks := []Block{{ID: 1, Type: "text", Choices: choices}, {ID: 2, Type: "text", Choices: choices, Status: &kept}, {ID: 3, Type: "text", PanelID: &panel}}
	line := LineDeckFiledUnanswered("alice", 7, "Plan", 345, "Subject", OpenChoices(blocks), "")
	if !strings.Contains(line, `alice filed "Plan" without answering (1 choice open). This is not an approval`) {
		t.Errorf("line: %s", line)
	}
	if got := LineDeckFiledUnanswered("alice", 7, "Plan", 345, "Subject", 0, ""); strings.Contains(got, "open)") {
		t.Errorf("no open choice: %s", got)
	}
}

func TestDeckWithUnsentRemarksOnlyAwaitsHumanSend(t *testing.T) {
	t.Parallel()
	open := "to_review"
	humanRemark := []BlockRemark{{Author: ActorIdentity{AgentType: "human"}, Body: "needs work"}}
	deck := Deck{
		Nature:   "decide",
		State:    string(DeckStateReady),
		Round:    1,
		Audience: "human",
		Blocks: []Block{
			{ID: 1, Type: "text", Choices: DefaultDeckChoices(), Status: &open, Remarks: humanRemark},
			{ID: 2, Type: "text", Choices: DefaultDeckChoices(), Status: &open, Remarks: humanRemark},
		},
	}
	if got := AwaitedDecisions(deck.Blocks); got != 0 {
		t.Fatalf("AwaitedDecisions = %d, want 0", got)
	}
	if DeckAnswered(deck.State, deck.Round, nil) {
		t.Fatal("unsent deck with remarks only must not be answered")
	}
	if got := DeckTurnOf(DeckTurnInputOf(deck, false)); got != DeckTurnHuman {
		t.Fatalf("DeckTurnOf = %q, want %q", got, DeckTurnHuman)
	}
	if got := DeckFeedbackCommentOf(deck); got != DeckFeedbackCommentRead {
		t.Fatalf("DeckFeedbackCommentOf = %q, want %q", got, DeckFeedbackCommentRead)
	}
}

func TestCarriesDeckAnswer(t *testing.T) {
	t.Parallel()
	for data, want := range map[string]bool{
		`{"feedback":true}`: true, `{"filed":true}`: false, ``: false, `x`: false,
	} {
		if got := CarriesDeckAnswer([]byte(data)); got != want {
			t.Errorf("%q: %v", data, got)
		}
	}
}
