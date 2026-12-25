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

// DeckOnScreen returns the deck as the reader's screen shows it: the record of an
// earlier version stands as a delivered one, at its own number.
func (s *Service) DeckOnScreen(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck, named *int) (domain.Deck, error) {
	target := domain.ReaderRound(deck.State, deck.Round, named)
	if target < deck.Round {
		past, _, err := s.GetDeckForRound(ctx, actor, threadID, deck.ID, false, target)
		if err != nil {
			return domain.Deck{}, err
		}
		deck.Blocks, deck.GlobalRemarks = past.Blocks, past.GlobalRemarks
		deck.Title, deck.Question, deck.Nature = past.Title, past.Question, past.Nature
		deck.State, deck.Round, deck.ReadyAt = string(domain.DeckStateReady), target, nil
	}
	if target <= 1 {
		return deck, nil
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deck.ID)
	if err != nil {
		return domain.Deck{}, err
	}
	earlier := make(map[int][]domain.Block, target-1)
	for round := 1; round < target; round++ {
		past, _, err := s.GetDeckForRound(ctx, actor, threadID, deck.ID, false, round)
		if err != nil {
			return domain.Deck{}, err
		}
		earlier[round] = past.Blocks
	}
	humanIDs := s.LoadOperatorHumanAgentIDs(ctx, actor.UserID, 0)
	deck.Earlier = domain.UnsentEarlierChoices(deck.Blocks, earlier, humanIDs, sends, target)
	view, err := s.DeckVersionView(ctx, actor, threadID, deck, target)
	if err != nil {
		return domain.Deck{}, err
	}
	deck.Blocks = domain.VisibleBlocks(deck.Blocks, view)
	return deck, nil
}

func (s *Service) DeckVersionView(ctx context.Context, actor domain.Actor, threadID int64, shown domain.Deck, version int) (*domain.DeckVersionView, error) {
	if version <= 1 {
		return nil, nil
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, shown.ID)
	if err != nil {
		return nil, err
	}
	since := domain.LastSentVersion(sends, version)
	if since == 0 {
		return nil, nil
	}
	base, _, err := s.GetDeckForRound(ctx, actor, threadID, shown.ID, false, since)
	if err != nil {
		return nil, err
	}
	humans := s.LoadOperatorHumanAgentIDs(ctx, actor.UserID, 0)
	remarks, err := s.DeckRoundRemarks(ctx, actor, shown.ID, threadID, humans, version)
	if err != nil {
		return nil, err
	}
	var pending []int64
	for _, rm := range remarks {
		if rm.BlockID != nil {
			pending = append(pending, *rm.BlockID)
		}
	}
	return domain.NewDeckVersionView(domain.DeckVersionViewInput{
		Shown: shown.Blocks, Base: base.Blocks, HumanAgentIDs: humans,
		Sends: sends, PendingParts: pending, Version: version,
	}), nil
}

// SendDeckFeedback marks the deck seen, closes the version answered on a deck
// editable there and posts the feedback message, in one transaction. A version
// delivered since keeps its state, its filing and its read counters.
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
		at, err := s.answerStands(txCtx, threadID, deck)
		if err != nil {
			return err
		}
		if at.moves {
			if err := s.stores.DeckReviews.UpsertDeckReadSeen(txCtx, userID, deck.ID, now); err != nil {
				return fmt.Errorf("mark deck read on send: %w", err)
			}
			if effectiveMode != domain.DeckAccessModeRead {
				if err := s.stores.DeckReviews.SetDeckStateOnFeedbackSend(txCtx, deck.ID, at.next, now); err != nil {
					return fmt.Errorf("close deck round on send: %w", err)
				}
			}
		}
		id, err := s.stores.DeckReviews.InsertDeckSystemMessage(txCtx, th, humanAgentID, at.noted(content), event, rawEventData, now)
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

// FinalizeDeckReviewExit files the deck read state, closes the version the human
// reads and posts the exit message if there is one, in one transaction.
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
	comment := string(domain.DeckFeedbackCommentOf(deck))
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
		at, err := s.answerStands(txCtx, th.ID, deck)
		if err != nil {
			return err
		}
		if at.moves {
			if err := s.stores.DeckReviews.UpsertDeckReadFiled(txCtx, userID, deck.ID, comment, true, now); err != nil {
				return fmt.Errorf("file deck read on review exit: %w", err)
			}
			if effectiveMode != domain.DeckAccessModeRead {
				if err := s.stores.DeckReviews.SetDeckStateOnReviewExit(txCtx, deck.ID, at.next, emit && !eventData.EarlierOnly, now); err != nil {
					return fmt.Errorf("close deck round on review exit: %w", err)
				}
			}
		}
		if !emit {
			return nil
		}
		mid, err := s.stores.DeckReviews.InsertDeckSystemMessage(txCtx, th, humanAgentID, at.noted(content), event, rawEventData, now)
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

type answeredVersion struct {
	moves      bool
	next, note string
}

func (a answeredVersion) noted(content string) string {
	if a.note == "" {
		return content
	}
	return content + "\n" + a.note
}

// answerStands reads under the deck's lock where an answer to `deck.Round`, as the
// reader saw it, stands now.
func (s *Service) answerStands(ctx context.Context, threadID int64, deck domain.Deck) (answeredVersion, error) {
	v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deck.ID)
	if err != nil {
		return answeredVersion{}, err
	}
	sent, _ := domain.DeckReviewClose(deck.State, deck.Round)
	_, next := domain.DeckReviewClose(string(v.State), v.Round)
	return answeredVersion{
		moves: domain.GestureMovesDeck(string(v.State), v.Round, sent),
		next:  next,
		note:  domain.DeckSendNote(threadID, deck.ID, sent, v.Round, v.State == domain.DeckStateDraft),
	}, nil
}
