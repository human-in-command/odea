package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// AgentResolutionRepository resolves agent handles and live sessions.
type AgentResolutionRepository interface {
	ResolveAgentByHandle(ctx context.Context, ownerUserID int64, agentName, machineName string) (domain.Agent, string, error)
	ResolveTeamMemberAgentByHandle(ctx context.Context, teamID int64, agentName, machineName string) (domain.Agent, string, error)
	ResolveSessionByCode(ctx context.Context, ownerUserID int64, code string) (domain.SessionDetail, error)
	ResolveRelayToWrite(ctx context.Context, ownerUserID, sessionID int64, address string) (relay domain.SessionDetail, moved, hadAddress bool, err error)
	ResolveHandoffSuccessor(ctx context.Context, ownerUserID, sessionID int64) (domain.SessionDetail, bool, error)
	ListLiveSessionsByAgent(ctx context.Context, ownerUserID, agentID int64) ([]domain.SessionDetail, error)
}

// AgentIdentityRepository provisions human agents and looks up agent handles and owners.
type AgentIdentityRepository interface {
	EnsureHumanAgent(ctx context.Context, user domain.User, now time.Time) (domain.Agent, error)
	GetAgentHandle(ctx context.Context, agentID int64) (string, error)
	GetAgentHandles(ctx context.Context, agentIDs []int64) (map[int64]string, error)
	GetAgentOwnerUserID(ctx context.Context, agentID int64) (int64, error)
}
