package app

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// ReadDeckContextSessionThread loads threadID for a session actor using the
// direct deck-context queries when called without full service wiring.
func (s *ContentService) ReadDeckContextSessionThread(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadSummary, error) {
	ts, err := s.repo.GetDeckContextThreadSummary(ctx, threadID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return domain.ThreadSummary{}, err
	}
	participant, err := s.repo.HasDeckContextThreadParticipant(ctx, threadID, actor.AgentID)
	if err != nil {
		return domain.ThreadSummary{}, err
	}
	if !participant {
		if !domain.IsThreadInSessionScope(actor, ts, false) {
			return domain.ThreadSummary{}, domain.NotFound(apiv3.CodeNotFound, "Thread not found.", "Verify the thread ID.")
		}
		return domain.ThreadSummary{}, domain.Forbidden(apiv3.CodeNotParticipant, "You are not a participant of this thread.", "Join the thread first.")
	}
	return ts, nil
}

// LoadOperatorHumanAgentIDs returns primaryAgentID followed by any other human
// agent IDs owned by userID.
func (s *ContentService) LoadOperatorHumanAgentIDs(ctx context.Context, userID, primaryAgentID int64) []int64 {
	humanIDs := make([]int64, 0, 4)
	if primaryAgentID > 0 {
		humanIDs = append(humanIDs, primaryAgentID)
	}
	if userID <= 0 {
		return humanIDs
	}
	ids, err := s.repo.ListOperatorHumanAgentIDs(ctx, userID)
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
// marks the origin deck reviewed when editable, and posts the feedback system
// message in a single transaction.
func (s *ContentService) SendDeckFeedback(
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
		if err := s.repo.UpsertDeckReadSeen(txCtx, userID, deck.ID, now); err != nil {
			return fmt.Errorf("mark deck read on send: %w", err)
		}
		if deck.IsOrigin && effectiveMode != domain.DeckAccessModeRead {
			if err := s.repo.MarkDeckReviewedOnFeedbackSend(txCtx, deck.ID, threadID, now); err != nil {
				return fmt.Errorf("mark deck reviewed on send: %w", err)
			}
		}
		id, err := s.repo.InsertDeckSystemMessage(txCtx, th, humanAgentID, content, event, rawEventData, now)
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

// FinalizeDeckReviewExit files the deck read state, marks an editable origin
// deck reviewed, and optionally posts the review exit system message in a
// single transaction.
func (s *ContentService) FinalizeDeckReviewExit(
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
		if err := s.repo.UpsertDeckReadFiled(txCtx, userID, deck.ID, comment, true, now); err != nil {
			return fmt.Errorf("file deck read on review exit: %w", err)
		}
		if deck.IsOrigin && effectiveMode != domain.DeckAccessModeRead {
			if err := s.repo.MarkDeckReviewedOnReviewExit(txCtx, deck.ID, th.ID, now); err != nil {
				return fmt.Errorf("mark deck reviewed on review exit: %w", err)
			}
		}
		if !emit {
			return nil
		}
		mid, err := s.repo.InsertDeckSystemMessage(txCtx, th, humanAgentID, content, event, rawEventData, now)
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
