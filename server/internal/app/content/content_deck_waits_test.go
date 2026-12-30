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
	sends         []domain.DeckSend
}

func (r draftedWaitStub) ListDeckTurnFacts(context.Context, []int64) (map[int64]domain.Deck, error) {
	return map[int64]domain.Deck{r.current.ID: r.current}, nil
}

func (r draftedWaitStub) AnsweredDecks(context.Context, []int64) (map[int64]bool, error) {
	return map[int64]bool{r.current.ID: r.answered}, nil
}

func (r draftedWaitStub) ListVersionsRead(context.Context, map[int64]int) (map[int64]domain.Deck, error) {
	return map[int64]domain.Deck{r.current.ID: r.read}, nil
}

func TestADeckStillWaitsWhileItsNextVersionIsWritten(t *testing.T) {
	t.Parallel()
	asked := domain.Block{ID: 1, Type: "text", Choices: []domain.DeckChoice{{Key: "a", Label: "A"}}}
	deck := domain.Deck{ID: 5, ThreadID: 10, State: "draft", Round: 2, Audience: "human"}
	for _, answered := range []bool{false, true} {
		repo := draftedWaitStub{current: domain.Deck{ID: 5}, read: domain.Deck{ID: 5, Blocks: []domain.Block{asked, asked}}, answered: answered}
		waits, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckWaits(context.Background(), []domain.Deck{deck}, nil, nil)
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
	service := NewService(nil, Stores{Decks: repo, DeckBulk: repo, DeckReads: filedReadStub{}}, nil, nil, domain.SecretKeyRing{})
	turn, err := service.DeckTurn(context.Background(), domain.Actor{UserID: 1}, 10, deck, false)
	if err != nil || turn != domain.DeckTurnNone {
		t.Errorf("turn %q, err %v", turn, err)
	}
}

func (r draftedWaitStub) ListDeckSends(context.Context, []int64) (map[int64][]domain.DeckSend, error) {
	return map[int64][]domain.DeckSend{r.current.ID: r.sends}, nil
}

func (r draftedWaitStub) ListDeckPreparationBlocks(context.Context, []int64) (map[int64][]domain.Block, error) {
	return map[int64][]domain.Block{}, nil
}

func TestTheListCountsOnlyWhatTheNewVersionShows(t *testing.T) {
	t.Parallel()
	choices := []domain.DeckChoice{{Key: "a", Label: "A"}}
	quiet := domain.Block{ID: 1, Type: "text", Choices: choices, RecordedAt: 1}
	added := domain.Block{ID: 2, Type: "text", Choices: choices}
	deck := domain.Deck{ID: 5, State: "ready", Round: 2, Audience: "human"}
	repo := draftedWaitStub{
		current: domain.Deck{ID: 5, Blocks: []domain.Block{quiet, added}},
		read:    domain.Deck{ID: 5, Blocks: []domain.Block{quiet}},
		sends:   []domain.DeckSend{{Round: 1, At: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}},
	}
	waits, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckWaits(context.Background(), []domain.Deck{deck}, nil, nil)
	if err != nil || waits[5].ToReview == nil || *waits[5].ToReview != 1 || waits[5].Decisions != 1 {
		t.Errorf("wait %+v, err %v", waits[5], err)
	}
}

func TestAPanelTheNewVersionHidesStillOwesItsAuthor(t *testing.T) {
	t.Parallel()
	redo := string(domain.BlockDecisionToRedo)
	choices := domain.DefaultDeckChoices()
	for name, owed := range map[string]domain.Block{
		"to redo": {ID: 1, Type: "text", Choices: choices, Status: &redo, RecordedAt: 1},
		"remark":  {ID: 1, Type: "text", Choices: choices, RecordedAt: 1, Remarks: []domain.BlockRemark{{Author: domain.ActorIdentity{AgentType: "human"}, Round: 1}}},
	} {
		repo := draftedWaitStub{
			current: domain.Deck{ID: 5, Blocks: []domain.Block{owed}},
			read:    domain.Deck{ID: 5, Blocks: []domain.Block{owed}},
			sends:   []domain.DeckSend{{Round: 1, At: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}},
		}
		deck := domain.Deck{ID: 5, State: "reviewed", Round: 2, Audience: "human"}
		waits, err := NewService(nil, Stores{Decks: repo, DeckBulk: repo}, nil, nil, domain.SecretKeyRing{}).DeckWaits(context.Background(), []domain.Deck{deck}, nil, nil)
		if err != nil || waits[5].Turn != domain.DeckTurnAgent {
			t.Errorf("%s: wait %+v, err %v", name, waits[5], err)
		}
	}
}
