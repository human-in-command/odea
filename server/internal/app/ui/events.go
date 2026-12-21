package ui

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

// GetThreadEventTargets returns the owner user ID and team ID of threadID for UI event routing.
func (s *Service) GetThreadEventTargets(ctx context.Context, threadID int64) (*int64, *int64, error) {
	if threadID <= 0 {
		return nil, nil, nil
	}
	return s.stores.Events.GetThreadEventTargets(ctx, threadID)
}

// ListThreadParticipantEventTargets returns distinct machine and user IDs participating in threadID.
func (s *Service) ListThreadParticipantEventTargets(ctx context.Context, threadID int64) ([]uiports.UIThreadParticipantEventTarget, error) {
	if threadID <= 0 {
		return nil, nil
	}
	return s.stores.Events.ListThreadParticipantEventTargets(ctx, threadID)
}

// ListSessionAncestorTeamIDs returns the open team thread IDs associated with sessionIDs or their ancestors.
func (s *Service) ListSessionAncestorTeamIDs(ctx context.Context, sessionIDs []int64) ([]int64, error) {
	if len(sessionIDs) == 0 {
		return nil, nil
	}
	return s.stores.Events.ListSessionAncestorTeamIDs(ctx, sessionIDs)
}
