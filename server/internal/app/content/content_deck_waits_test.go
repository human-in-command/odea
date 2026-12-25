package content

import (
	"context"
	"testing"
	"time"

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

func (r draftedWaitStub) ListVersionsRead(context.Context, []int64) (map[int64]domain.Deck, error) {
	return map[int64]domain.Deck{r.current.ID: r.read}, nil
}

func TestADeckStillWaitsWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 1, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	deck := domain.Deck{ID: 5, ThreadID: 10, State: "draft", Round: 2, Audience: "human"}
	for _, answered := range []bool{false, true} {
		repo := draftedWaitStub{current: domain.Deck{ID: 5}, read: domain.Deck{ID: 5, Blocks: []domain.Block{asked, asked}}, answered: answered}
		waits, err := NewService(nil, Stores{Decks: repo}, nil, nil, domain.SecretKeyRing{}).DeckWaits(context.Background(), []domain.Deck{deck}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if w := waits[5]; (w.Turn == domain.DeckTurnHuman) == answered || w.Decisions != 2 {
			t.Errorf("answered=%v: turn %q, %d decisions", answered, w.Turn, w.Decisions)
		}
	}
}

type filedReadStub struct {
	contentports.DeckReadStateRepository
}

func (filedReadStub) GetDeckReadState(context.Context, int64, int64) (contentports.DeckReadState, bool, error) {
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	return contentports.DeckReadState{FiledAt: &at}, true, nil
}

func TestAFiledDeckWaitsForNobodyWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 1, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	deck := domain.Deck{ID: 5, State: "draft", Round: 2, Audience: "human"}
	repo := draftedWaitStub{current: domain.Deck{ID: 5}, read: domain.Deck{ID: 5, Blocks: []domain.Block{asked}}}
	service := NewService(nil, Stores{Decks: repo, DeckReads: filedReadStub{}}, nil, nil, domain.SecretKeyRing{})
	turn, err := service.DeckTurn(context.Background(), domain.Actor{UserID: 1}, 10, deck, false)
	if err != nil || turn != domain.DeckTurnNone {
		t.Errorf("turn %q, err %v", turn, err)
	}
}
