package httpapi

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// loadPendingInvites loads the invitations of a thread that await an answer:
// the agent invites the owner decides on, then the pending invitations.
func (rt *Router) loadPendingInvites(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]httpx.AgentIdentityRow) []pendingInviteResponse {
	invites := make([]pendingInviteResponse, 0)
	if rt.deps.Messaging == nil {
		return invites
	}
	invites = append(invites, rt.loadPendingAgentInvites(ctx, actor, threadID, agentsMap)...)
	invites = append(invites, rt.loadPendingInvitations(ctx, actor, threadID)...)
	return invites
}

// loadPendingAgentInvites loads the agent invites awaiting the owner's decision.
func (rt *Router) loadPendingAgentInvites(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]httpx.AgentIdentityRow) []pendingInviteResponse {
	raws, err := rt.deps.Messaging.ListPendingAgentInvites(ctx, threadID)
	if err != nil {
		return nil
	}
	var foreignAgentIDs []int64
	for _, r := range raws {
		if httpx.IsForeignOwner(actor.UserID, r.OwnerUserID) && !domain.IsHumanAgentType(r.AgentType) {
			foreignAgentIDs = append(foreignAgentIDs, r.TargetAgentID)
		}
	}
	pubNames := rt.reads().ResolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	out := make([]pendingInviteResponse, 0, len(raws))
	for _, r := range raws {
		displayName := r.TargetAgentName
		var pubSrc *string
		if httpx.IsForeignOwner(actor.UserID, r.OwnerUserID) && !domain.IsHumanAgentType(r.AgentType) {
			pn, ok := pubNames[r.TargetAgentID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: r.OwnerName,
					AgentType:        r.AgentType,
				})
			}
			displayName = pn.Name
			pubSrc = httpx.PtrOf(pn.Source)
		}
		reqHandle := rt.inviteRequesterHandle(ctx, actor.UserID, r, agentsMap)
		out = append(out, pendingInviteResponse{
			Agent:            displayName,
			CanDecide:        httpx.PtrOf(actor.Kind == domain.ActorOperator && actor.UserID > 0 && r.OwnerUserID == actor.UserID),
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339Nano),
			ID:               r.ID,
			OwnerName:        httpx.PtrOf(r.OwnerName),
			OwnerUserID:      httpx.PtrOf(r.OwnerUserID),
			PublicNameSource: pubSrc,
			RequesterHandle:  httpx.PtrOf(reqHandle),
			TargetAgentID:    r.TargetAgentID,
			TargetAgentName:  displayName,
		})
	}
	return out
}

// inviteRequesterHandle is who asked for the invite: a foreign agent shows its
// public name, and a requester the page does not know is masked by lookup.
func (rt *Router) inviteRequesterHandle(ctx context.Context, viewerUserID int64, r ports.RawAgentInvite, agentsMap map[int64]httpx.AgentIdentityRow) string {
	if r.ReqAgentID <= 0 {
		return r.ReqH
	}
	ident, ok := agentsMap[r.ReqAgentID]
	if !ok {
		return rt.reads().MaskAgentHandleForViewer(ctx, viewerUserID, r.ReqAgentID, r.ReqH)
	}
	if httpx.IsForeignOwner(viewerUserID, ident.OwnerUserID) && !domain.IsHumanAgentType(ident.AgentType) && !httpx.IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		return ident.PublicNameForForeign()
	}
	return r.ReqH
}

// loadPendingInvitations loads the invitations of agents that have not
// answered yet.
func (rt *Router) loadPendingInvitations(ctx context.Context, actor domain.Actor, threadID int64) []pendingInviteResponse {
	raws, err := rt.deps.Messaging.ListPendingInvitations(ctx, threadID)
	if err != nil {
		return nil
	}
	var foreignAgentIDs []int64
	for _, r := range raws {
		if httpx.IsForeignOwner(actor.UserID, r.OwnerUID) && !domain.IsHumanAgentType(r.AgType) {
			foreignAgentIDs = append(foreignAgentIDs, r.AgID)
		}
	}
	pubNames := rt.reads().ResolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	out := make([]pendingInviteResponse, 0, len(raws))
	for _, r := range raws {
		agentLabel := r.AgName
		targetName := r.AgName
		var pubSrc *string
		if actor.UserID > 0 && r.OwnerUID == actor.UserID {
			agentLabel = r.AgName + "@" + r.MachName
		} else if httpx.IsForeignOwner(actor.UserID, r.OwnerUID) && !domain.IsHumanAgentType(r.AgType) {
			pn, ok := pubNames[r.AgID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: r.OwnerName,
					AgentType:        r.AgType,
				})
			}
			agentLabel = pn.Name
			targetName = pn.Name
			pubSrc = httpx.PtrOf(pn.Source)
		}
		out = append(out, pendingInviteResponse{
			Agent:            agentLabel,
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:        httpx.PtrOf(r.ExpiresAt.UTC().Format(time.RFC3339Nano)),
			ID:               r.ID,
			PublicNameSource: pubSrc,
			State:            "pending",
			TargetAgentID:    r.AgID,
			TargetAgentName:  targetName,
		})
	}
	return out
}
