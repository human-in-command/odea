package content

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type DeckFeedbackSend struct {
	Actor              domain.Actor
	Thread             domain.ThreadSummary
	DeckID             int64
	HumanAgentID       int64
	Round              *int
	SinceRemarkID      *int64
	Compose            func(deck domain.Deck, remarks []domain.BlockRemark, accessMode string) (string, domain.DocumentEvent)
	PublishMessage     func(ctx context.Context, threadID, messageID int64)
	WakeHibernated     func(ctx context.Context, threadID int64)
	WakeHibernatedLine func(ctx context.Context, threadID, sessionID int64)
	RefuseOlder        bool
}

// SendDeckFeedback locks the deck before reading the clock and what the message says:
// what is saved meanwhile is in the message or dated after it (#2815).
// It returns the deck read and the message posted, nil when there was nothing to tell.
func (s *Service) SendDeckFeedback(ctx context.Context, userID int64, send DeckFeedbackSend) (domain.Deck, *int64, []string, error) {
	initial, err := s.GetDeck(ctx, send.Actor, send.Thread.ID, send.DeckID, false)
	if err != nil {
		return domain.Deck{}, nil, nil, err
	}
	send.DeckID = initial.ID
	if initial.ArchivedAt != nil {
		return domain.Deck{}, nil, nil, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first.")
	}
	var (
		deck      domain.Deck
		messageID *int64
		audience  domain.FeedbackAudience
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		version, err := s.stores.DeckLifecycle.LockDeckVersion(txCtx, send.DeckID)
		if err != nil {
			return err
		}
		if send.RefuseOlder {
			if err := domain.RefuseOlderVersion(string(version.State), version.Round, send.Round); err != nil {
				return err
			}
		}
		now := s.clock.Now().UTC()
		reading, err := s.readDeckSend(txCtx, send, &version)
		if err != nil {
			return err
		}
		deck = reading.deck
		if !reading.posts {
			return nil
		}
		content, eventData := send.Compose(deck, reading.remarks, reading.mode)
		if audience, err = s.feedbackAudience(txCtx, send.Actor, send.Thread.ID, send.HumanAgentID, deck, reading.remarks); err != nil {
			return err
		}
		eventData.Recipients = audience.Recipients
		id, err := s.postDeckFeedback(txCtx, userID, send, deck.ID, reading.mode, reading.standing, content, eventData, now)
		if err != nil {
			return err
		}
		messageID = &id
		return nil
	})
	if err != nil {
		return domain.Deck{}, nil, nil, err
	}
	woken := []string{}
	if messageID != nil {
		if send.PublishMessage != nil {
			send.PublishMessage(ctx, send.Thread.ID, *messageID)
		}
		if names, werr := s.WarnDeckFeedback(ctx, send.Actor, send.Thread.ID, deck.ID, audience); werr == nil {
			woken = append(woken, names...)
		}
		wakeFeedbackAudience(ctx, send.Thread.ID, audience, send.WakeHibernated, send.WakeHibernatedLine)
	}
	return deck, messageID, woken, nil
}

type deckSendReading struct {
	deck     domain.Deck
	latest   domain.Deck
	remarks  []domain.BlockRemark
	posts    bool
	mode     string
	standing answeredVersion
}

func (s *Service) readDeckSend(ctx context.Context, send DeckFeedbackSend, locked *contentports.DeckVersion) (deckSendReading, error) {
	latest, deck, remarks, news, err := s.unsentDeckAnswer(ctx, send)
	if err != nil {
		return deckSendReading{}, err
	}
	version := contentports.DeckVersion{State: domain.DeckState(latest.State), Round: latest.Round}
	if locked != nil {
		version = *locked
	}
	mode := domain.EffectiveDeckAccessMode(deck.IsOrigin, deck.AccessMode, deck.OriginHasActiveGateway)
	standing := answerAt(version, send.Thread.ID, deck)
	posts, err := s.deckSendPosts(ctx, deck.ID, news, standing.moves && mode != domain.DeckAccessModeRead)
	if err != nil {
		return deckSendReading{}, err
	}
	return deckSendReading{deck: deck, latest: latest, remarks: remarks, posts: posts, mode: mode, standing: standing}, nil
}

// DeckUnsent says whether a send of the version named would post, by the check the send
// itself makes, and returns that version when it is earlier than the last delivered one.
func (s *Service) DeckUnsent(ctx context.Context, send DeckFeedbackSend) (bool, *domain.Deck, error) {
	reading, err := s.readDeckSend(ctx, send, nil)
	if err != nil {
		return false, nil, err
	}
	unsent := reading.posts && send.Thread.State == string(domain.ThreadStateOpen) && reading.latest.ArchivedAt == nil
	if reading.deck.Round >= domain.ReaderRound(reading.latest.State, reading.latest.Round, nil) {
		return unsent, nil, nil
	}
	return unsent, &reading.deck, nil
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

func (s *Service) unsentDeckAnswer(ctx context.Context, send DeckFeedbackSend) (domain.Deck, domain.Deck, []domain.BlockRemark, bool, error) {
	latest, err := s.GetDeck(ctx, send.Actor, send.Thread.ID, send.DeckID, false)
	if err != nil {
		return domain.Deck{}, domain.Deck{}, nil, false, err
	}
	deck, err := s.DeckOnScreen(ctx, send.Actor, send.Thread.ID, latest, send.Round)
	if err != nil {
		return domain.Deck{}, domain.Deck{}, nil, false, err
	}
	humanIDs := s.LoadOperatorHumanAgentIDs(ctx, send.Actor.UserID, send.HumanAgentID)
	remarks, news, err := s.DeckExit(ctx, send.Actor, &deck, send.Thread.ID, humanIDs)
	if err != nil {
		return domain.Deck{}, domain.Deck{}, nil, false, err
	}
	if send.SinceRemarkID != nil {
		remarks, err = s.LoadOpenHumanDeckRemarks(ctx, deck.ID, send.Thread.ID, humanIDs, send.SinceRemarkID)
		if err != nil {
			return domain.Deck{}, domain.Deck{}, nil, false, err
		}
	}
	return latest, deck, remarks, news, nil
}

// lockDeckThenClock: a send holding the lock must not count a gesture it never read.
func (s *Service) lockDeckThenClock(ctx context.Context, deckID int64) (contentports.DeckVersion, time.Time, error) {
	v, err := s.stores.DeckLifecycle.LockDeckVersion(ctx, deckID)
	if err != nil {
		return contentports.DeckVersion{}, time.Time{}, err
	}
	return v, s.clock.Now().UTC(), nil
}
