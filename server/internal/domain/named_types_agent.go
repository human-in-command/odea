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
// human ("human", "humain"), guest ("guest", "invite"),
// application ("app", "application"), or tool (coding agent).
func AgentTypeNature(agentType string) AgentNature {
	switch strings.ToLower(strings.TrimSpace(agentType)) {
	case "human", "humain":
		return AgentNatureHuman
	case "guest", "invite":
		return AgentNatureGuest
	case "app", "application":
		return AgentNatureApplication
	default:
		return AgentNatureTool
	}
}

// IsGatewayAgentType reports whether t identifies a guest or gateway-typed
// participant ("guest", "invite", or "gateway").
func IsGatewayAgentType(t string) bool {
	return IsGuestAgentType(t) || strings.EqualFold(strings.TrimSpace(t), "gateway")
}
