package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type countedReadingsStub struct {
	draftedWaitStub
	reads *int
}

func (r countedReadingsStub) ListDeckTurnFacts(_ context.Context, ids []int64) (map[int64]domain.Deck, error) {
	*r.reads++
	out := map[int64]domain.Deck{}
	for _, id := range ids {
		out[id] = domain.Deck{ID: id, Blocks: []domain.Block{{ID: id, Choices: domain.DefaultDeckChoices()}}}
	}
	return out, nil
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
	repo := countedReadingsStub{reads: &reads}
	readings, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckReadings(context.Background(), inputs, map[int64]domain.Deck{}, time.Time{})
	if err != nil || reads != 1 {
		t.Fatalf("%d block reads, err %v", reads, err)
	}
	if first, second := readings[1], readings[2]; first.Wait.Turn != domain.DeckTurnNone || second.Wait.Turn != domain.DeckTurnHuman || second.Reader.Remaining != 1 {
		t.Errorf("filed %+v, delivered %+v", first, second)
	}
}
