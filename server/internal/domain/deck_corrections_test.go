package domain

import (
	"testing"
	"time"
)

func edit(blockID int64, version int, minute int, before, after string) HumanEdit {
	at := time.Date(2026, 1, 2, 10, minute, 0, 0, time.UTC)
	return HumanEdit{BlockID: blockID, Version: version, At: at, PreviousContent: &before, Content: &after, CurrentContent: &after}
}

func TestOneCorrectionPerBlockSinceTheLastAnswer(t *testing.T) {
	t.Parallel()
	sends := []DeckSend{{Round: 1, At: time.Date(2026, 1, 2, 10, 10, 0, 0, time.UTC)}}
	got := UnsentCorrections([]HumanEdit{
		edit(1, 2, 5, "sent", "already told"),
		edit(1, 3, 20, "already told", "first"),
		edit(1, 4, 21, "first", "second"),
		edit(2, 2, 22, "a", "b"),
	}, sends)
	if len(got) != 2 || got[0].FromVersion != 2 || got[0].ToVersion != 4 || *got[0].Content != "already told" || got[1].BlockID != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestATextPutBackIsNoCorrection(t *testing.T) {
	t.Parallel()
	got := UnsentCorrections([]HumanEdit{edit(1, 2, 1, "a", "b"), edit(1, 3, 2, "b", "a")}, nil)
	if len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAnAuthorEditInBetweenMovesTheBaseToTheirText(t *testing.T) {
	t.Parallel()
	got := UnsentCorrections([]HumanEdit{edit(1, 2, 1, "a", "b"), edit(1, 4, 2, "rewritten", "fixed")}, nil)
	if len(got) != 1 || got[0].FromVersion != 3 || *got[0].Content != "rewritten" || got[0].Rewritten {
		t.Errorf("got %+v", got)
	}
}

func TestATextChangedSinceIsMarkedRewritten(t *testing.T) {
	t.Parallel()
	later := "by the author"
	changed := edit(1, 2, 1, "a", "b")
	changed.CurrentContent = &later
	got := UnsentCorrections([]HumanEdit{changed}, nil)
	if len(got) != 1 || !got[0].Rewritten {
		t.Errorf("got %+v", got)
	}
}

func TestACorrectionAloneMakesAnAnswerToSend(t *testing.T) {
	t.Parallel()
	answered := []DeckSend{{Round: 1, At: time.Date(2026, 1, 2, 10, 10, 0, 0, time.UTC)}}
	deck := Deck{Corrections: UnsentCorrections([]HumanEdit{edit(1, 2, 20, "a", "b")}, answered)}
	if _, tells := DeckExit(deck, nil, nil, answered, 1); !tells {
		t.Error("a correction made after the answer is not told")
	}
	if !FiledCarriesAnswer(deck, nil, 1) {
		t.Error("a correction is not an answer when the deck is filed")
	}
	if _, tells := DeckExit(Deck{}, nil, nil, answered, 1); tells {
		t.Error("an answered deck without anything new is told again")
	}
}
