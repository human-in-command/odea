package httpx

import "strings"

// AgentIdentityResponse is how an agent shows to a viewer: who they are, and,
// for their own agents, the account behind the session. Keys are in
// alphabetical order, the order the old map encoder wrote them in.
type AgentIdentityResponse struct {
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

func (*AgentIdentityResponse) isMessageAuthor()       {}
func (*AgentIdentityResponse) isAnnouncementTakenBy() {}

// AgentIdentityToResponse is the agent as its own owner sees it.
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
	return &AgentIdentityResponse{Handle: PtrOf(handle), Machine: PtrOf(""), Name: handle, Repo: PtrOf("aucun")}
}
