package httpapi

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/ports"
)

type threadTeamMeta = ports.ThreadTeamMeta

func (rt *Router) lookupThreadTeams(ctx context.Context, teamIDs []int64) map[int64]threadTeamMeta {
	teams := make(map[int64]threadTeamMeta)
	if rt.deps.Messaging == nil || len(teamIDs) == 0 {
		return teams
	}
	teams, err := rt.deps.Messaging.LookupThreadTeams(ctx, teamIDs)
	if err != nil {
		return make(map[int64]threadTeamMeta)
	}
	teamTags, tagErr := rt.reads().LoadTeamContextTagsByIDs(ctx, teamIDs)
	if tagErr != nil {
		if rt.deps.Logger != nil {
			rt.deps.Logger.ErrorContext(ctx, "load thread team tags failed", "error", tagErr, "team_count", len(teamIDs))
		}
		return teams
	}
	for id, m := range teams {
		m.ContextTags = httpx.NonNilContextTags(teamTags[id])
		teams[id] = m
	}
	return teams
}

// threadTeamResponse is the team of a team-scoped thread. When the team could
// not be loaded only its id and an empty tag list are known.
type threadTeamResponse struct {
	ContextTags  []string `json:"context_tags"`
	ID           int64    `json:"id"`
	Name         *string  `json:"name"`
	OrgID        *int64   `json:"org_id"`
	OrgName      *string  `json:"org_name"`
	Organization *string  `json:"organization"`
}

func threadTeamJSON(scope string, teamID *int64, teamsMap map[int64]threadTeamMeta) *threadTeamResponse {
	if scope != "team" || teamID == nil || *teamID <= 0 {
		return nil
	}
	id := *teamID
	meta, ok := teamsMap[id]
	if !ok {
		return &threadTeamResponse{ContextTags: []string{}, ID: id}
	}
	return &threadTeamResponse{
		ContextTags:  httpx.NonNilContextTags(meta.ContextTags),
		ID:           meta.ID,
		Name:         httpx.NullableStrPtr(meta.Name),
		OrgID:        httpx.PtrOf(meta.OrgID),
		OrgName:      httpx.NullableStrPtr(meta.OrgName),
		Organization: httpx.NullableStrPtr(meta.OrgName),
	}
}
