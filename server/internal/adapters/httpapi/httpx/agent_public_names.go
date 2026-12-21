package httpx

import (
	"context"

	"odea/server/internal/domain"
)

// ResolvePublicAgentNames delegates batch public-name resolution to the single
// PostgreSQL-backed ports.PublicAgentNameResolver implementation.
func (rd *ReadModel) ResolvePublicAgentNames(
	ctx context.Context,
	agentIDs []int64,
	sessionByAgent map[int64]int64,
) map[int64]domain.PublicAgentName {
	uniqueIDs := DedupePositiveIDsHTTP(agentIDs)
	if len(uniqueIDs) == 0 {
		return map[int64]domain.PublicAgentName{}
	}
	if cache := rd.nameCache(ctx); cache != nil {
		return cache.ResolveWithCache(uniqueIDs, sessionByAgent, func(ids []int64, sessions map[int64]int64) map[int64]domain.PublicAgentName {
			return rd.resolvePublicAgentNamesUncached(ctx, ids, sessions)
		})
	}
	return rd.resolvePublicAgentNamesUncached(ctx, uniqueIDs, sessionByAgent)
}

func (rd *ReadModel) resolvePublicAgentNamesUncached(
	ctx context.Context,
	uniqueIDs []int64,
	sessionByAgent map[int64]int64,
) map[int64]domain.PublicAgentName {
	if rd.PublicAgentNames != nil {
		if res := rd.PublicAgentNames.ResolvePublicAgentNames(ctx, uniqueIDs, sessionByAgent); res != nil {
			return res
		}
	}
	if rd.Messaging != nil {
		if res := rd.Messaging.ResolvePublicAgentNames(ctx, uniqueIDs, sessionByAgent); res != nil {
			return res
		}
	}
	return map[int64]domain.PublicAgentName{}
}

// ResolveThreadAgentIDsByRefs delegates thread-scoped legacy handle and bare
// agent name resolution to the single PostgreSQL-backed port so homonymous
// agents from unrelated threads/owners can never collide.
func (rd *ReadModel) ResolveThreadAgentIDsByRefs(ctx context.Context, threadID int64, handles []string, bareNames []string) []int64 {
	if threadID <= 0 || (len(handles) == 0 && len(bareNames) == 0) {
		return nil
	}
	if rd.PublicAgentNames != nil {
		return rd.PublicAgentNames.ResolveThreadAgentIDsByRefs(ctx, threadID, handles, bareNames)
	}
	if rd.Messaging != nil {
		return rd.Messaging.ResolveThreadAgentIDsByRefs(ctx, threadID, handles, bareNames)
	}
	return nil
}

// MaskAgentHandleForViewer returns the public display name for a foreign
// non-human non-guest agent, or fallbackHandle unchanged for the owner,
// humans, and guests.
func (rd *ReadModel) MaskAgentHandleForViewer(ctx context.Context, viewerUserID, agentID int64, fallbackHandle string) string {
	if viewerUserID <= 0 || agentID <= 0 || !rd.DBReady {
		return fallbackHandle
	}
	agentsMap, _ := rd.LookupAgentIdentities(ctx, viewerUserID, []int64{agentID}, nil)
	if ident, ok := agentsMap[agentID]; ok && IsForeignOwner(viewerUserID, ident.OwnerUserID) && !IsHumanAgentType(ident.AgentType) && !IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		return ident.PublicNameForForeign()
	}
	return fallbackHandle
}

// LookupAgentAvailabilityRefs returns active "dispo:<id>" references for the
// given agent IDs in teamID (empty map when teamID <= 0).
func (rd *ReadModel) LookupAgentAvailabilityRefs(ctx context.Context, teamID int64, agentIDs []int64) map[int64]string {
	out := make(map[int64]string)
	if rd.UI == nil || teamID <= 0 || len(agentIDs) == 0 {
		return out
	}
	return rd.UI.ListAgentAvailabilityRefs(ctx, teamID, agentIDs, rd.Clock.Now().UTC())
}

// LookupAgentAvailabilityRefsByTeams returns active "dispo:<id>" references keyed
// by teamID then agentID.
func (rd *ReadModel) LookupAgentAvailabilityRefsByTeams(ctx context.Context, teamIDs []int64, agentIDs []int64) map[int64]map[int64]string {
	out := make(map[int64]map[int64]string)
	if rd.UI == nil || len(teamIDs) == 0 || len(agentIDs) == 0 {
		return out
	}
	return rd.UI.ListAgentAvailabilityRefsByTeams(ctx, teamIDs, agentIDs, rd.Clock.Now().UTC())
}

// PublicAgentRef returns "dispo:<n>" when the agent has an active team
// availability in the context, otherwise the opaque thread-scoped "agent:<id>".
func PublicAgentRef(teamAvailRefs map[int64]string, agentID int64) string {
	if teamAvailRefs != nil {
		if ref := teamAvailRefs[agentID]; ref != "" {
			return ref
		}
	}
	return domain.FormatPublicAgentRef(agentID)
}

func DedupePositiveIDsHTTP(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
