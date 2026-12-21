package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListForYouSimpleSections returns the five bounded per-user non-thread sections of For You.
func (s *Service) ListForYouSimpleSections(ctx context.Context, userID int64) (uiports.UIForYouSimpleSections, error) {
	return s.stores.ForYouSections.ListForYouSimpleSections(ctx, userID)
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (s *Service) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	if len(handoffIDs) == 0 {
		return map[int64]uiports.UIForYouHandoffMetaRow{}, nil
	}
	return s.stores.ForYouSections.ListForYouHandoffMeta(ctx, handoffIDs)
}

// ListForYouJoinRequests returns unresolved entry requests visible to userID since the given cutoff.
func (s *Service) ListForYouJoinRequests(ctx context.Context, userID int64, since time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
	return s.stores.ForYouSections.ListForYouJoinRequests(ctx, userID, since)
}

// ListForYouOpenPermissions returns open non-expired permission requests for userID's active sessions.
func (s *Service) ListForYouOpenPermissions(ctx context.Context, userID int64, now time.Time) ([]uiports.UIForYouPermissionRow, error) {
	return s.stores.ForYouSections.ListForYouOpenPermissions(ctx, userID, now)
}

// ListForYouCompactions returns open compaction actions for userID's active sessions.
func (s *Service) ListForYouCompactions(ctx context.Context, userID int64) ([]uiports.UIForYouCompactionRow, error) {
	return s.stores.ForYouThreads.ListForYouCompactions(ctx, userID)
}

// ListForYouContextSessions returns active sessions with measured context usage for userID.
func (s *Service) ListForYouContextSessions(ctx context.Context, userID int64) ([]uiports.UIForYouContextSessionRow, error) {
	return s.stores.ForYouThreads.ListForYouContextSessions(ctx, userID)
}

// ListForYouNextWakeups returns the next active wakeup keyed by thread ID.
func (s *Service) ListForYouNextWakeups(ctx context.Context, threadIDs []int64) (map[int64]uiports.UIForYouNextWakeupRow, error) {
	if len(threadIDs) == 0 {
		return map[int64]uiports.UIForYouNextWakeupRow{}, nil
	}
	return s.stores.ForYouThreads.ListForYouNextWakeups(ctx, threadIDs)
}

// ListForYouLastVisibleMessages returns the latest visible message row for each thread ID.
func (s *Service) ListForYouLastVisibleMessages(ctx context.Context, threadIDs []int64) ([]uiports.UIForYouLastVisibleRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ForYouThreads.ListForYouLastVisibleMessages(ctx, threadIDs)
}

// ListForYouThreadExcerpts returns up to three recent non-system message excerpts per thread ID.
func (s *Service) ListForYouThreadExcerpts(ctx context.Context, threadIDs []int64) ([]uiports.UIForYouExcerptRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ForYouThreads.ListForYouThreadExcerpts(ctx, threadIDs)
}

// ListForYouOpenThreads returns open threads visible to userID in latest-activity order.
func (s *Service) ListForYouOpenThreads(ctx context.Context, userID int64) ([]uiports.UIForYouOpenThreadRow, error) {
	return s.stores.ForYouThreads.ListForYouOpenThreads(ctx, userID)
}
