package domain

import "testing"

func TestAnEarlierVersionKeepsTheStateAndCountsItsOwnChoices(t *testing.T) {
	t.Parallel()
	open := []Block{{Choices: DefaultDeckChoices()}, {Choices: DefaultDeckChoices()}}
	asked := DeckReader{State: DeckReaderToAnswer, Remaining: 1, Unread: true}.OnEarlierVersion(open)
	if want := (DeckReader{State: DeckReaderToAnswer, Remaining: 2, Unread: true}); asked != want {
		t.Errorf("asked: %+v, want %+v", asked, want)
	}
	answered := DeckReader{State: DeckReaderAnswered}.OnEarlierVersion(open)
	if answered != (DeckReader{State: DeckReaderAnswered}) {
		t.Errorf("answered: %+v", answered)
	}
}
