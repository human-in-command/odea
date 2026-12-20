package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListOpenActivitySessions returns open non-human sessions visible to viewerUserID.
func (s *MessagingService) ListOpenActivitySessions(ctx context.Context, viewerUserID int64) ([]ports.OpenActivitySessionRow, error) {
	return s.repo.ListOpenActivitySessions(ctx, viewerUserID)
}

// ListSpawnActionEdges returns spawn/launch action edges referencing any session in openSessionIDs.
func (s *MessagingService) ListSpawnActionEdges(ctx context.Context, openSessionIDs []int64) ([]ports.SpawnActionEdgeRow, error) {
	if len(openSessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListSpawnActionEdges(ctx, openSessionIDs)
}

// ListRelevantThreadNodes returns open thread and participant rows reachable from reqTIDs,
// openSessionIDs, or openAgentIDs.
func (s *MessagingService) ListRelevantThreadNodes(ctx context.Context, reqTIDs, openSessionIDs, openAgentIDs []int64) ([]ports.RelevantThreadNodeRow, error) {
	return s.repo.ListRelevantThreadNodes(ctx, reqTIDs, openSessionIDs, openAgentIDs)
}

// FilterVisibleOpenThreads filters threadIDs to open threads visible to the viewer.
func (s *MessagingService) FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, platformAdmin bool, userID int64) ([]int64, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.FilterVisibleOpenThreads(ctx, threadIDs, platformAdmin, userID)
}
