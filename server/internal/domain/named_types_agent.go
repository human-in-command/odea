package domain

import "strings"

// AgentNature classifies what kind of participant an agents.agent_type value
// represents.
type AgentNature string

// Agent natures.
const (
	AgentNatureTool        AgentNature = "tool"
	AgentNatureHuman       AgentNature = "human"
	AgentNatureGuest       AgentNature = "guest"
	AgentNatureApplication AgentNature = "application"
)

// AllAgentNatures returns every agent nature.
func AllAgentNatures() []AgentNature {
	return []AgentNature{
		AgentNatureTool,
		AgentNatureHuman,
		AgentNatureGuest,
		AgentNatureApplication,
	}
}

// Valid reports whether n is one of the closed list.
func (n AgentNature) Valid() bool { return inList(n, AllAgentNatures()) }

// AgentTypeNature returns the nature of an agents.agent_type value:
// human, guest,
// application ("app", "application"), or tool (coding agent).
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

// CanonicalAgentType returns the stored name of an agent type a caller sends.
// The public API keeps accepting the former names (ADR 0002), so they are
// converted here, on input only: no query or rule knows them.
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

// IsGatewayAgentType reports whether t identifies a guest or gateway-typed
// participant ("guest" or "gateway").
func IsGatewayAgentType(t string) bool {
	return IsGuestAgentType(t) || strings.EqualFold(strings.TrimSpace(t), "gateway")
}
