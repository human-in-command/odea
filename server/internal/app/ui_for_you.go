package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// ListForYouSimpleSections returns the five bounded per-user non-thread sections of For You.
func (s *UIService) ListForYouSimpleSections(ctx context.Context, userID int64) (ports.UIForYouSimpleSections, error) {
	return s.repo.ListForYouSimpleSections(ctx, userID)
}

// ListForYouHandoffMeta returns requester and session metadata keyed by handoff ID.
func (s *UIService) ListForYouHandoffMeta(ctx context.Context, handoffIDs []int64) (map[int64]ports.UIForYouHandoffMetaRow, error) {
	if len(handoffIDs) == 0 {
		return map[int64]ports.UIForYouHandoffMetaRow{}, nil
	}
	return s.repo.ListForYouHandoffMeta(ctx, handoffIDs)
}

// ListForYouJoinRequests returns unresolved entry requests visible to userID since the given cutoff.
func (s *UIService) ListForYouJoinRequests(ctx context.Context, userID int64, since time.Time) ([]ports.UIForYouJoinRequestRow, error) {
	return s.repo.ListForYouJoinRequests(ctx, userID, since)
}

// ListForYouOpenPermissions returns open non-expired permission requests for userID's active sessions.
func (s *UIService) ListForYouOpenPermissions(ctx context.Context, userID int64, now time.Time) ([]ports.UIForYouPermissionRow, error) {
	return s.repo.ListForYouOpenPermissions(ctx, userID, now)
}

// ListForYouCompactions returns open compaction actions for userID's active sessions.
func (s *UIService) ListForYouCompactions(ctx context.Context, userID int64) ([]ports.UIForYouCompactionRow, error) {
	return s.repo.ListForYouCompactions(ctx, userID)
}

// ListForYouContextSessions returns active sessions with measured context usage for userID.
func (s *UIService) ListForYouContextSessions(ctx context.Context, userID int64) ([]ports.UIForYouContextSessionRow, error) {
	return s.repo.ListForYouContextSessions(ctx, userID)
}

// ListForYouNextWakeups returns the next active wakeup keyed by thread ID.
func (s *UIService) ListForYouNextWakeups(ctx context.Context, threadIDs []int64) (map[int64]ports.UIForYouNextWakeupRow, error) {
	if len(threadIDs) == 0 {
		return map[int64]ports.UIForYouNextWakeupRow{}, nil
	}
	return s.repo.ListForYouNextWakeups(ctx, threadIDs)
}

// ListForYouLastVisibleMessages returns the latest visible message row for each thread ID.
func (s *UIService) ListForYouLastVisibleMessages(ctx context.Context, threadIDs []int64) ([]ports.UIForYouLastVisibleRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListForYouLastVisibleMessages(ctx, threadIDs)
}

// ListForYouThreadExcerpts returns up to three recent non-system message excerpts per thread ID.
func (s *UIService) ListForYouThreadExcerpts(ctx context.Context, threadIDs []int64) ([]ports.UIForYouExcerptRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListForYouThreadExcerpts(ctx, threadIDs)
}

// ListForYouOpenThreads returns open threads visible to userID in latest-activity order.
func (s *UIService) ListForYouOpenThreads(ctx context.Context, userID int64) ([]ports.UIForYouOpenThreadRow, error) {
	return s.repo.ListForYouOpenThreads(ctx, userID)
}
