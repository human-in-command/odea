package content

import (
	"context"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

func (s *Service) SetGestureObserver(observer shared.GestureRule) { s.gestures = observer }

func (s *Service) observeGesture(ctx context.Context, asked domain.AskedGesture) {
	if s.gestures != nil {
		s.gestures.ObserveGesture(ctx, asked)
	}
}

func (s *Service) observeGuestEntry(ctx context.Context, actor domain.Actor, threadID, guestAgentID int64) {
	asked := domain.AskGesture(domain.StructureGestureEnterThread, threadID, actor)
	asked.Targets = []domain.RecordedActor{{Agent: guestAgentID}}
	s.observeGesture(ctx, asked)
}

func (s *Service) observeDocumentQuestion(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) {
	if deck.Audience == domain.DeckAudienceHuman && deck.Nature == string(domain.DeckNatureDecide) {
		s.observeGesture(ctx, domain.AskGesture(domain.StructureGestureQuestionOwner, threadID, actor))
	}
}

func (s *Service) observeGuestQuestion(ctx context.Context, threadID, guestAgentID int64, people []int64) {
	asked := domain.AskedGesture{Kind: domain.StructureGestureWake, Thread: threadID, By: domain.RecordedActor{Agent: guestAgentID}}
	for _, person := range people {
		asked.Targets = append(asked.Targets, domain.RecordedActor{Agent: person})
	}
	s.observeGesture(ctx, asked)
}
