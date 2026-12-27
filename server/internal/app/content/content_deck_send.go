package content

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type DeckFeedbackSend struct {
	Actor         domain.Actor
	Thread        domain.ThreadSummary
	DeckID        int64
	HumanAgentID  int64
	Round         *int
	SinceRemarkID *int64
	Compose       func(deck domain.Deck, remarks []domain.BlockRemark, accessMode string) (string, domain.DocumentEvent)
}

// SendDeckFeedback locks the deck before reading the clock and what the message says:
// what is saved meanwhile is in the message or dated after it (#2815).
// It returns the deck read and the message posted, nil when there was nothing to tell.
func (s *Service) SendDeckFeedback(ctx context.Context, userID int64, send DeckFeedbackSend) (domain.Deck, *int64, error) {
	var (
		deck      domain.Deck
		messageID *int64
	)
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		version, err := s.stores.DeckLifecycle.LockDeckVersion(txCtx, send.DeckID)
		if err != nil {
			return err
		}
		now := s.clock.Now().UTC()
		read, remarks, news, err := s.unsentDeckAnswer(txCtx, send)
		if err != nil {
			return err
		}
		deck = read
		mode := domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway)
		standing := answerAt(version, send.Thread.ID, deck)
		posts, err := s.deckSendPosts(txCtx, deck.ID, news, standing.moves && mode != domain.DeckAccessModeRead)
		if err != nil || !posts {
			return err
		}
		content, eventData := send.Compose(deck, remarks, mode)
		id, err := s.postDeckFeedback(txCtx, userID, send, deck.ID, mode, standing, content, eventData, now)
		messageID = &id
		return err
	})
	if err != nil {
		return domain.Deck{}, nil, err
	}
	return deck, messageID, nil
}

func (s *Service) deckSendPosts(ctx context.Context, deckID int64, news, canRecord bool) (bool, error) {
	answered, err := s.stores.Decks.AnsweredDecks(ctx, []int64{deckID})
	if err != nil {
		return false, err
	}
	return domain.DeckSendPosts(news, canRecord, answered[deckID]), nil
}

func (s *Service) postDeckFeedback(
	ctx context.Context,
	userID int64,
	send DeckFeedbackSend,
	deckID int64,
	mode string,
	standing answeredVersion,
	content string,
	eventData domain.DocumentEvent,
	now time.Time,
) (int64, error) {
	event, rawEventData, err := domain.EncodeEventFields(eventData)
	if err != nil {
		return 0, fmt.Errorf("encode event_data: %w", err)
	}
	if standing.moves {
		if err := s.stores.DeckReviews.UpsertDeckReadSeen(ctx, userID, deckID, now); err != nil {
			return 0, fmt.Errorf("mark deck read on send: %w", err)
		}
		if mode != domain.DeckAccessModeRead {
			if err := s.stores.DeckReviews.SetDeckStateOnFeedbackSend(ctx, userID, deckID, standing.next, now); err != nil {
				return 0, fmt.Errorf("close deck round on send: %w", err)
			}
		}
	}
	return s.stores.DeckReviews.InsertDeckSystemMessage(ctx, send.Thread, send.HumanAgentID, standing.noted(content), event, rawEventData, now)
}

func (s *Service) unsentDeckAnswer(ctx context.Context, send DeckFeedbackSend) (domain.Deck, []domain.BlockRemark, bool, error) {
	deck, err := s.GetDeck(ctx, send.Actor, send.Thread.ID, send.DeckID, false)
	if err != nil {
		return domain.Deck{}, nil, false, err
	}
	deck, err = s.DeckOnScreen(ctx, send.Actor, send.Thread.ID, deck, send.Round)
	if err != nil {
		return domain.Deck{}, nil, false, err
	}
	humanIDs := s.LoadOperatorHumanAgentIDs(ctx, send.Actor.UserID, send.HumanAgentID)
	remarks, news, err := s.DeckExit(ctx, send.Actor, deck, send.Thread.ID, humanIDs)
	if err != nil {
		return domain.Deck{}, nil, false, err
	}
	if send.SinceRemarkID != nil {
		remarks, err = s.LoadOpenHumanDeckRemarks(ctx, deck.ID, send.Thread.ID, humanIDs, send.SinceRemarkID)
		if err != nil {
			return domain.Deck{}, nil, false, err
		}
	}
	return deck, remarks, news, nil
}

// lockDeckThenClock: a send holding the lock must not count a gesture it never read.
func (s *Service) lockDeckThenClock(ctx context.Context, deckID int64) (contentports.DeckVersion, time.Time, error) {
	v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deckID)
	if err != nil {
		return contentports.DeckVersion{}, time.Time{}, err
	}
	return v, s.clock.Now().UTC(), nil
}
