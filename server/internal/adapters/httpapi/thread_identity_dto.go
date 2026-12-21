package httpapi

import (
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
)

// agentIdentityResponse is how an agent shows to a viewer: who they are, and,
// for their own agents, the account behind the session. Keys are in
// alphabetical order, the order the old map encoder wrote them in.
type agentIdentityResponse struct {
	AccountLabel     *string `json:"account_label,omitempty"`
	AgentType        string  `json:"agent_type"`
	DisplayName      *string `json:"display_name,omitempty"`
	External         bool    `json:"external,omitempty"`
	Handle           *string `json:"handle"`
	Machine          *string `json:"machine"`
	Model            *string `json:"model,omitempty"`
	Name             string  `json:"name"`
	OwnerDisplayName *string `json:"owner_display_name,omitempty"`
	Provider         *string `json:"provider,omitempty"`
	PublicNameSource *string `json:"public_name_source,omitempty"`
	Ref              *string `json:"ref,omitempty"`
	Repo             *string `json:"repo"`
	SessionCode      *string `json:"session_code"`
	SessionID        *int64  `json:"session_id"`
	SessionRole      *string `json:"session_role"`
	ToolAccountID    *int64  `json:"tool_account_id,omitempty"`
}

func (*agentIdentityResponse) isMessageAuthor()       {}
func (*agentIdentityResponse) isAnnouncementTakenBy() {}

// agentIdentityToResponse is the agent as its own owner sees it.
func agentIdentityToResponse(a httpx.AgentIdentityRow) *agentIdentityResponse {
	out := &agentIdentityResponse{
		AgentType:   a.AgentType,
		Handle:      httpx.PtrOf(a.Handle),
		Machine:     httpx.PtrOf(a.Machine),
		Name:        a.Name,
		Repo:        httpx.PtrOf(a.Repo),
		SessionCode: a.SessionCode,
		SessionID:   a.SessionID,
		SessionRole: a.SessionRole,
	}
	if a.DisplayName != "" {
		out.DisplayName = httpx.PtrOf(a.DisplayName)
	}
	return out
}

// agentIdentityToJSONForViewer is the agent as the viewer may see it: a foreign agent shows
// only its public name, a guest is marked external, and an own agent adds the
// account of its session.
func agentIdentityToJSONForViewer(a httpx.AgentIdentityRow, viewerUserID int64) *agentIdentityResponse {
	out := agentIdentityToResponse(a)
	isGuest := httpx.IsGatewayParticipant(a.AgentType, a.Machine, a.Handle)
	switch {
	case httpx.IsForeignOwner(viewerUserID, a.OwnerUserID):
		if !httpx.IsHumanAgentType(a.AgentType) && !isGuest {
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
func maskForeignIdentity(a httpx.AgentIdentityRow, out *agentIdentityResponse) {
	pub := a.PublicNameForForeign()
	out.Handle = nil
	out.Name = pub
	out.DisplayName = httpx.PtrOf(pub)
	out.PublicNameSource = httpx.PtrOf(a.PublicNameSourceForForeign())
	if a.OwnerDisplayName != "" {
		out.OwnerDisplayName = httpx.PtrOf(a.OwnerDisplayName)
	}
	if ref := a.PublicRefForForeign(); ref != "" {
		out.Ref = httpx.PtrOf(ref)
	}
	out.SessionCode = nil
}

// setOwnedAccount adds the account of the session of an own agent, each key
// only when set.
func (out *agentIdentityResponse) setOwnedAccount(a httpx.AgentIdentityRow) {
	if a.ToolAccountID != nil && *a.ToolAccountID > 0 {
		out.ToolAccountID = httpx.PtrOf(*a.ToolAccountID)
	}
	if p := strings.TrimSpace(a.AccountProvider); p != "" {
		out.Provider = httpx.PtrOf(p)
	}
	if l := strings.TrimSpace(a.AccountLabel); l != "" {
		out.AccountLabel = httpx.PtrOf(l)
	}
	if a.Model != nil {
		if mv := strings.TrimSpace(*a.Model); mv != "" {
			out.Model = httpx.PtrOf(mv)
		}
	}
}

// bareIdentity is the identity of an agent the page does not know, built from
// the handle it was signed with.
func bareIdentity(handle string) *agentIdentityResponse {
	return &agentIdentityResponse{Handle: httpx.PtrOf(handle), Machine: httpx.PtrOf(""), Name: handle, Repo: httpx.PtrOf("aucun")}
}
