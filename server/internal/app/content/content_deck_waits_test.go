package content

import (
	"context"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type draftedWaitStub struct {
	contentports.DeckReadRepository
	current, read domain.Deck
	answered      bool
}

func (r draftedWaitStub) ListDeckTurnFacts(context.Context, []int64) (map[int64]domain.Deck, error) {
	return map[int64]domain.Deck{r.current.ID: r.current}, nil
}

func (r draftedWaitStub) AnsweredDecks(context.Context, []int64) (map[int64]bool, error) {
	return map[int64]bool{r.current.ID: r.answered}, nil
}

func (r draftedWaitStub) GetDeckForRound(context.Context, int64, int64, bool, int) (domain.Deck, []domain.DeckRoundSummary, error) {
	return r.read, nil, nil
}

func TestADeckStillWaitsWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 1, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	deck := domain.Deck{ID: 5, ThreadID: 10, State: "draft", Round: 2, Audience: "human"}
	for _, answered := range []bool{false, true} {
		repo := draftedWaitStub{current: domain.Deck{ID: 5}, read: domain.Deck{ID: 5, Blocks: []domain.Block{asked, asked}}, answered: answered}
		waits, err := NewService(nil, Stores{Decks: repo}, nil, nil, domain.SecretKeyRing{}).DeckWaits(context.Background(), []domain.Deck{deck}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if w := waits[5]; (w.Turn == domain.DeckTurnHuman) == answered || w.Decisions != 2 {
			t.Errorf("answered=%v: turn %q, %d decisions", answered, w.Turn, w.Decisions)
		}
	}
}
