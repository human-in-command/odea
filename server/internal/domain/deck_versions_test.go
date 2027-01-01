package domain

import "testing"

func TestAuthorChangeOpensVersion(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		state DeckState
		seen  DeckVersionOpened
		want  bool
	}{
		{"delivered and never opened: at once", DeckStateReady, DeckVersionOpened{}, false},
		{"visited", DeckStateReady, DeckVersionOpened{Read: true}, true},
		{"a choice set", DeckStateReady, DeckVersionOpened{HasChoice: true}, true},
		{"commented", DeckStateReady, DeckVersionOpened{HasHumanRem: true}, true},
		{"a deck for agents is never in hand", DeckStateReady, DeckVersionOpened{ForAgents: true, Read: true}, false},
		{"answered", DeckStateReviewed, DeckVersionOpened{}, true},
		{"already a draft", DeckStateDraft, DeckVersionOpened{Read: true}, false},
	}
	for _, tc := range cases {
		if got := AuthorChangeOpensVersion(tc.state, tc.seen.Opened()); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestReaderVersionGestures(t *testing.T) {
	t.Parallel()
	named := func(n int) *int { return &n }
	for _, tc := range []struct {
		name  string
		named *int
		want  int
	}{{"none named", nil, 2}, {"an earlier one", named(1), 1}, {"never ahead of the reader", named(3), 2}} {
		if got := ReaderRound("draft", 3, tc.named); got != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
	if GestureMovesDeck("ready", 3, 2) {
		t.Error("answering or filing version 2 must not touch version 3, delivered")
	}
	if !GestureMovesDeck("draft", 3, 2) {
		t.Error("version 2 is still the one read while 3 is a draft")
	}
}

func TestTheNoteOfASendNamesADraftAndTheRealCommand(t *testing.T) {
	t.Parallel()
	want := "Answered on version 1. Version 2 is a draft not sent yet; once all your changes are in: `odea doc ready 3 4`."
	if got := DeckSendNote(3, 4, 1, 2, true); got != want {
		t.Errorf("note = %q", got)
	}
}

func TestRefuseOlderVersion(t *testing.T) {
	older, current := 1, 2
	if RefuseOlderVersion("ready", 2, &older) == nil {
		t.Error("an older version is accepted")
	}
	for _, err := range []error{RefuseOlderVersion("ready", 2, &current), RefuseOlderVersion("draft", 2, &older), RefuseOlderVersion("ready", 2, nil)} {
		if err != nil {
			t.Errorf("refused: %v", err)
		}
	}
}
