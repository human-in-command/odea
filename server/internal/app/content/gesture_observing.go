package content

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeGesture(ctx context.Context, asked domain.AskedGesture) error {
	if s.gestures == nil {
		return nil
	}
	return s.gestures.ObserveGesture(ctx, asked)
}

func (s *Service) observeGuestEntry(ctx context.Context, actor domain.Actor, threadID, guestAgentID int64) error {
	asked := domain.AskGesture(domain.StructureGestureEnterThread, threadID, actor)
	asked.Targets = []domain.RecordedActor{{Agent: guestAgentID}}
	return s.observeGesture(ctx, asked)
}

func (s *Service) observeDocumentQuestion(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) error {
	if deck.Audience != domain.DeckAudienceHuman || deck.Nature != string(domain.DeckNatureDecide) {
		return nil
	}
	return s.observeGesture(ctx, domain.AskGesture(domain.StructureGestureQuestionOwner, threadID, actor))
}

func (s *Service) observeRedelivery(ctx context.Context, actor domain.Actor, threadID, deckID int64) error {
	if s.gestures == nil {
		return nil
	}
	deck, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, false)
	if err != nil {
		return err
	}
	s.observeDocumentQuestion(ctx, actor, threadID, deck)
	return nil
}

func (s *Service) observeAskedChoice(ctx context.Context, actor domain.Actor, threadID, deckID int64, choices []domain.DeckChoice) error {
	if s.gestures == nil || len(choices) == 0 {
		return nil
	}
	version, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deckID)
	if err != nil {
		return err
	}
	if version.State == domain.DeckStateReady && !version.Seen.ForAgents {
		return s.observeGesture(ctx, domain.AskGesture(domain.StructureGestureQuestionOwner, threadID, actor))
	}
	return nil
}

func (s *Service) observeRestoredChoice(ctx context.Context, actor domain.Actor, threadID, deckID, blockID int64) error {
	if s.gestures == nil {
		return nil
	}
	restored, err := s.stores.Blocks.GetBlock(ctx, threadID, blockID)
	if err != nil {
		return mapBlockNotFound(err)
	}
	return s.observeAskedChoice(ctx, actor, threadID, deckID, restored.Choices)
}

func (s *Service) observeGuestQuestion(ctx context.Context, threadID, guestAgentID int64, people []int64) error {
	asked := domain.AskedGesture{Kind: domain.StructureGestureWake, Thread: threadID, By: domain.RecordedActor{Agent: guestAgentID}}
	for _, person := range people {
		asked.Targets = append(asked.Targets, domain.RecordedActor{Agent: person})
	}
	return s.observeGesture(ctx, asked)
}
