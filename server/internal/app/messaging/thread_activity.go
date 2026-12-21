package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// ListOpenActivitySessions returns open non-human sessions visible to viewerUserID.
func (s *Service) ListOpenActivitySessions(ctx context.Context, viewerUserID int64) ([]messagingports.OpenActivitySessionRow, error) {
	return s.stores.ThreadActivity.ListOpenActivitySessions(ctx, viewerUserID)
}

// ListSpawnActionEdges returns spawn/launch action edges referencing any session in openSessionIDs.
func (s *Service) ListSpawnActionEdges(ctx context.Context, openSessionIDs []int64) ([]messagingports.SpawnActionEdgeRow, error) {
	if len(openSessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadActivity.ListSpawnActionEdges(ctx, openSessionIDs)
}

// ListRelevantThreadNodes returns open thread and participant rows reachable from reqTIDs,
// openSessionIDs, or openAgentIDs.
func (s *Service) ListRelevantThreadNodes(ctx context.Context, reqTIDs, openSessionIDs, openAgentIDs []int64) ([]messagingports.RelevantThreadNodeRow, error) {
	return s.stores.ThreadActivity.ListRelevantThreadNodes(ctx, reqTIDs, openSessionIDs, openAgentIDs)
}

// FilterVisibleOpenThreads filters threadIDs to open threads visible to the viewer.
func (s *Service) FilterVisibleOpenThreads(ctx context.Context, threadIDs []int64, platformAdmin bool, userID int64) ([]int64, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadActivity.FilterVisibleOpenThreads(ctx, threadIDs, platformAdmin, userID)
}
