package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// ListForYouDisconnections returns disconnected tool alerts for machines owned by userID.
func (s *UIService) ListForYouDisconnections(ctx context.Context, userID int64) ([]ports.UIForYouDisconnectionRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouDisconnections(ctx, userID)
}

// ListForYouPendingAgentInvites returns pending team invitations targeting agents owned by userID.
func (s *UIService) ListForYouPendingAgentInvites(ctx context.Context, userID int64) ([]ports.UIForYouAgentInviteRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouPendingAgentInvites(ctx, userID)
}

// ListForYouGatewayProposals returns pending guest gateway proposals in threads visible to userID.
func (s *UIService) ListForYouGatewayProposals(ctx context.Context, userID int64) ([]ports.UIForYouGatewayProposalRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouGatewayProposals(ctx, userID)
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
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouJoinRequests(ctx, userID, since)
}

// ListForYouNewLogins returns unseen new-IP logins for userID.
func (s *UIService) ListForYouNewLogins(ctx context.Context, userID int64) ([]ports.UIForYouLoginRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouNewLogins(ctx, userID)
}

// ListForYouFactorChanges returns unseen auth factor change alerts for userID.
func (s *UIService) ListForYouFactorChanges(ctx context.Context, userID int64) ([]ports.UIForYouFactorChangeRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouFactorChanges(ctx, userID)
}

// ListForYouOpenPermissions returns open non-expired permission requests for userID's active sessions.
func (s *UIService) ListForYouOpenPermissions(ctx context.Context, userID int64, now time.Time) ([]ports.UIForYouPermissionRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouOpenPermissions(ctx, userID, now)
}

// ListForYouCompactions returns open compaction actions for userID's active sessions.
func (s *UIService) ListForYouCompactions(ctx context.Context, userID int64) ([]ports.UIForYouCompactionRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouCompactions(ctx, userID)
}

// ListForYouContextSessions returns active sessions with measured context usage for userID.
func (s *UIService) ListForYouContextSessions(ctx context.Context, userID int64) ([]ports.UIForYouContextSessionRow, error) {
	if userID <= 0 {
		return nil, nil
	}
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
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListForYouOpenThreads(ctx, userID)
}
