package domain

import (
	"testing"

	"odea/shared/apiv3"
)

func historyIntPtr(v int) *int { return &v }

func historyStrPtr(v string) *string { return &v }

func TestDeckHistoryOutcomeFollowsTheDocumentAnsweredRule(t *testing.T) {
	cases := []struct {
		name string
		f    DeckHistoryFacts
		want apiv3.ForYouHistoryOutcome
	}{
		{"reviewed and answered", DeckHistoryFacts{State: "reviewed", Round: 1, AnsweredRound: historyIntPtr(1)}, apiv3.ForYouHistoryOutcomeAnswered},
		{"reviewed, not answered", DeckHistoryFacts{State: "reviewed", Round: 1}, apiv3.ForYouHistoryOutcomeSeen},
		{"ready with an answer left, thread closed", DeckHistoryFacts{State: "ready", Round: 1, AnsweredRound: historyIntPtr(1), ThreadState: "closed"}, apiv3.ForYouHistoryOutcomeExpired},
		{"ready with an answer left, thread open", DeckHistoryFacts{State: "ready", Round: 1, AnsweredRound: historyIntPtr(1), ThreadState: "open"}, apiv3.ForYouHistoryOutcomeSeen},
		{"draft round 1 with an answer left, filed", DeckHistoryFacts{State: "draft", Round: 1, AnsweredRound: historyIntPtr(1), Filed: true}, apiv3.ForYouHistoryOutcomeSeen},
		{"draft round 2 answering round 1", DeckHistoryFacts{State: "draft", Round: 2, AnsweredRound: historyIntPtr(1)}, apiv3.ForYouHistoryOutcomeAnswered},
		{"draft round 2 without answer", DeckHistoryFacts{State: "draft", Round: 2, ThreadState: "closed"}, apiv3.ForYouHistoryOutcomeExpired},
		{"reviewed, thread closed, not filed", DeckHistoryFacts{State: "reviewed", Round: 1, ThreadState: "closed"}, apiv3.ForYouHistoryOutcomeSeen},
		{"legacy closed thread name", DeckHistoryFacts{State: "ready", Round: 1, ThreadState: "ferme"}, apiv3.ForYouHistoryOutcomeExpired},
	}
	for _, tc := range cases {
		if got := DeckHistoryOutcomeOf(tc.f); got != tc.want {
			t.Errorf("%s: outcome = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDeckHistoryDecidedByMe(t *testing.T) {
	if !DeckHistoryDecidedByMe(DeckHistoryFacts{State: "ready", Round: 1, Filed: true}) {
		t.Error("a filed deck is decided by its reader")
	}
	answered := DeckHistoryFacts{State: "reviewed", Round: 1, AnsweredRound: historyIntPtr(1), ReadAnsweredRound: historyIntPtr(1)}
	if !DeckHistoryDecidedByMe(answered) {
		t.Error("an answer by the reader to the version it reads is theirs")
	}
	stale := answered
	stale.ReadAnsweredRound = historyIntPtr(0)
	if DeckHistoryDecidedByMe(stale) {
		t.Error("an answer to another version is not the reader's decision")
	}
	notAnswered := DeckHistoryFacts{State: "ready", Round: 1, AnsweredRound: historyIntPtr(1), ReadAnsweredRound: historyIntPtr(1)}
	if DeckHistoryDecidedByMe(notAnswered) {
		t.Error("a deck that does not read as answered is not decided by its reader")
	}
}

func TestDeckHistoryCountsTheDocumentDecisions(t *testing.T) {
	stored := []byte(`[{"key":"approved","label":"Approve"},{"key":"rejected","label":"Reject"}]`)
	taken := historyStrPtr("approved")
	blocks := []Block{
		{Type: "text", Status: taken, Content: historyStrPtr("Decision"), Choices: ParseDeckChoices(stored)},
		{Type: "text", Status: historyStrPtr("to_review"), Content: historyStrPtr("Second"), Choices: ParseDeckChoices(stored)},
		{Type: "text", Content: historyStrPtr("# Part one"), Choices: BlockChoices("text", historyStrPtr("# Part one"), nil, "decide", nil)},
		{Type: "text", Status: historyStrPtr("seen"), Content: historyStrPtr("Info"), Choices: ParseDeckChoices([]byte(`[]`))},
		{Type: "section", Content: historyStrPtr("Section")},
		{Type: "text", Status: taken, Content: historyStrPtr("Child"), Choices: ParseDeckChoices(stored), PanelID: new(int64)},
	}
	if total, decided := DeckHistoryCountsOf(blocks); total != 2 || decided != 1 {
		t.Errorf("counts = %d/%d, want total 2 and decided 1", total, decided)
	}
	if total, decided := DeckHistoryCountsOf(nil); total != 0 || decided != 0 {
		t.Errorf("no block: counts = %d/%d, want 0/0", total, decided)
	}
}
