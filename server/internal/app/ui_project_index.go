package app

import (
	"context"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// LoadProjectIndex loads, once, what resolves sessions to the user's projects. Parts that
// cannot be read stay empty.
func (s *UIService) LoadProjectIndex(ctx context.Context, userID int64) *domain.ProjectIndex {
	return s.repo.LoadProjectIndex(ctx, userID)
}

// ListSessionProjectRows returns the project fields and machine owner of sessions.
func (s *UIService) ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]ports.SessionProjectRow, error) {
	return s.repo.ListSessionProjectRows(ctx, sessionIDs)
}
