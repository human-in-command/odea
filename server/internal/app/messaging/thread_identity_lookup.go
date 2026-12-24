package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

func (s *Service) ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]messagingports.AgentIdentityRaw, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListAgentIdentityRows(ctx, agentIDs)
}

func (s *Service) ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionRuntimeRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListSessionRuntimeRows(ctx, sessionIDs)
}

func (s *Service) ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionListRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListSessionListRows(ctx, sessionIDs)
}
