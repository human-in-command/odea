package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// GetOverviewFirstMessageAt returns the timestamp of the earliest visible non-system message for userID.
func (s *Service) GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error) {
	return s.stores.OverviewSessions.GetOverviewFirstMessageAt(ctx, userID)
}

// ListOverviewWindowSeriesBuckets returns per-bucket non-system message counts for the overview timeline.
func (s *Service) ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]uiports.UIOverviewSeriesBucket, error) {
	if buckets <= 0 || bucketMin <= 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewWindowSeriesBuckets(ctx, userID, windowStart, buckets, bucketMin)
}

// ListRepoColorSlots returns repository color slots and custom hex colors owned by userID.
func (s *Service) ListRepoColorSlots(ctx context.Context, userID int64) ([]uiports.UIRepoColorSlot, error) {
	return s.stores.OverviewSessions.ListRepoColorSlots(ctx, userID)
}

// ListOverviewSessions returns the visible session rows for the Network overview window.
func (s *Service) ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]uiports.UIOverviewSessionRow, error) {
	return s.stores.OverviewSessions.ListOverviewSessions(ctx, userID, now, presenceCut, windowStart, allTime)
}

// ListOverviewSessionAncestors returns the recursive relaunch_of lineage for sessionIDs.
func (s *Service) ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewSessionAncestors(ctx, sessionIDs)
}

// ListOverviewSessionThreadCounts returns per-session message counts in threads visible to userID.
func (s *Service) ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSessions.ListOverviewSessionThreadCounts(ctx, userID, sessionIDs, windowStart, recentCutoff, allTime)
}

// ListOverviewHumans returns human agents owned by userID.
func (s *Service) ListOverviewHumans(ctx context.Context, userID int64) ([]uiports.UIOverviewHumanRow, error) {
	return s.stores.OverviewActors.ListOverviewHumans(ctx, userID)
}

// ListOverviewHumanThreadCounts returns per-thread message counts for human agents in the window.
func (s *Service) ListOverviewHumanThreadCounts(ctx context.Context, agentIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewActors.ListOverviewHumanThreadCounts(ctx, agentIDs, windowStart, recentCutoff)
}

// ListOverviewActiveGuests returns active guest gateway rows in threads visible to userID.
func (s *Service) ListOverviewActiveGuests(ctx context.Context, userID int64) ([]uiports.UIOverviewGuestRow, error) {
	return s.stores.OverviewActors.ListOverviewActiveGuests(ctx, userID)
}

// ListHumanThreadParticipations returns current thread_participants pairs for human agentIDs.
func (s *Service) ListHumanThreadParticipations(ctx context.Context, agentIDs []int64) ([]uiports.UIHumanThreadParticipation, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewActors.ListHumanThreadParticipations(ctx, agentIDs)
}

// ListOverviewGuestVolumes returns message counts for (agent_id, thread_id) guest pairs in the window.
func (s *Service) ListOverviewGuestVolumes(ctx context.Context, agentIDs, threadIDs []int64, windowStart, recentCutoff time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 || len(agentIDs) != len(threadIDs) {
		return nil, nil
	}
	return s.stores.OverviewActors.ListOverviewGuestVolumes(ctx, agentIDs, threadIDs, windowStart, recentCutoff)
}

// ListOverviewSessionWorkBuckets returns the half-hour work buckets of the given sessions.
func (s *Service) ListOverviewSessionWorkBuckets(ctx context.Context, sessionIDs []int64, windowStart time.Time, buckets int) ([]uiports.UIOverviewSessionWorkBucket, error) {
	if len(sessionIDs) == 0 || buckets <= 0 {
		return nil, nil
	}
	return s.stores.OverviewWork.ListOverviewSessionWorkBuckets(ctx, sessionIDs, windowStart, buckets)
}

// ListOverviewLauncherNodes returns the launcher graph reached from sessionIDs.
func (s *Service) ListOverviewLauncherNodes(ctx context.Context, sessionIDs []int64) ([]uiports.UIOverviewLauncherNode, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewWork.ListOverviewLauncherNodes(ctx, sessionIDs)
}
