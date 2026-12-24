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

// AddDeckGlobalRemarkResult holds the created global deck remark and its
// author identity.
type AddDeckGlobalRemarkResult struct {
	RemarkID int64
	Round    int
	Body     string
	Author   domain.ActorIdentity
	At       time.Time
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
	total, _ := s.stores.RemarkReads.CountDeckRemarksByThreads(ctx, deckID, readableTIDs)
	items, err := s.stores.RemarkReads.ListDeckRemarkItems(ctx, deckID, readableTIDs, afterID, limit+1)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// AddDeckGlobalRemark appends a deck-wide remark in the round the human reads
// (see domain.DeckReviewClose): the deck's round, or the last delivered round
// while a later round is a draft (#1900).
func (s *Service) AddDeckGlobalRemark(ctx context.Context, deckID, threadID int64, rawBody string, byAgent int64, bySession *int64) (AddDeckGlobalRemarkResult, error) {
	text := strings.TrimSpace(rawBody)
	if text == "" || utf8.RuneCountInString(text) > domain.RemarkBodyMaxLen {
		return AddDeckGlobalRemarkResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Remark body must be 1..200,000 characters.", "Provide a non-empty remark body.")
	}
	now := s.clock.Now().UTC()
	dk, err := s.stores.Decks.GetDeck(ctx, threadID, deckID, true)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	readRound, _ := domain.DeckReviewClose(dk.State, dk.Round)
	remarkID, remarkRound, err := s.stores.RemarkWrites.InsertDeckGlobalRemark(ctx, deckID, threadID, readRound, text, byAgent, bySession, now)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	author, _ := s.stores.RemarkWrites.GetAgentIdentity(ctx, byAgent)
	author.SessionID = bySession
	return AddDeckGlobalRemarkResult{
		RemarkID: remarkID,
		Round:    remarkRound,
		Body:     text,
		Author:   author,
		At:       now,
	}, nil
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

// DeckRoundRemarks returns the open remarks of the human that the next feedback of a
// deck carries: those written since the deck's last feedback gesture, whatever the
// visit or the device they came from. The feedback and the deck read model both read it.
func (s *Service) DeckRoundRemarks(ctx context.Context, actor domain.Actor, deckID, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, error) {
	open, err := s.LoadOpenHumanDeckRemarks(ctx, deckID, threadID, humanAgentIDs, nil)
	if err != nil {
		return nil, err
	}
	since, err := s.LastDeckFeedbackAt(ctx, actor, threadID, deckID)
	if err != nil {
		return nil, err
	}
	return domain.DeckRoundRemarks(open, since), nil
}

// DeckExit returns what filing deck from threadID has to tell, see domain.DeckExit.
func (s *Service) DeckExit(ctx context.Context, actor domain.Actor, deck domain.Deck, threadID int64, humanAgentIDs []int64) ([]domain.BlockRemark, bool, error) {
	open, err := s.LoadOpenHumanDeckRemarks(ctx, deck.ID, threadID, humanAgentIDs, nil)
	if err != nil {
		return nil, false, err
	}
	since, err := s.LastDeckFeedbackAt(ctx, actor, threadID, deck.ID)
	if err != nil {
		return nil, false, err
	}
	remarks, tells := domain.DeckExit(deck, open, humanAgentIDs, since)
	return remarks, tells, nil
}
