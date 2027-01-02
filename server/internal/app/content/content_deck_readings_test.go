package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type countedReadingsStub struct {
	draftedWaitStub
	reads         *int
	answeredCalls *int
	loadedIDs     *[]int64
}

func (r countedReadingsStub) ListDeckTurnFacts(_ context.Context, ids []int64) (map[int64]domain.Deck, error) {
	*r.reads++
	if r.loadedIDs != nil {
		*r.loadedIDs = append(*r.loadedIDs, ids...)
	}
	out := map[int64]domain.Deck{}
	for _, id := range ids {
		out[id] = domain.Deck{ID: id, Blocks: []domain.Block{{ID: id, Choices: domain.DefaultDeckChoices()}}}
	}
	return out, nil
}

func (r countedReadingsStub) AnsweredDecks(ctx context.Context, ids []int64) (map[int64]bool, error) {
	if r.answeredCalls != nil {
		*r.answeredCalls++
	}
	return r.draftedWaitStub.AnsweredDecks(ctx, ids)
}

func TestDeckReadingsLoadsTheBlocksOnceForAllTheDecks(t *testing.T) {
	t.Parallel()
	var inputs []domain.DeckReadingInput
	for id := int64(1); id <= 30; id++ {
		inputs = append(inputs, domain.DeckReadingInput{
			Deck:   domain.Deck{ID: id, State: "ready", Round: 1, Audience: "human"},
			Reader: domain.DeckReaderInput{State: domain.DeckStateReady, Round: 1, Audience: "human"},
		})
		if id == 1 {
			filedAt := time.Time{}.Add(time.Hour)
			inputs[0].Reader.FiledAt = &filedAt
		}
	}
	reads := 0
	var loadedIDs []int64
	repo := countedReadingsStub{reads: &reads, loadedIDs: &loadedIDs}
	readings, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckReadings(context.Background(), inputs, map[int64]domain.Deck{}, time.Time{})
	if err != nil || reads != 1 {
		t.Fatalf("%d block reads, err %v", reads, err)
	}
	if first, second := readings[1], readings[2]; first.Wait.Turn != domain.DeckTurnNone || second.Wait.Turn != domain.DeckTurnHuman || second.Reader.Remaining != 1 {
		t.Errorf("filed %+v, delivered %+v", first, second)
	}
	for _, id := range loadedIDs {
		if id == 1 {
			t.Errorf("unconditionally filed deck 1 should not be loaded for turn facts")
		}
	}
}

func TestDeckReadingsSkipsAnsweredDecksQueryForDrafts(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 1, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	roundOne := 1
	inputs := []domain.DeckReadingInput{
		{
			Deck:   domain.Deck{ID: 10, ThreadID: 1, State: "draft", Round: 2, Audience: "human"},
			Reader: domain.DeckReaderInput{State: domain.DeckStateDraft, Round: 2, Audience: "human", AnsweredRound: nil},
		},
		{
			Deck:   domain.Deck{ID: 11, ThreadID: 1, State: "draft", Round: 2, Audience: "human"},
			Reader: domain.DeckReaderInput{State: domain.DeckStateDraft, Round: 2, Audience: "human", AnsweredRound: &roundOne},
		},
	}
	read := map[int64]domain.Deck{
		10: {ID: 10, Blocks: []domain.Block{asked}},
		11: {ID: 11, Blocks: []domain.Block{asked}},
	}
	reads, answeredCalls := 0, 0
	repo := countedReadingsStub{reads: &reads, answeredCalls: &answeredCalls}
	readings, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckReadings(context.Background(), inputs, read, time.Time{})
	if err != nil {
		t.Fatalf("DeckReadings: %v", err)
	}
	if answeredCalls != 0 {
		t.Fatalf("AnsweredDecks called %d times, want 0", answeredCalls)
	}
	if readings[10].Wait.Turn != domain.DeckTurnHuman {
		t.Errorf("unanswered draft turn = %q, want human", readings[10].Wait.Turn)
	}
	if readings[11].Wait.Turn != domain.DeckTurnNone || !readings[11].Reader.Answered {
		t.Errorf("answered draft reading = %+v, want turn=none answered=true", readings[11])
	}
}
