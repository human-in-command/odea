package ui

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

// ListUserTeamIDs returns the teams a user belongs to without being a guest of their organization.
func (s *Service) ListUserTeamIDs(ctx context.Context, userID int64) ([]int64, error) {
	return s.stores.TeamVisibility.ListUserTeamIDs(ctx, userID)
}

// ListTeamThreadRefs returns the non-archived threads of the teams.
func (s *Service) ListTeamThreadRefs(ctx context.Context, teamIDs []int64) ([]uiports.UITeamThreadRef, error) {
	return s.stores.TeamVisibility.ListTeamThreadRefs(ctx, teamIDs)
}

// ListUserTeamAvailabilities returns the availabilities of the user's own agents in the teams.
func (s *Service) ListUserTeamAvailabilities(ctx context.Context, teamIDs []int64, userID int64) ([]uiports.UITeamAvailabilityRef, error) {
	return s.stores.TeamVisibility.ListUserTeamAvailabilities(ctx, teamIDs, userID)
}

// ListThreadTeamNames returns the team name of each team-scoped thread.
func (s *Service) ListThreadTeamNames(ctx context.Context, threadIDs []int64) (map[int64]string, error) {
	return s.stores.TeamVisibility.ListThreadTeamNames(ctx, threadIDs)
}

// ListAgentAvailabilityRefs returns the active "dispo:<id>" reference of each agent in a team.
func (s *Service) ListAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64, now time.Time) map[int64]string {
	return s.stores.TeamVisibility.ListAgentAvailabilityRefs(ctx, teamID, agentIDs, now)
}

// ListAgentAvailabilityRefsByTeams returns the active "dispo:<id>" reference of each agent
// keyed by teamID then agentID.
func (s *Service) ListAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64, now time.Time) map[int64]map[int64]string {
	return s.stores.TeamVisibility.ListAgentAvailabilityRefsByTeams(ctx, teamIDs, agentIDs, now)
}

// ResolveTextRefs resolves the thread, message, document and deck ids a text mentions to
// the ones the viewer may see.
func (s *Service) ResolveTextRefs(ctx context.Context, viewerUserID int64, targets uiports.UITextRefTargets) ([]uiports.UITextRefRow, error) {
	return s.stores.Visibility.ResolveTextRefs(ctx, viewerUserID, targets)
}

// ListBreadcrumbs reads the breadcrumbs addressed to the caller, one past the limit.
func (s *Service) ListBreadcrumbs(ctx context.Context, q uiports.UIBreadcrumbQuery) ([]uiports.UIBreadcrumbRow, error) {
	return s.stores.Visibility.ListBreadcrumbs(ctx, q)
}

// GetSessionThreadReceipt returns what a session received of a thread, false when nothing.
func (s *Service) GetSessionThreadReceipt(ctx context.Context, sessionID, threadID int64) (int64, bool) {
	id, err := s.stores.Visibility.GetSessionThreadReceipt(ctx, sessionID, threadID)
	return id, err == nil
}
