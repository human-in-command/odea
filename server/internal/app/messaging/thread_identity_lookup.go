package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// ListAgentIdentityRows returns raw agent identity rows for the given agent IDs.
func (s *Service) ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]messagingports.AgentIdentityRaw, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListAgentIdentityRows(ctx, agentIDs)
}

// ListSessionRuntimeRows returns raw runtime rows for the given session IDs.
func (s *Service) ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionRuntimeRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListSessionRuntimeRows(ctx, sessionIDs)
}

// ListSessionListRows returns lightweight session rows for thread lists.
func (s *Service) ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]messagingports.SessionListRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.ThreadIdentities.ListSessionListRows(ctx, sessionIDs)
}
