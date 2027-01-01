package domain

import "strings"

type AgentNature string

const (
	AgentNatureTool        AgentNature = "tool"
	AgentNatureHuman       AgentNature = "human"
	AgentNatureGuest       AgentNature = "guest"
	AgentNatureApplication AgentNature = "application"
)

func AllAgentNatures() []AgentNature {
	return []AgentNature{
		AgentNatureTool,
		AgentNatureHuman,
		AgentNatureGuest,
		AgentNatureApplication,
	}
}

func (n AgentNature) Valid() bool { return inList(n, AllAgentNatures()) }

func AgentTypeNature(agentType string) AgentNature {
	switch strings.ToLower(strings.TrimSpace(agentType)) {
	case "human":
		return AgentNatureHuman
	case "guest":
		return AgentNatureGuest
	case "app", "application":
		return AgentNatureApplication
	default:
		return AgentNatureTool
	}
}

// The public API keeps accepting the former names (public contract), so they are converted here, on input only.
// No query or rule knows them.
func CanonicalAgentType(agentType string) string {
	trimmed := strings.TrimSpace(agentType)
	switch strings.ToLower(trimmed) {
	case "humain":
		return string(AgentNatureHuman)
	case "invite":
		return string(AgentNatureGuest)
	default:
		return trimmed
	}
}

func IsGatewayAgentType(t string) bool {
	return IsGuestAgentType(t) || strings.EqualFold(strings.TrimSpace(t), "gateway")
}
