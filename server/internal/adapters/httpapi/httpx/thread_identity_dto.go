package httpx

import (
	"strings"

	"odea/shared/apiv3"
)

// AgentIdentityResponse aliases apiv3.AgentIdentity so shared/ and httpapi/
// share the exact wire shape.
type AgentIdentityResponse = apiv3.AgentIdentity

func AgentIdentityToResponse(a AgentIdentityRow) *AgentIdentityResponse {
	out := &AgentIdentityResponse{
		AgentType:   a.AgentType,
		Handle:      PtrOf(a.Handle),
		Machine:     PtrOf(a.Machine),
		Name:        a.Name,
		Repo:        PtrOf(a.Repo),
		SessionCode: a.SessionCode,
		SessionID:   a.SessionID,
		SessionRole: a.SessionRole,
	}
	if a.DisplayName != "" {
		out.DisplayName = PtrOf(a.DisplayName)
	}
	return out
}

func AgentIdentityToJSONForViewer(a AgentIdentityRow, viewerUserID int64) *AgentIdentityResponse {
	out := AgentIdentityToResponse(a)
	isGuest := IsGatewayParticipant(a.AgentType, a.Machine, a.Handle)
	switch {
	case IsForeignOwner(viewerUserID, a.OwnerUserID):
		if !IsHumanAgentType(a.AgentType) && !isGuest {
			maskForeignIdentity(a, out)
		}
		out.Machine = nil
		out.Repo = nil
		out.External = true
	case isGuest:
		out.External = true
	default:
		setOwnedAccount(out, a)
	}
	return out
}

func maskForeignIdentity(a AgentIdentityRow, out *AgentIdentityResponse) {
	pub := a.PublicNameForForeign()
	out.Handle = nil
	out.Name = pub
	out.DisplayName = PtrOf(pub)
	out.PublicNameSource = PtrOf(a.PublicNameSourceForForeign())
	if a.OwnerDisplayName != "" {
		out.OwnerDisplayName = PtrOf(a.OwnerDisplayName)
	}
	if ref := a.PublicRefForForeign(); ref != "" {
		out.Ref = PtrOf(ref)
	}
	out.SessionCode = nil
}

func setOwnedAccount(out *AgentIdentityResponse, a AgentIdentityRow) {
	if a.ToolAccountID != nil && *a.ToolAccountID > 0 {
		out.ToolAccountID = PtrOf(*a.ToolAccountID)
	}
	if p := strings.TrimSpace(a.AccountProvider); p != "" {
		out.Provider = PtrOf(p)
	}
	if l := strings.TrimSpace(a.AccountLabel); l != "" {
		out.AccountLabel = PtrOf(l)
	}
	if a.Model != nil {
		if mv := strings.TrimSpace(*a.Model); mv != "" {
			out.Model = PtrOf(mv)
		}
	}
}

func BareIdentity(handle string) *AgentIdentityResponse {
	return &AgentIdentityResponse{Handle: PtrOf(handle), Machine: PtrOf(""), Name: handle, Repo: PtrOf("aucun")}
}
