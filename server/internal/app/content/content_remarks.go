package content

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

// AddDeckGlobalRemarkResult is the created remark and its author.
type AddDeckGlobalRemarkResult struct {
	DeckID   int64
	RemarkID int64
	Round    int
	Body     string
	Author   domain.ActorIdentity
	At       time.Time
	Woken    []string
}

// LoadDeckRemarkPage reads one page of the remarks of deckID in id order from
// the threads actor can read, together with the total readable remark count.
func (s *Service) LoadDeckRemarkPage(ctx context.Context, actor domain.Actor, threadID, deckID, afterID int64, limit int) ([]contentports.DeckRemarkRow, int, error) {
	candidateTIDs, err := s.stores.RemarkReads.ListDeckRemarkThreadIDs(ctx, deckID)
	if err != nil {
		return nil, 0, err
	}
	readableMap, err := s.FilterReadableThreadIDs(ctx, actor, threadID, candidateTIDs)
	if err != nil {
		return nil, 0, err
	}
	readableTIDs := make([]int64, 0, len(readableMap))
	for tid, ok := range readableMap {
		if ok {
			readableTIDs = append(readableTIDs, tid)
		}
	}
	total, err := s.stores.RemarkReads.CountDeckRemarksByThreads(ctx, deckID, readableTIDs)
	if err != nil {
		return nil, 0, err
	}
	items, err := s.stores.RemarkReads.ListDeckRemarkItems(ctx, deckID, readableTIDs, afterID, limit+1)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// AddDeckGlobalRemark appends a deck-wide remark in the round the human reads
// (see domain.DeckReviewClose): the deck's round, or the last delivered round
// while a later round is a draft (#1900).
func (s *Service) AddDeckGlobalRemark(ctx context.Context, actor domain.Actor, deckID, threadID int64, rawBody string, round *int, ensureHuman func(context.Context, domain.Actor) (int64, string, error)) (AddDeckGlobalRemarkResult, error) {
	text := strings.TrimSpace(rawBody)
	if text == "" || utf8.RuneCountInString(text) > domain.RemarkBodyMaxLen {
		return AddDeckGlobalRemarkResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Remark body must be 1..200,000 characters.", "Provide a non-empty remark body.")
	}
	deck, err := s.GetDeck(ctx, actor, threadID, deckID, false)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	deckID = deck.ID
	if deck.ArchivedAt != nil {
		return AddDeckGlobalRemarkResult{}, domain.Conflict(apiv3.CodeDocumentArchived, "Cannot remark on an archived document.", "Restore the document first.")
	}
	byAgent, bySession, err := s.deckRemarkActor(ctx, actor, ensureHuman)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	var (
		now         time.Time
		remarkID    int64
		remarkRound int
		locked      domain.Deck
	)
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		if _, now, err = s.lockDeckThenClock(txCtx, deckID); err != nil {
			return err
		}
		lockedDeck, err := s.stores.Decks.GetDeck(txCtx, threadID, deckID, true)
		if err != nil {
			return err
		}
		if lockedDeck.ArchivedAt != nil {
			return domain.Conflict(apiv3.CodeDocumentArchived, "Cannot remark on an archived document.", "Restore the document first.")
		}
		locked = lockedDeck
		readRound := domain.ReaderRound(lockedDeck.State, lockedDeck.Round, round)
		remarkID, remarkRound, err = s.stores.RemarkWrites.InsertDeckGlobalRemark(txCtx, deckID, threadID, readRound, text, byAgent, bySession, now)
		return err
	})
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	author, _ := s.stores.RemarkWrites.GetAgentIdentity(ctx, byAgent) // best effort: the remark is saved, only its author name is missing
	author.SessionID = bySession
	woken := s.warnDeckOwnerOfRemark(ctx, actor, threadID, locked)
	return AddDeckGlobalRemarkResult{
		DeckID:   deckID,
		RemarkID: remarkID,
		Round:    remarkRound,
		Body:     text,
		Author:   author,
		At:       now,
		Woken:    woken,
	}, nil
}

func (s *Service) deckRemarkActor(ctx context.Context, actor domain.Actor, ensureHuman func(context.Context, domain.Actor) (int64, string, error)) (int64, *int64, error) {
	switch actor.Kind {
	case domain.ActorOperator:
		if ensureHuman != nil {
			agentID, _, err := ensureHuman(ctx, actor)
			return agentID, nil, err
		}
		agentID, err := s.stores.ThreadAgents.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin, s.clock.Now().UTC())
		return agentID, nil, err
	case domain.ActorSession:
		sid := actor.SessionID
		return actor.AgentID, &sid, nil
	default:
		return 0, nil, domain.Forbidden(apiv3.CodeAccessDenied, "Only a session or human operator can post a deck remark.", "Authenticate with a session or UI cookie.")
	}
}

func (s *Service) warnDeckOwnerOfRemark(ctx context.Context, actor domain.Actor, threadID int64, deck domain.Deck) []string {
	woken := []string{}
	if actor.Kind == domain.ActorOperator && strings.EqualFold(strings.TrimSpace(deck.Audience), "human") && !domain.DeckHiddenAsDraft(deck.State, deck.Round) {
		return woken
	}
	name, err := s.WarnAgent(ctx, actor, threadID, deck.OwnerAgent, deck.CreatedSession, func(who, subject string) string {
		return domain.LineDeckRemark(who, deck.ID, threadID, subject)
	})
	if err == nil && name != "" {
		woken = append(woken, name)
	}
	return woken
}

// ResolveParentRemarkAnchor loads the anchor of replyTo on blockID when a
// reply did not supply its own anchor, inheriting anchorVersion when unset and
// only when actor can read both the current thread and the parent remark's thread.
func (s *Service) ResolveParentRemarkAnchor(ctx context.Context, actor domain.Actor, threadID, replyTo, blockID int64, anchorVersion *int) ([]byte, *int, bool) {
	if replyTo <= 0 {
		return nil, anchorVersion, false
	}
	parentThreadID, anchor, parentVer, found, err := s.stores.RemarkReads.GetParentBlockRemarkAnchor(ctx, replyTo, blockID)
	if err != nil || !found || parentThreadID <= 0 {
		return nil, anchorVersion, false
	}
	checkIDs := []int64{parentThreadID}
	if threadID > 0 {
		checkIDs = append(checkIDs, threadID)
	}
	readable, err := s.FilterReadableThreadIDs(ctx, actor, 0, checkIDs)
	if err != nil || !readable[parentThreadID] || (threadID > 0 && !readable[threadID]) {
		return nil, anchorVersion, false
	}
	if anchorVersion == nil {
		anchorVersion = parentVer
	}
	return anchor, anchorVersion, true
}

// LoadOpenHumanDeckRemarks loads unresolved remarks authored by humanAgentIDs
// on deckID in threadID, optionally scoped to remarks created after sinceRemID
// and filtered for guest gateways when one is active on the thread.
func (s *Service) LoadOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanAgentIDs []int64, sinceRemID *int64) ([]domain.BlockRemark, error) {
	if len(humanAgentIDs) == 0 {
		return nil, nil
	}
	allMyRemarks, err := s.stores.RemarkReads.ListOpenHumanDeckRemarks(ctx, deckID, threadID, humanAgentIDs)
	if err != nil {
		return nil, err
	}
	myRemarks := allMyRemarks
	if sinceRemID != nil {
		filtered := make([]domain.BlockRemark, 0, len(allMyRemarks))
		for _, rm := range allMyRemarks {
			if rm.ID > *sinceRemID {
				filtered = append(filtered, rm)
			}
		}
		if len(filtered) > 0 {
			myRemarks = filtered
		}
	}
	hasGW, err := s.ThreadHasActiveGateway(ctx, threadID)
	if err != nil {
		return nil, domain.Unavailable(err)
	}
	if hasGW {
		myRemarks = domain.FilterDeckRemarksForGateway(myRemarks, threadID)
	}
	return myRemarks, nil
}

func (s *Service) DeckRoundRemarks(ctx context.Context, actor domain.Actor, deckID, threadID int64, humanAgentIDs []int64, upTo int) ([]domain.BlockRemark, error) {
	open, err := s.LoadOpenHumanDeckRemarks(ctx, deckID, threadID, humanAgentIDs, nil)
	if err != nil {
		return nil, err
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deckID)
	if err != nil {
		return nil, err
	}
	return domain.DeckRoundRemarks(open, sends, upTo), nil
}

func (s *Service) DeckExit(ctx context.Context, actor domain.Actor, deck *domain.Deck, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, bool, error) {
	open, err := s.LoadOpenHumanDeckRemarks(ctx, deck.ID, threadID, humanAgentIDs, nil)
	if err != nil {
		return nil, false, err
	}
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deck.ID)
	if err != nil {
		return nil, false, err
	}
	if deck.Corrections, err = s.DeckCorrections(ctx, actor, threadID, deck.ID, humanAgentIDs); err != nil {
		return nil, false, err
	}
	upTo := domain.ReaderRound(deck.State, deck.Round, nil)
	_, deck.FavoritesRemoved = domain.UnsentFavorites(deck.Favorites, sends, upTo)
	remarks, tells := domain.DeckExit(*deck, open, humanAgentIDs, sends, upTo)
	return remarks, tells, nil
}
