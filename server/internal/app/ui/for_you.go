package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListForYouSections returns the bounded per-user non-thread sections, join requests,
// and open permission requests of For You in a single repository call.
func (s *Service) ListForYouSections(ctx context.Context, userID int64, joinSince, now time.Time) (uiports.UIForYouSectionsData, error) {
	return s.stores.ForYouSections.ListForYouSections(ctx, userID, joinSince, now)
}

// ListForYouItemThreads returns the origin threads of actions and sessions, and the
// subjects of those the viewer can read, for the context of For You cards.
func (s *Service) ListForYouItemThreads(ctx context.Context, userID int64, actionIDs, sessionIDs []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	return s.stores.ForYouSections.ListForYouItemThreads(ctx, userID, actionIDs, sessionIDs)
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (s *Service) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	if len(handoffIDs) == 0 {
		return map[int64]uiports.UIForYouHandoffMetaRow{}, nil
	}
	return s.stores.ForYouSections.ListForYouHandoffMeta(ctx, handoffIDs)
}

// ListForYouSessionCards returns open compaction actions and active context-measured
// sessions for userID in a single repository call.
func (s *Service) ListForYouSessionCards(ctx context.Context, userID int64) (uiports.UIForYouSessionCardsData, error) {
	return s.stores.ForYouThreads.ListForYouSessionCards(ctx, userID)
}

// ListForYouOpenThreadCards returns open threads together with their next wakeups,
// latest visible messages, and recent excerpts in a single repository call.
func (s *Service) ListForYouOpenThreadCards(ctx context.Context, userID int64) (uiports.UIForYouOpenThreadCardsData, error) {
	return s.stores.ForYouThreads.ListForYouOpenThreadCards(ctx, userID)
}
