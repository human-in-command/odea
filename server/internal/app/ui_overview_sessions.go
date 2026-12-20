package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// GetOverviewFirstMessageAt returns the timestamp of the earliest visible non-system message for userID.
func (s *UIService) GetOverviewFirstMessageAt(ctx context.Context, userID int64) (*time.Time, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.GetOverviewFirstMessageAt(ctx, userID)
}

// ListOverviewWindowSeriesBuckets returns per-bucket non-system message counts for the overview timeline.
func (s *UIService) ListOverviewWindowSeriesBuckets(ctx context.Context, userID int64, windowStart time.Time, buckets, bucketMin int) ([]ports.UIOverviewSeriesBucket, error) {
	if userID <= 0 || buckets <= 0 || bucketMin <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewWindowSeriesBuckets(ctx, userID, windowStart, buckets, bucketMin)
}

// ListRepoColorSlots returns repository color slots and custom hex colors owned by userID.
func (s *UIService) ListRepoColorSlots(ctx context.Context, userID int64) ([]ports.UIRepoColorSlot, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListRepoColorSlots(ctx, userID)
}

// ListOverviewSessions returns the visible session rows for the Network overview window.
func (s *UIService) ListOverviewSessions(ctx context.Context, userID int64, now, presenceCut, windowStart time.Time, allTime bool) ([]ports.UIOverviewSessionRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewSessions(ctx, userID, now, presenceCut, windowStart, allTime)
}

// ListOverviewSessionAncestors returns the recursive relaunch_of lineage for sessionIDs.
func (s *UIService) ListOverviewSessionAncestors(ctx context.Context, sessionIDs []int64) ([]ports.UIOverviewSessionAncestor, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewSessionAncestors(ctx, sessionIDs)
}

// ListOverviewSessionThreadCounts returns per-session message counts in threads visible to userID.
func (s *UIService) ListOverviewSessionThreadCounts(ctx context.Context, userID int64, sessionIDs []int64, windowStart, recentCutoff time.Time, allTime bool) ([]ports.UIOverviewSessionThreadCountRow, error) {
	if userID <= 0 || len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewSessionThreadCounts(ctx, userID, sessionIDs, windowStart, recentCutoff, allTime)
}

// ListOverviewHumans returns human agents owned by userID.
func (s *UIService) ListOverviewHumans(ctx context.Context, userID int64) ([]ports.UIOverviewHumanRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewHumans(ctx, userID)
}

// ListOverviewHumanThreadCounts returns per-thread message counts for human agents in the window.
func (s *UIService) ListOverviewHumanThreadCounts(ctx context.Context, agentIDs []int64, windowStart, recentCutoff time.Time) ([]ports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewHumanThreadCounts(ctx, agentIDs, windowStart, recentCutoff)
}

// ListOverviewActiveGuests returns active guest gateway rows in threads visible to userID.
func (s *UIService) ListOverviewActiveGuests(ctx context.Context, userID int64) ([]ports.UIOverviewGuestRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewActiveGuests(ctx, userID)
}

// ListHumanThreadParticipations returns current thread_participants pairs for human agentIDs.
func (s *UIService) ListHumanThreadParticipations(ctx context.Context, agentIDs []int64) ([]ports.UIHumanThreadParticipation, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListHumanThreadParticipations(ctx, agentIDs)
}

// ListOverviewGuestVolumes returns message counts for (agent_id, thread_id) guest pairs in the window.
func (s *UIService) ListOverviewGuestVolumes(ctx context.Context, agentIDs, threadIDs []int64, windowStart, recentCutoff time.Time) ([]ports.UIOverviewAgentThreadCountRow, error) {
	if len(agentIDs) == 0 || len(agentIDs) != len(threadIDs) {
		return nil, nil
	}
	return s.repo.ListOverviewGuestVolumes(ctx, agentIDs, threadIDs, windowStart, recentCutoff)
}
