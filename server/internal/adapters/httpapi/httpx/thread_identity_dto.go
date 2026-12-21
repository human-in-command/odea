package httpx

import (
	"strings"

	"odea/shared/apiv3"
)

// AgentIdentityResponse wraps apiv3.AgentIdentity to satisfy the local
// messageAuthor and announcementTakenBy marker interfaces.
type AgentIdentityResponse struct {
	apiv3.AgentIdentity
}

func (*AgentIdentityResponse) isMessageAuthor()       {}
func (*AgentIdentityResponse) isAnnouncementTakenBy() {}

// AgentIdentityToResponse is the agent as its own owner sees it.
func AgentIdentityToResponse(a AgentIdentityRow) *AgentIdentityResponse {
	out := &AgentIdentityResponse{
		AgentIdentity: apiv3.AgentIdentity{
			AgentType:   a.AgentType,
			Handle:      PtrOf(a.Handle),
			Machine:     PtrOf(a.Machine),
			Name:        a.Name,
			Repo:        PtrOf(a.Repo),
			SessionCode: a.SessionCode,
			SessionID:   a.SessionID,
			SessionRole: a.SessionRole,
		},
	}
	if a.DisplayName != "" {
		out.DisplayName = PtrOf(a.DisplayName)
	}
	return out
}

// AgentIdentityToJSONForViewer is the agent as the viewer may see it: a foreign agent shows
// only its public name, a guest is marked external, and an own agent adds the
// account of its session.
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
		out.setOwnedAccount(a)
	}
	return out
}

// maskForeignIdentity replaces what identifies a foreign agent by its public
// name.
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

// setOwnedAccount adds the account of the session of an own agent, each key
// only when set.
func (out *AgentIdentityResponse) setOwnedAccount(a AgentIdentityRow) {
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

// BareIdentity is the identity of an agent the page does not know, built from
// the handle it was signed with.
func BareIdentity(handle string) *AgentIdentityResponse {
	return &AgentIdentityResponse{AgentIdentity: apiv3.AgentIdentity{Handle: PtrOf(handle), Machine: PtrOf(""), Name: handle, Repo: PtrOf("aucun")}}
}
