package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// LoadOperatorHumanAgentIDs returns primaryAgentID followed by any other human
// agent IDs owned by userID.
func (s *Service) LoadOperatorHumanAgentIDs(ctx context.Context, userID, primaryAgentID int64) []int64 {
	humanIDs := make([]int64, 0, 4)
	if primaryAgentID > 0 {
		humanIDs = append(humanIDs, primaryAgentID)
	}
	if userID <= 0 {
		return humanIDs
	}
	ids, err := s.stores.DeckReviews.ListOperatorHumanAgentIDs(ctx, userID)
	if err != nil {
		return humanIDs
	}
	for _, id := range ids {
		if id > 0 && id != primaryAgentID {
			humanIDs = append(humanIDs, id)
		}
	}
	return humanIDs
}

// SendDeckFeedback marks the deck seen (keeping it open in the human's view),
// closes the round the human reads on the origin deck when editable (a draft
// stays a draft, see domain.DeckReviewClose), and posts the feedback system
// message in a single transaction. The deck state is read before the
// transaction, as the other deck fields already are: a concurrent change
// between the read and the update is not detected.
func (s *Service) SendDeckFeedback(
	ctx context.Context,
	userID int64,
	th domain.ThreadSummary,
	threadID int64,
	deck domain.Deck,
	humanAgentID int64,
	content string,
	eventData domain.DocumentEvent,
	effectiveMode string,
) (*int64, error) {
	event, rawEventData, err := domain.EncodeEventFields(eventData)
	if err != nil {
		return nil, fmt.Errorf("encode event_data: %w", err)
	}
	now := s.clock.Now().UTC()
	var mid int64
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.DeckReviews.UpsertDeckReadSeen(txCtx, userID, deck.ID, now); err != nil {
			return fmt.Errorf("mark deck read on send: %w", err)
		}
		if deck.IsOrigin && effectiveMode != domain.DeckAccessModeRead {
			_, next := domain.DeckReviewClose(deck.State, deck.Round)
			if err := s.stores.DeckReviews.SetDeckStateOnFeedbackSend(txCtx, deck.ID, threadID, next, now); err != nil {
				return fmt.Errorf("close deck round on send: %w", err)
			}
		}
		id, err := s.stores.DeckReviews.InsertDeckSystemMessage(txCtx, th, humanAgentID, content, event, rawEventData, now)
		if err != nil {
			return err
		}
		mid = id
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &mid, nil
}

// FinalizeDeckReviewExit files the deck read state, closes the round the human
// reads on an editable origin deck (a draft stays a draft, see
// domain.DeckReviewClose), and optionally posts the review exit system message
// in a single transaction. As in SendDeckFeedback, the deck state is read
// before the transaction.
func (s *Service) FinalizeDeckReviewExit(
	ctx context.Context,
	userID int64,
	th domain.ThreadSummary,
	deck domain.Deck,
	humanAgentID int64,
	content string,
	eventData domain.DocumentEvent,
	emit bool,
	effectiveMode string,
) (*int64, string, error) {
	comment := string(domain.DeckFeedbackCommentRead)
	if domain.DeckNature(deck.Nature) == domain.DeckNatureDecide {
		comment = string(domain.DeckFeedbackCommentDecided)
	}
	var (
		event        string
		rawEventData []byte
	)
	if emit {
		var err error
		event, rawEventData, err = domain.EncodeEventFields(eventData)
		if err != nil {
			return nil, comment, fmt.Errorf("encode event_data: %w", err)
		}
	}
	now := s.clock.Now().UTC()
	var msgIDPtr *int64
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.stores.DeckReviews.UpsertDeckReadFiled(txCtx, userID, deck.ID, comment, true, now); err != nil {
			return fmt.Errorf("file deck read on review exit: %w", err)
		}
		if deck.IsOrigin && effectiveMode != domain.DeckAccessModeRead {
			_, next := domain.DeckReviewClose(deck.State, deck.Round)
			if err := s.stores.DeckReviews.SetDeckStateOnReviewExit(txCtx, deck.ID, th.ID, next, now); err != nil {
				return fmt.Errorf("close deck round on review exit: %w", err)
			}
		}
		if !emit {
			return nil
		}
		mid, err := s.stores.DeckReviews.InsertDeckSystemMessage(txCtx, th, humanAgentID, content, event, rawEventData, now)
		if err != nil {
			return err
		}
		msgIDPtr = &mid
		return nil
	})
	if err != nil {
		return nil, comment, err
	}
	return msgIDPtr, comment, nil
}
