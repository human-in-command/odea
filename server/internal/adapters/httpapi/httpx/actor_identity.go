package httpx

import (
	"context"

	"odea/server/internal/domain"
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

// ActorIdentityResponse is the actor identity wire shape. Fields follow the
// sorted JSON names, the order the former map encoder used. An external actor
// shows its public name only: handle, machine, repo and session code are null,
// and the owner and reference keys appear only when set. An internal actor never
// carries the external keys.
type ActorIdentityResponse struct {
	AgentType        string  `json:"agent_type"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         *bool   `json:"external,omitempty"`
	Handle           *string `json:"handle"`
	Machine          *string `json:"machine"`
	Name             string  `json:"name"`
	OwnerDisplayName string  `json:"owner_display_name,omitempty"`
	PublicNameSource string  `json:"public_name_source,omitempty"`
	Ref              string  `json:"ref,omitempty"`
	Repo             *string `json:"repo"`
	SessionCode      *string `json:"session_code"`
	SessionID        *int64  `json:"session_id"`
	SessionRole      string  `json:"session_role"`
}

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
