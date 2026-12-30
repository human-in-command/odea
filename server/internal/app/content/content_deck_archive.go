package content

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
)

type DeckArchiveInput struct {
	Actor              domain.Actor
	Thread             domain.ThreadSummary
	DeckID             int64
	ActorAgentID       int64
	WhoName            string
	Done               bool
	Round              *int
	BuildExitMessage   func(threadID int64, deck domain.Deck, whoName string, remarks []domain.BlockRemark) (string, domain.DocumentEvent, bool)
	PublishMessage     func(ctx context.Context, threadID, messageID int64)
	WakeHibernated     func(ctx context.Context, threadID int64)
	WakeHibernatedLine func(ctx context.Context, threadID, sessionID int64)
}

func (s *Service) ArchiveOrExitDeck(ctx context.Context, input DeckArchiveInput) (domain.Deck, []string, error) {
	threadID := input.Thread.ID
	deck, err := s.GetDeck(ctx, input.Actor, threadID, input.DeckID, true)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	deckID := deck.ID
	if input.Done && input.Actor.Kind == domain.ActorOperator {
		deck, err = s.DeckOnScreen(ctx, input.Actor, threadID, deck, input.Round)
		if err != nil {
			return domain.Deck{}, nil, err
		}
	}
	effectiveMode, myRemarks, tells, err := s.deckArchivePrecheck(ctx, input.Actor, threadID, &deck, input.ActorAgentID, input.Done)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	now := s.clock.Now().UTC()
	msgIDPtr, audience, err := s.applyDeckArchive(ctx, input, deck, deckID, effectiveMode, myRemarks, !tells, now)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	if msgIDPtr != nil && input.PublishMessage != nil {
		input.PublishMessage(ctx, threadID, *msgIDPtr)
	}
	updated, err := s.GetDeck(ctx, input.Actor, threadID, deckID, false)
	if err != nil {
		return domain.Deck{}, nil, err
	}
	woken := []string{}
	if input.Done && tells && input.Actor.Kind == domain.ActorOperator {
		if names, werr := s.WarnDeckEnd(ctx, input.Actor, threadID, deckID, &deck, audience); werr == nil {
			woken = append(woken, names...)
		}
		if msgIDPtr != nil {
			wakeFeedbackAudience(ctx, threadID, audience, input.WakeHibernated, input.WakeHibernatedLine)
		}
	}
	return updated, woken, nil
}

func (s *Service) deckArchivePrecheck(ctx context.Context, actor domain.Actor, threadID int64, deck *domain.Deck, actorAgentID int64, done bool) (string, []domain.BlockRemark, bool, error) {
	if done && actor.Kind == domain.ActorOperator {
		if ref := domain.CanEditAttachedDeck(domain.EditAttachedDeckInput{
			IsOrigin:               deck.IsOrigin,
			AccessMode:             deck.AccessMode,
			OriginHasActiveGateway: deck.OriginHasActiveGateway,
			OriginThreadID:         deck.OriginThreadID,
		}); ref != nil {
			return "", nil, false, ref
		}
	} else if ref := domain.CanArchiveDeckInThread(deck.IsOrigin, deck.OriginThreadID); ref != nil {
		return "", nil, false, ref
	}
	if err := s.CanEditDeck(ctx, actor, threadID, deck.OwnerAgent); err != nil {
		return "", nil, false, err
	}
	effectiveMode := domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway)
	if !done || actor.Kind != domain.ActorOperator {
		return effectiveMode, nil, true, nil
	}
	humanIDs := s.LoadOperatorHumanAgentIDs(ctx, actor.UserID, actorAgentID)
	myRemarks, tells, err := s.DeckExit(ctx, actor, deck, threadID, humanIDs)
	if err != nil {
		return "", nil, false, err
	}
	return effectiveMode, myRemarks, tells, nil
}

func (s *Service) applyDeckArchive(ctx context.Context, input DeckArchiveInput, deck domain.Deck, deckID int64, effectiveMode string, myRemarks []domain.BlockRemark, silent bool, now time.Time) (*int64, domain.FeedbackAudience, error) {
	var audience domain.FeedbackAudience
	threadID := input.Thread.ID
	if input.Done && input.Actor.Kind == domain.ActorOperator {
		content, eventData, emit := input.BuildExitMessage(threadID, deck, input.WhoName, myRemarks)
		emit = emit && !silent
		if emit {
			var err error
			if audience, err = s.feedbackAudience(ctx, input.Actor, threadID, input.ActorAgentID, deck, myRemarks); err != nil {
				return nil, audience, err
			}
			eventData.Recipients = audience.Recipients
		}
		msgID, _, exitErr := s.FinalizeDeckReviewExit(ctx, input.Actor.UserID, input.Thread, deck, input.ActorAgentID, content, eventData, emit, effectiveMode)
		if exitErr != nil {
			return nil, audience, exitErr
		}
		return msgID, audience, nil
	}
	_, rawEventData, err := domain.EncodeEventFields(domain.DocumentEvent{
		Actor:         domain.HumanEventActor(input.WhoName),
		ArchiveAction: domain.DocumentArchiveActionArchive,
		Deck:          true,
		DocumentID:    deckID,
		ThreadID:      threadID,
		Title:         deck.Title,
	})
	if err != nil {
		return nil, audience, fmt.Errorf("encode deck archive event: %w", err)
	}
	mid, err := s.ArchiveDeck(ctx, threadID, deckID, &now, &input.WhoName, DeckSystemEvent{
		CausedByAgent: input.ActorAgentID,
		Content:       fmt.Sprintf("%s archived %q", input.WhoName, deck.Title),
		EventData:     rawEventData,
		Now:           now,
	})
	if err != nil {
		return nil, audience, err
	}
	return &mid, audience, nil
}
