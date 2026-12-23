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

// ListMessageHistory returns the latest limit messages from since to until, until
// excluded, in threads visible to userID, newest first.
func (s *Service) ListMessageHistory(ctx context.Context, userID int64, since, until time.Time, limit int) ([]uiports.UIHistoryMessageRow, error) {
	return s.stores.OverviewThreads.ListMessageHistory(ctx, userID, since, until, limit)
}

// ListThreadSpans returns the visible threads open at any time from since to until.
func (s *Service) ListThreadSpans(ctx context.Context, userID int64, since, until time.Time, limit int) ([]uiports.UIThreadSpanRow, error) {
	return s.stores.OverviewThreads.ListThreadSpans(ctx, userID, since, until, limit)
}

// ListContextPoints returns the context measured by userID's own sessions from from to until.
func (s *Service) ListContextPoints(ctx context.Context, userID int64, from, until time.Time, step time.Duration) ([]uiports.UIContextPointRow, error) {
	return s.stores.OverviewThreads.ListContextPoints(ctx, userID, from, until, step)
}

// LoadOverviewThreadMeta returns the totals, participants, human members, next
// wakeups and guest counts of threadIDs in one read.
func (s *Service) LoadOverviewThreadMeta(ctx context.Context, threadIDs []int64) (uiports.UIOverviewThreadMeta, error) {
	if len(threadIDs) == 0 {
		return uiports.UIOverviewThreadMeta{}, nil
	}
	return s.stores.OverviewThreadMembers.LoadOverviewThreadMeta(ctx, threadIDs)
}

// ListOverviewThreadMessages returns non-system messages in threadIDs since windowStart.
func (s *Service) ListOverviewThreadMessages(ctx context.Context, threadIDs []int64, windowStart time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	if len(threadIDs) == 0 {
		return nil, nil
	}
	return s.stores.OverviewThreads.ListOverviewThreadMessages(ctx, threadIDs, windowStart)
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
