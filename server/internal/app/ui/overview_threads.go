package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListOverviewThreads returns visible open threads plus non-archived closed threads active in the window.
func (s *Service) ListOverviewThreads(ctx context.Context, userID int64, windowStart time.Time, allTime bool) ([]uiports.UIOverviewThreadRow, error) {
	return s.stores.OverviewThreads.ListOverviewThreads(ctx, userID, windowStart, allTime)
}

// ListOverviewThreadTotals returns total non-system message counts keyed by thread ID.
func (s *Service) ListOverviewThreadTotals(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	if len(threadIDs) == 0 {
		return map[int64]int{}, nil
	}
	return s.stores.OverviewThreads.ListOverviewThreadTotals(ctx, threadIDs)
}

// ListOverviewThreadMessages returns non-system messages in threadIDs since windowStart.
func (s *Service) ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewThreads.ListOverviewThreadMessages(ctx, threadIDs, windowStart)
}

// ListOverviewThreadParticipants returns open or hibernated session participants for threadIDs.
func (s *Service) ListOverviewThreadParticipants(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewThreadParticipantRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewThreadMembers.ListOverviewThreadParticipants(ctx, threadIDs)
}

// ListOverviewThreadHumanMembers returns human participants for threadIDs.
func (s *Service) ListOverviewThreadHumanMembers(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewHumanMemberRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewThreadMembers.ListOverviewThreadHumanMembers(ctx, threadIDs)
}

// ListOverviewThreadWakeups returns the next active wakeup keyed by thread ID.
func (s *Service) ListOverviewThreadWakeups(ctx context.Context, threadIDs []int64) (map[int64]uiports.UIOverviewThreadWakeupRow, error) {
	if len(threadIDs) == 0 {
		return map[int64]uiports.UIOverviewThreadWakeupRow{}, nil
	}
	return s.stores.OverviewThreadMembers.ListOverviewThreadWakeups(ctx, threadIDs)
}

// ListOverviewThreadGuestCounts returns active guest gateway counts keyed by thread ID.
func (s *Service) ListOverviewThreadGuestCounts(ctx context.Context, threadIDs []int64) (map[int64]int, error) {
	if len(threadIDs) == 0 {
		return map[int64]int{}, nil
	}
	return s.stores.OverviewThreadMembers.ListOverviewThreadGuestCounts(ctx, threadIDs)
}

// ListOverviewThreadLast3 returns up to three latest non-system messages per thread ID.
func (s *Service) ListOverviewThreadLast3(ctx context.Context, threadIDs []int64) ([]uiports.UIOverviewLast3Row, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewThreads.ListOverviewThreadLast3(ctx, threadIDs)
}

// ListOverviewAvailabilities returns active team availabilities visible to userID.
func (s *Service) ListOverviewAvailabilities(ctx context.Context, userID int64, now time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	return s.stores.OverviewSharing.ListOverviewAvailabilities(ctx, userID, now)
}

// ListOverviewUserTeams returns non-guest team memberships of userID.
func (s *Service) ListOverviewUserTeams(ctx context.Context, userID int64) ([]uiports.UIOverviewUserTeamRow, error) {
	return s.stores.OverviewSharing.ListOverviewUserTeams(ctx, userID)
}

// ListOverviewTeamMembers returns members and machine availability for teamIDs.
func (s *Service) ListOverviewTeamMembers(ctx context.Context, teamIDs []int64) ([]uiports.UIOverviewTeamMemberRow, error) {
	if len(teamIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSharing.ListOverviewTeamMembers(ctx, teamIDs)
}

// ListOverviewOrgCounts returns member and team counts for orgIDs.
func (s *Service) ListOverviewOrgCounts(ctx context.Context, orgIDs []int64) ([]uiports.UIOverviewOrgCountRow, error) {
	if len(orgIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSharing.ListOverviewOrgCounts(ctx, orgIDs)
}

// ListSessionThreadLinks returns distinct (session_id, thread_id) participation pairs for sessionIDs.
func (s *Service) ListSessionThreadLinks(ctx context.Context, sessionIDs []int64) ([]uiports.UISessionThreadLink, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewSharing.ListSessionThreadLinks(ctx, sessionIDs)
}
