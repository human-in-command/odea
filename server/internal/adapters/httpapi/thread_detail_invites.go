package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// loadPendingInvites loads the invitations of a thread that await an answer:
// the agent invites the owner decides on, then the pending invitations.
func (rt *Router) loadPendingInvites(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]agentIdentityRow) []pendingInviteResponse {
	invites := make([]pendingInviteResponse, 0)
	if rt.deps.Messaging == nil {
		return invites
	}
	invites = append(invites, rt.loadPendingAgentInvites(ctx, actor, threadID, agentsMap)...)
	invites = append(invites, rt.loadPendingInvitations(ctx, actor, threadID)...)
	return invites
}

// loadPendingAgentInvites loads the agent invites awaiting the owner's decision.
func (rt *Router) loadPendingAgentInvites(ctx context.Context, actor domain.Actor, threadID int64, agentsMap map[int64]agentIdentityRow) []pendingInviteResponse {
	raws, err := rt.deps.Messaging.ListPendingAgentInvites(ctx, threadID)
	if err != nil {
		return nil
	}
	var foreignAgentIDs []int64
	for _, r := range raws {
		if isForeignOwner(actor.UserID, r.OwnerUserID) && !domain.IsHumanAgentType(r.AgentType) {
			foreignAgentIDs = append(foreignAgentIDs, r.TargetAgentID)
		}
	}
	pubNames := rt.resolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	out := make([]pendingInviteResponse, 0, len(raws))
	for _, r := range raws {
		displayName := r.TargetAgentName
		var pubSrc *string
		if isForeignOwner(actor.UserID, r.OwnerUserID) && !domain.IsHumanAgentType(r.AgentType) {
			pn, ok := pubNames[r.TargetAgentID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: r.OwnerName,
					AgentType:        r.AgentType,
				})
			}
			displayName = pn.Name
			pubSrc = ptrOf(pn.Source)
		}
		reqHandle := rt.inviteRequesterHandle(ctx, actor.UserID, r, agentsMap)
		out = append(out, pendingInviteResponse{
			Agent:            displayName,
			CanDecide:        ptrOf(actor.Kind == domain.ActorOperator && actor.UserID > 0 && r.OwnerUserID == actor.UserID),
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339Nano),
			ID:               r.ID,
			OwnerName:        ptrOf(r.OwnerName),
			OwnerUserID:      ptrOf(r.OwnerUserID),
			PublicNameSource: pubSrc,
			RequesterHandle:  ptrOf(reqHandle),
			TargetAgentID:    r.TargetAgentID,
			TargetAgentName:  displayName,
		})
	}
	return out
}

// inviteRequesterHandle is who asked for the invite: a foreign agent shows its
// public name, and a requester the page does not know is masked by lookup.
func (rt *Router) inviteRequesterHandle(ctx context.Context, viewerUserID int64, r ports.RawAgentInvite, agentsMap map[int64]agentIdentityRow) string {
	if r.ReqAgentID <= 0 {
		return r.ReqH
	}
	ident, ok := agentsMap[r.ReqAgentID]
	if !ok {
		return rt.maskAgentHandleForViewer(ctx, viewerUserID, r.ReqAgentID, r.ReqH)
	}
	if isForeignOwner(viewerUserID, ident.OwnerUserID) && !domain.IsHumanAgentType(ident.AgentType) && !isGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
		return ident.publicNameForForeign()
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
		if isForeignOwner(actor.UserID, r.OwnerUID) && !domain.IsHumanAgentType(r.AgType) {
			foreignAgentIDs = append(foreignAgentIDs, r.AgID)
		}
	}
	pubNames := rt.resolvePublicAgentNames(ctx, foreignAgentIDs, nil)
	out := make([]pendingInviteResponse, 0, len(raws))
	for _, r := range raws {
		agentLabel := r.AgName
		targetName := r.AgName
		var pubSrc *string
		if actor.UserID > 0 && r.OwnerUID == actor.UserID {
			agentLabel = r.AgName + "@" + r.MachName
		} else if isForeignOwner(actor.UserID, r.OwnerUID) && !domain.IsHumanAgentType(r.AgType) {
			pn, ok := pubNames[r.AgID]
			if !ok {
				pn = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
					OwnerDisplayName: r.OwnerName,
					AgentType:        r.AgType,
				})
			}
			agentLabel = pn.Name
			targetName = pn.Name
			pubSrc = ptrOf(pn.Source)
		}
		out = append(out, pendingInviteResponse{
			Agent:            agentLabel,
			CreatedAt:        r.CreatedAt.UTC().Format(time.RFC3339Nano),
			ExpiresAt:        ptrOf(r.ExpiresAt.UTC().Format(time.RFC3339Nano)),
			ID:               r.ID,
			PublicNameSource: pubSrc,
			State:            "pending",
			TargetAgentID:    r.AgID,
			TargetAgentName:  targetName,
		})
	}
	return out
}
