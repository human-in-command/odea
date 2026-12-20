package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListAgentIdentityRows returns raw agent identity rows for the given agent IDs.
func (s *MessagingService) ListAgentIdentityRows(ctx context.Context, agentIDs []int64) ([]ports.AgentIdentityRaw, error) {
	if len(agentIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListAgentIdentityRows(ctx, agentIDs)
}

// ListSessionRuntimeRows returns raw runtime rows for the given session IDs.
func (s *MessagingService) ListSessionRuntimeRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionRuntimeRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListSessionRuntimeRows(ctx, sessionIDs)
}

// ListSessionListRows returns lightweight session rows for thread lists.
func (s *MessagingService) ListSessionListRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionListRaw, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListSessionListRows(ctx, sessionIDs)
}
