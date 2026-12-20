package app

import (
	"context"

	"odea/server/internal/ports"
)

// GetThreadEventTargets returns the owner user ID and team ID of threadID for UI event routing.
func (s *UIService) GetThreadEventTargets(ctx context.Context, threadID int64) (*int64, *int64, error) {
	if threadID <= 0 {
		return nil, nil, nil
	}
	return s.repo.GetThreadEventTargets(ctx, threadID)
}

// ListThreadParticipantEventTargets returns distinct machine and user IDs participating in threadID.
func (s *UIService) ListThreadParticipantEventTargets(ctx context.Context, threadID int64) ([]ports.UIThreadParticipantEventTarget, error) {
	if threadID <= 0 {
		return nil, nil
	}
	return s.repo.ListThreadParticipantEventTargets(ctx, threadID)
}

// ListSessionAncestorTeamIDs returns the open team thread IDs associated with sessionIDs or their ancestors.
func (s *UIService) ListSessionAncestorTeamIDs(ctx context.Context, sessionIDs []int64) ([]int64, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.repo.ListSessionAncestorTeamIDs(ctx, sessionIDs)
}
