package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

// ListUserTeamIDs returns the teams a user belongs to without being a guest of their organization.
func (s *UIService) ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.repo.ListUserTeamIDs(ctx, userID)
}

// ListTeamThreadRefs returns the non-archived threads of the teams.
func (s *UIService) ListTeamThreadRefs(ctx context.Context, teamIDs []int64) ([]ports.UITeamThreadRef, error) {
	return s.repo.ListTeamThreadRefs(ctx, teamIDs)
}

// ListUserTeamAvailabilities returns the availabilities of the user's own agents in the teams.
func (s *UIService) ListUserTeamAvailabilities(ctx context.Context, teamIDs []int64, userID int64) ([]ports.UITeamAvailabilityRef, error) {
	return s.repo.ListUserTeamAvailabilities(ctx, teamIDs, userID)
}

// ListThreadTeamNames returns the team name of each team-scoped thread.
func (s *UIService) ListThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	return s.repo.ListThreadTeamNames(ctx, threadIDs)
}

// ListAgentAvailabilityRefs returns the active "dispo:<id>" reference of each agent in a team.
func (s *UIService) ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string {
	return s.repo.ListAgentAvailabilityRefs(ctx, teamID, agentIDs, now)
}

// ListAgentAvailabilityRefsByTeams returns the active "dispo:<id>" reference of each agent
// keyed by teamID then agentID.
func (s *UIService) ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string {
	return s.repo.ListAgentAvailabilityRefsByTeams(ctx, teamIDs, agentIDs, now)
}

// ResolveTextRefs resolves the thread, message, document and deck ids a text mentions to
// the ones the viewer may see.
func (s *UIService) ResolveTextRefs(ctx context.Context, viewerUserID int64, targets ports.UITextRefTargets) ([]ports.UITextRefRow, error) {
	return s.repo.ResolveTextRefs(ctx, viewerUserID, targets)
}

// ListBreadcrumbs reads the breadcrumbs addressed to the caller, one past the limit.
func (s *UIService) ListBreadcrumbs(ctx context.Context, q ports.UIBreadcrumbQuery) ([]ports.UIBreadcrumbRow, error) {
	return s.repo.ListBreadcrumbs(ctx, q)
}

// GetSessionThreadReceipt returns what a session received of a thread, false when nothing.
func (s *UIService) GetSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, bool) {
	id, err := s.repo.GetSessionThreadReceipt(ctx, sessionID, threadID)
	return id, err == nil
}
