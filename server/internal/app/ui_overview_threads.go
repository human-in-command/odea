package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// ListOverviewThreads returns visible open threads plus non-archived closed threads active in the window.
func (s *UIService) ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]ports.UIOverviewThreadRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewThreads(ctx, userID, windowStart, allTime)
}

// ListOverviewThreadTotals returns total non-system message counts keyed by thread ID.
func (s *UIService) ListOverviewThreadTotals(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	if len(threadIDs) == 0 {
		return map[int64]int{}, nil
	}
	return s.repo.ListOverviewThreadTotals(ctx, threadIDs)
}

// ListOverviewThreadMessages returns non-system messages in threadIDs since windowStart.
func (s *UIService) ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]ports.UIOverviewThreadMessageRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewThreadMessages(ctx, threadIDs, windowStart)
}

// ListOverviewThreadParticipants returns open or hibernated session participants for threadIDs.
func (s *UIService) ListOverviewThreadParticipants(ctx context.Context, threadIDs []int64) ([]ports.UIOverviewThreadParticipantRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewThreadParticipants(ctx, threadIDs)
}

// ListOverviewThreadHumanMembers returns human participants for threadIDs.
func (s *UIService) ListOverviewThreadHumanMembers(ctx context.Context, threadIDs []int64) ([]ports.UIOverviewHumanMemberRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewThreadHumanMembers(ctx, threadIDs)
}

// ListOverviewThreadWakeups returns the next active wakeup keyed by thread ID.
func (s *UIService) ListOverviewThreadWakeups(ctx context.Context, threadIDs []int64) (map[int64]ports.UIOverviewThreadWakeupRow, error) {
	if len(threadIDs) == 0 {
		return map[int64]ports.UIOverviewThreadWakeupRow{}, nil
	}
	return s.repo.ListOverviewThreadWakeups(ctx, threadIDs)
}

// ListOverviewThreadGuestCounts returns active guest gateway counts keyed by thread ID.
func (s *UIService) ListOverviewThreadGuestCounts(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	if len(threadIDs) == 0 {
		return map[int64]int{}, nil
	}
	return s.repo.ListOverviewThreadGuestCounts(ctx, threadIDs)
}

// ListOverviewThreadLast3 returns up to three latest non-system messages per thread ID.
func (s *UIService) ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]ports.UIOverviewLast3Row, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewThreadLast3(ctx, threadIDs)
}

// ListOverviewAvailabilities returns active team availabilities visible to userID.
func (s *UIService) ListOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) ([]ports.UIOverviewAvailabilityRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewAvailabilities(ctx, userID, now)
}

// ListOverviewUserTeams returns non-guest team memberships of userID.
func (s *UIService) ListOverviewUserTeams(ctx context.Context, userID int64) ([]ports.UIOverviewUserTeamRow, error) {
	if userID <= 0 {
		return nil, nil
	}
	return s.repo.ListOverviewUserTeams(ctx, userID)
}

// ListOverviewTeamMembers returns members and machine availability for teamIDs.
func (s *UIService) ListOverviewTeamMembers(ctx context.Context, teamIDs []int64) ([]ports.UIOverviewTeamMemberRow, error) {
	if len(teamIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewTeamMembers(ctx, teamIDs)
}

// ListOverviewOrgCounts returns member and team counts for orgIDs.
func (s *UIService) ListOverviewOrgCounts(ctx context.Context, orgIDs []int64) ([]ports.UIOverviewOrgCountRow, error) {
	if len(orgIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListOverviewOrgCounts(ctx, orgIDs)
}

// ListSessionThreadLinks returns distinct (session_id, thread_id) participation pairs for sessionIDs.
func (s *UIService) ListSessionThreadLinks(ctx context.Context, sessionIDs []int64) ([]ports.UISessionThreadLink, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListSessionThreadLinks(ctx, sessionIDs)
}
