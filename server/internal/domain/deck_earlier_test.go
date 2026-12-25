package domain

import (
	"testing"
	"time"
)

func TestAChoiceNotSentGoesWithTheNextVersion(t *testing.T) {
	t.Parallel()
	const human = int64(7)
	sent := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	yes, no := "yes", "no"
	choice := func(id int64, status *string, at time.Time, revised bool) Block {
		return Block{ID: id, Status: status, UpdatedBy: human, UpdatedAt: at, Revised: revised}
	}
	later := sent.Add(time.Hour)
	earlier := map[int][]Block{1: {
		choice(1, &yes, later, true),  // edited since: goes
		choice(2, &yes, later, false), // carried onto the version sent
		choice(3, &yes, sent, true),   // already sent
		choice(4, &no, later, false),  // answered again, same panel
		choice(5, &no, later, false),  // unchanged, no answer since: goes
	}}
	now := []Block{choice(1, nil, later, false), choice(2, &yes, later, false), choice(4, &yes, later, false)}
	got := UnsentEarlierChoices(now, earlier, []int64{human}, []DeckSend{{Round: 1, At: sent}}, 2)
	ids := []int64{}
	for _, c := range got.Choices {
		ids = append(ids, c.Panel.ID)
		if c.Round != 1 {
			t.Errorf("panel %d carried from version %d", c.Panel.ID, c.Round)
		}
	}
	if len(ids) != 2 || ids[0]+ids[1] != 6 {
		t.Errorf("carried %v, want panels 1 and 5", ids)
	}
}

func TestDeckExitCountsOnlyTheSendsCoveringTheVersionFiled(t *testing.T) {
	t.Parallel()
	const human = int64(7)
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	yes := "yes"
	chosen := []Block{{ID: 1, Status: &yes, UpdatedBy: human, UpdatedAt: at.Add(time.Hour)}}
	for name, c := range map[string]struct {
		deck  Deck
		sends []DeckSend
		tells bool
	}{
		"choice on version 2, version 1 sent after it": {Deck{Blocks: chosen}, []DeckSend{{Round: 1, At: at.Add(2 * time.Hour)}}, true},
		"version 2 sent after the choice":              {Deck{Blocks: chosen}, []DeckSend{{Round: 2, At: at.Add(2 * time.Hour)}}, false},
		"a choice of an earlier version waits":         {Deck{Earlier: &EarlierAnswers{Choices: []EarlierChoice{{Round: 1}}}}, []DeckSend{{Round: 2, At: at}}, true},
	} {
		if _, tells := DeckExit(c.deck, nil, []int64{human}, c.sends, 2); tells != c.tells {
			t.Errorf("%s: tells = %v", name, tells)
		}
	}
}
