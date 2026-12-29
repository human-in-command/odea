package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func (s *Service) DeckCorrections(ctx context.Context, actor domain.Actor, threadID, deckID int64, humanAgentIDs []int64) ([]domain.Correction, error) {
	if s.stores.DeckCorrections == nil {
		return nil, nil
	}
	edits, err := s.stores.DeckCorrections.ListDeckHumanEdits(ctx, deckID, humanAgentIDs)
	if err != nil || len(edits) == 0 {
		return nil, err
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deckID)
	if err != nil {
		return nil, fmt.Errorf("read what deck %d already told: %w", deckID, err)
	}
	return domain.UnsentCorrections(edits, sends), nil
}

func (s *Service) MarkDeckCorrections(ctx context.Context, actor domain.Actor, threadID int64, deck *domain.Deck) error {
	humans := s.LoadOperatorHumanAgentIDs(ctx, actor.UserID, 0)
	corrections, err := s.DeckCorrections(ctx, actor, threadID, deck.ID, humans)
	if err != nil {
		return err
	}
	byBlock := make(map[int64]*domain.Correction, len(corrections))
	for i := range corrections {
		byBlock[corrections[i].BlockID] = &corrections[i]
	}
	for i := range deck.Blocks {
		deck.Blocks[i].Correction = byBlock[deck.Blocks[i].ID]
	}
	return nil
}
