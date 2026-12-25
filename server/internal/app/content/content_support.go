package content

import (
	"context"
	"fmt"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

// GetThreadOwnerUserID returns the owning user ID of threadID, or nil if unset
// or not found.
func (s *Service) GetThreadOwnerUserID(ctx context.Context, threadID int64) *int64 {
	if threadID <= 0 {
		return nil
	}
	ownerUserID, err := s.stores.Support.GetThreadOwnerUserID(ctx, threadID)
	if err != nil {
		return nil
	}
	return ownerUserID
}

// CollectThreadWakeupChannels lists the Pub/Sub channels a thread wakeup must
// reach: the thread itself, then its owner, team, and every participating
// machine or human user, each at most once.
func (s *Service) CollectThreadWakeupChannels(ctx context.Context, threadID int64) []string {
	channels := []string{fmt.Sprintf("thread_%d", threadID)}
	ownerUserID, teamID, err := s.stores.Support.GetThreadWakeupOwnerAndTeam(ctx, threadID)
	if err != nil {
		return channels
	}
	userSeen := make(map[int64]struct{})
	machSeen := make(map[int64]struct{})
	if ownerUserID != nil && *ownerUserID > 0 {
		userSeen[*ownerUserID] = struct{}{}
		channels = append(channels, fmt.Sprintf("user_%d", *ownerUserID))
	}
	if teamID != nil && *teamID > 0 {
		channels = append(channels, fmt.Sprintf("team_%d", *teamID))
	}
	endpoints, err := s.stores.Support.ListThreadParticipantEndpoints(ctx, threadID)
	if err != nil {
		return channels
	}
	for _, ep := range endpoints {
		if ep.MachineID > 0 {
			if _, ok := machSeen[ep.MachineID]; !ok {
				machSeen[ep.MachineID] = struct{}{}
				channels = append(channels, fmt.Sprintf("machine_%d", ep.MachineID))
			}
		}
		if ep.UserID > 0 {
			if _, ok := userSeen[ep.UserID]; !ok {
				userSeen[ep.UserID] = struct{}{}
				channels = append(channels, fmt.Sprintf("user_%d", ep.UserID))
			}
		}
	}
	return channels
}

// LookupDeckFeedback returns the last feedback round of a decide deck and the
// live block IDs added or edited by agents since then, or nil when none exists.
func (s *Service) LookupDeckFeedback(ctx context.Context, actor domain.Actor, threadID, deckID int64, nature string) *contentports.DeckFeedbackLookup {
	if domain.DeckNature(nature) != domain.DeckNatureDecide {
		return nil
	}
	feedbackAt, err := s.LastDeckFeedbackAt(ctx, actor, threadID, deckID)
	if err != nil || feedbackAt == nil {
		return nil
	}
	newIDs, err := s.stores.Support.ListDeckBlocksModifiedAfter(ctx, deckID, *feedbackAt)
	if err != nil || newIDs == nil {
		newIDs = make([]int64, 0)
	}
	return &contentports.DeckFeedbackLookup{At: *feedbackAt, New: newIDs}
}

// LastDeckFeedbackAt returns the time of the last feedback gesture on a deck, or nil
// when the deck has none. Every deck nature has gestures: this is the round boundary.
func (s *Service) LastDeckFeedbackAt(ctx context.Context, actor domain.Actor, threadID, deckID int64) (*time.Time, error) {
	sends, err := s.DeckFeedbackSends(ctx, actor, threadID, deckID)
	if err != nil {
		return nil, err
	}
	return domain.LastSendAt(sends), nil
}

// DeckFeedbackSends returns the feedback gestures on a deck, read from the thread it
// is seen in and the threads it is attached to.
func (s *Service) DeckFeedbackSends(ctx context.Context, actor domain.Actor, threadID, deckID int64) ([]domain.DeckSend, error) {
	readableTIDs := []int64{threadID}
	if links, err := s.ListDeckThreads(ctx, actor, threadID, deckID); err == nil && len(links) > 0 {
		seen := map[int64]bool{threadID: true}
		for _, l := range links {
			if l.ThreadID > 0 && !seen[l.ThreadID] {
				seen[l.ThreadID] = true
				readableTIDs = append(readableTIDs, l.ThreadID)
			}
		}
	}
	sends, err := s.stores.Support.ListDeckFeedbackSends(ctx, deckID, readableTIDs)
	if err != nil {
		return nil, fmt.Errorf("read the feedback of deck %d: %w", deckID, err)
	}
	return sends, nil
}
