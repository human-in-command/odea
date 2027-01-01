package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) refuseWhileDrafting(ctx context.Context, deckID int64, name func(domain.ActorIdentity) string, now time.Time) error {
	blocks, err := s.stores.DeckBulk.ListDeckPreparationBlocks(ctx, []int64{deckID})
	if err != nil {
		return err
	}
	if ref := domain.DraftInProgressRefusal(domain.DraftPanels(blocks[deckID], now), now, name); ref != nil {
		return ref
	}
	return nil
}

func (s *Service) notDocumentOwnerWarnings(ctx context.Context, actor domain.Actor, deck domain.Deck, agentID int64, sessionID *int64) ([]domain.DeckWarning, error) {
	if actor.Kind == domain.ActorOperator || agentID == deck.OwnerAgent || deck.CreatedSession == nil {
		return nil, nil
	}
	chain, err := s.stores.Breadcrumbs.DoneSessionChain(ctx, *deck.CreatedSession)
	if err != nil {
		return nil, err
	}
	warning, ok := domain.NotDocumentOwnerWarning(deck.OwnerAgent, agentID, sessionID, chain)
	if !ok {
		return nil, nil
	}
	return []domain.DeckWarning{warning}, nil
}
