package app

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// AddDeckGlobalRemarkResult holds the created global deck remark, its author
// identity, and the target deck metadata for follow-up notifications.
type AddDeckGlobalRemarkResult struct {
	Deck     domain.Deck
	RemarkID int64
	Round    int
	Body     string
	Author   domain.ActorIdentity
	At       time.Time
}

// LoadDeckRemarkPage reads one page of the remarks of deckID in id order from
// the threads actor can read, together with the total readable remark count.
func (s *ContentService) LoadDeckRemarkPage(ctx context.Context, actor domain.Actor, threadID, deckID, afterID int64, limit int) ([]ports.DeckRemarkRow, int, error) {
	candidateTIDs, err := s.repo.ListDeckRemarkThreadIDs(ctx, deckID)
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
	total, _ := s.repo.CountDeckRemarksByThreads(ctx, deckID, readableTIDs)
	items, err := s.repo.ListDeckRemarkItems(ctx, deckID, readableTIDs, afterID, limit+1)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// AddDeckGlobalRemark appends a deck-wide remark in the deck's current round.
func (s *ContentService) AddDeckGlobalRemark(ctx context.Context, actor domain.Actor, threadID, deckID int64, rawBody string) (AddDeckGlobalRemarkResult, error) {
	text := strings.TrimSpace(rawBody)
	if text == "" || utf8.RuneCountInString(text) > domain.RemarkBodyMaxLen {
		return AddDeckGlobalRemarkResult{}, domain.InvalidInput(apiv3.CodeInvalidField, "Remark body must be 1..200,000 characters.", "Provide a non-empty remark body.")
	}
	deck, err := s.GetDeck(ctx, actor, threadID, deckID, false)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	if deck.ArchivedAt != nil {
		return AddDeckGlobalRemarkResult{}, domain.Conflict(apiv3.CodeDocumentArchived, "Cannot remark on an archived document.", "Restore the document first.")
	}
	var (
		byAgent   int64
		bySession *int64
	)
	now := s.clock.Now().UTC()
	switch actor.Kind {
	case domain.ActorOperator:
		agentID, err := s.repo.EnsureHumanAgent(ctx, actor.UserID, actor.UserLogin, now)
		if err != nil {
			return AddDeckGlobalRemarkResult{}, err
		}
		byAgent = agentID
	case domain.ActorSession:
		byAgent = actor.AgentID
		sid := actor.SessionID
		bySession = &sid
	default:
		return AddDeckGlobalRemarkResult{}, domain.Forbidden(apiv3.CodeAccessDenied, "Only a session or human operator can post a deck remark.", "Authenticate with a session or UI cookie.")
	}

	remarkID, remarkRound, err := s.repo.InsertDeckGlobalRemark(ctx, deck.ID, threadID, text, byAgent, bySession, now)
	if err != nil {
		return AddDeckGlobalRemarkResult{}, err
	}
	author, _ := s.repo.GetAgentIdentity(ctx, byAgent)
	author.SessionID = bySession
	return AddDeckGlobalRemarkResult{
		Deck:     deck,
		RemarkID: remarkID,
		Round:    remarkRound,
		Body:     text,
		Author:   author,
		At:       now,
	}, nil
}

// ResolveParentRemarkAnchor loads the anchor of replyTo on blockID when a
// reply did not supply its own anchor, inheriting anchorVersion when unset.
func (s *ContentService) ResolveParentRemarkAnchor(ctx context.Context, replyTo, blockID int64, anchorVersion *int) ([]byte, *int, bool) {
	anchor, parentVer, found, err := s.repo.GetParentBlockRemarkAnchor(ctx, replyTo, blockID)
	if err != nil || !found {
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
func (s *ContentService) LoadOpenHumanDeckRemarks(ctx context.Context, deckID, threadID int64, humanAgentIDs []int64, sinceRemID *int64) ([]domain.BlockRemark, error) {
	if len(humanAgentIDs) == 0 {
		return nil, nil
	}
	allMyRemarks, err := s.repo.ListOpenHumanDeckRemarks(ctx, deckID, threadID, humanAgentIDs)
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
	if hasGW, gwErr := s.ThreadHasActiveGateway(ctx, threadID); gwErr == nil && hasGW {
		myRemarks = domain.FilterDeckRemarksForGateway(myRemarks, threadID)
	}
	return myRemarks, nil
}
