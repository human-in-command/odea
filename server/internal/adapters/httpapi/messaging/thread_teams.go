package messaging

import (
	"context"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type threadTeamMeta = messagingports.ThreadTeamMeta

func (h *Handler) lookupThreadTeams(ctx context.Context, teamIDs []int64) map[int64]threadTeamMeta {
	teams := make(map[int64]threadTeamMeta)
	if h.deps.Messaging == nil || len(teamIDs) == 0 {
		return teams
	}
	teams, err := h.deps.Messaging.LookupThreadTeams(ctx, teamIDs)
	if err != nil {
		return make(map[int64]threadTeamMeta)
	}
	needTags := false
	for _, m := range teams {
		if m.ContextTags == nil {
			needTags = true
			break
		}
	}
	if !needTags {
		return teams
	}
	teamTags, tagErr := h.reads().LoadTeamContextTagsByIDs(ctx, teamIDs)
	if tagErr != nil {
		if h.deps.Logger != nil {
			h.deps.Logger.ErrorContext(ctx, "load thread team tags failed", "error", tagErr, "team_count", len(teamIDs))
		}
		return teams
	}
	for id, m := range teams {
		m.ContextTags = httpx.NonNilContextTags(teamTags[id])
		teams[id] = m
	}
	return teams
}

// threadTeamResponse aliases apiv3.ThreadTeam.
type threadTeamResponse = apiv3.ThreadTeam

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
