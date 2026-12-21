package httpx

import (
	"context"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// MaskActorIdentitiesForViewer masks foreign non-human, non-gateway actor
// identities in place for viewerUserID using rd.
func MaskActorIdentitiesForViewer(ctx context.Context, rd *ReadModel, viewerUserID int64, targets ...*domain.ActorIdentity) {
	if rd == nil || viewerUserID <= 0 || len(targets) == 0 {
		return
	}
	ids := make([]int64, 0, len(targets))
	for _, a := range targets {
		if a != nil && a.AgentID > 0 {
			ids = append(ids, a.AgentID)
		}
	}
	if len(ids) == 0 {
		return
	}
	agentsMap, _ := rd.LookupAgentIdentities(ctx, viewerUserID, ids, nil)
	for _, a := range targets {
		if a == nil || a.AgentID <= 0 {
			continue
		}
		ident, ok := agentsMap[a.AgentID]
		if !ok {
			continue
		}
		if IsForeignOwner(viewerUserID, ident.OwnerUserID) && !IsHumanAgentType(ident.AgentType) && !IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
			a.Name = ident.PublicNameForForeign()
			a.Machine = ""
			a.Repo = ""
			a.SessionCode = ""
			a.External = true
			a.PublicNameSource = ident.PublicNameSourceForForeign()
			a.OwnerDisplayName = ident.OwnerDisplayName
			a.PublicRef = ident.PublicRefForForeign()
		}
	}
}

// ActorIdentityResponse aliases apiv3.ActorIdentity so shared/ and httpapi/
// share the exact wire shape.
type ActorIdentityResponse = apiv3.ActorIdentity

// ActorIdentityToJSON projects a domain.ActorIdentity onto the wire shape.
func ActorIdentityToJSON(a domain.ActorIdentity) ActorIdentityResponse {
	if a.External {
		return ActorIdentityResponse{
			AgentType:        FormatAgentTypeV3(a.AgentType),
			DisplayName:      PtrOf(a.Name),
			External:         PtrOf(true),
			Name:             a.Name,
			OwnerDisplayName: a.OwnerDisplayName,
			PublicNameSource: a.PublicNameSource,
			Ref:              a.PublicRef,
			SessionID:        a.SessionID,
			SessionRole:      a.SessionRole,
		}
	}
	return ActorIdentityResponse{
		AgentType:   FormatAgentTypeV3(a.AgentType),
		Handle:      PtrOf(a.Handle()),
		Machine:     PtrOf(a.Machine),
		Name:        a.Name,
		Repo:        PtrOf(a.Repo),
		SessionCode: PtrOf(a.SessionCode),
		SessionID:   a.SessionID,
		SessionRole: a.SessionRole,
	}
}
