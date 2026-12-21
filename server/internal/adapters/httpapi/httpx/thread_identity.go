package httpx

import (
	"strings"

	"odea/server/internal/domain"
)

type AgentIdentityRow struct {
	AgentID                         int64
	Handle                          string
	Name                            string
	DisplayName                     string
	PublicName                      string
	PublicNameSource                string
	OwnerDisplayName                string
	PublicRef                       string
	Machine                         string
	AgentType                       string
	Repo                            string
	OwnerUserID                     int64
	SessionID, ToolAccountID        *int64
	SessionCode, SessionRole, Model *string
	AccountProvider, AccountLabel   string
}

func (a AgentIdentityRow) PublicNameForForeign() string {
	if s := strings.TrimSpace(a.PublicName); s != "" {
		return s
	}
	return domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
		OwnerDisplayName: a.OwnerDisplayName,
		AgentType:        a.AgentType,
	}).Name
}

func (a AgentIdentityRow) PublicNameSourceForForeign() string {
	if s := strings.TrimSpace(a.PublicNameSource); s != "" {
		return s
	}
	return domain.PublicNameSourceFallback
}

func (a AgentIdentityRow) PublicRefForForeign() string {
	if s := strings.TrimSpace(a.PublicRef); s != "" {
		return s
	}
	return domain.FormatPublicAgentRef(a.AgentID)
}

func IsForeignOwner(viewerUserID, ownerUserID int64) bool {
	return viewerUserID > 0 && ownerUserID > 0 && ownerUserID != viewerUserID
}

func IsHumanAgentType(t string) bool {
	return domain.IsHumanAgentType(t)
}

func IsGatewayParticipant(agentType, machine, handle string) bool {
	if domain.IsGatewayAgentType(agentType) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(machine), "gateway") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(handle)), "@gateway")
}

func FormatAgentTypeV3(t string) string {
	return t
}

func ParticipantHandleV3(p domain.ThreadParticipant, agentsMap map[int64]AgentIdentityRow) string {
	if ident, ok := agentsMap[p.AgentID]; ok && ident.Handle != "" {
		return ident.Handle
	}
	if IsHumanAgentType(p.AgentType) {
		return domain.FormatHumanHandle(p.AgentName)
	}
	return p.Handle()
}

func MaskReactionsForViewer(list []domain.Reaction, viewerUserID int64, agentsMap map[int64]AgentIdentityRow) []domain.Reaction {
	if len(list) == 0 || viewerUserID <= 0 {
		return list
	}
	out := make([]domain.Reaction, len(list))
	for i, r := range list {
		if ident, ok := agentsMap[r.AgentID]; ok && IsForeignOwner(viewerUserID, ident.OwnerUserID) && !IsHumanAgentType(ident.AgentType) && !IsGatewayParticipant(ident.AgentType, ident.Machine, ident.Handle) {
			r.AgentName = ident.PublicNameForForeign()
			r.MachineName = ""
			r.SessionCode = ""
		}
		out[i] = r
	}
	return out
}

func MaskSignatureForViewer(sig string, own bool) string {
	if own || sig == "" {
		return sig
	}
	if strings.HasPrefix(sig, "operateur:") || strings.HasPrefix(sig, "operator:") {
		return "operator"
	}
	if idx := strings.LastIndexByte(sig, '@'); idx >= 0 {
		return sig[:idx]
	}
	return sig
}
