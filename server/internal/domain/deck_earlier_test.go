package domain

import (
	"slices"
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
		choice(1, &yes, later, true),
		choice(2, &yes, later, false),
		choice(3, &yes, sent, true),
		choice(4, &no, later, false),
		choice(5, &no, later, false),
		choice(6, &yes, later, true),
	}}
	now := []Block{choice(1, nil, later, false), choice(2, &yes, later, false), choice(4, &yes, later, false), choice(6, &yes, later, false)}
	got := UnsentEarlierChoices(now, earlier, []int64{human}, []DeckSend{{Round: 1, At: sent}}, 2)
	ids := []int64{}
	for _, c := range got.Choices {
		ids = append(ids, c.Panel.ID)
		if c.Round != 1 {
			t.Errorf("panel %d carried from version %d", c.Panel.ID, c.Round)
		}
	}
	if !slices.Equal(ids, []int64{6, 5, 1}) && !slices.Equal(ids, []int64{1, 5, 6}) {
		t.Errorf("carried %v, want panels 1, 5 and 6", ids)
	}
}

func TestEachQuestionKeepsItsOwnChoiceFromAnEarlierVersion(t *testing.T) {
	t.Parallel()
	yes, no := "yes", "no"
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	asked := func(status *string, recordedAt, firstEdit int) Block {
		return Block{ID: 1, Status: status, UpdatedBy: 7, UpdatedAt: at, RecordedAt: recordedAt, FirstEdit: firstEdit, Revised: true}
	}
	got := UnsentEarlierChoices(nil, map[int][]Block{1: {asked(&yes, 2, 3)}, 2: {asked(&no, 4, 0)}}, []int64{7}, nil, 3)
	if len(got.Choices) != 2 {
		t.Errorf("carried %d choices, want one per question", len(got.Choices))
	}
	got = UnsentEarlierChoices(nil, map[int][]Block{1: {asked(&yes, 2, 0)}, 2: {asked(&no, 4, 0)}}, []int64{7}, nil, 3)
	if len(got.Choices) != 1 || *got.Choices[0].Panel.Status != no {
		t.Errorf("an unchanged question carries its last choice alone: %+v", got.Choices)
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
