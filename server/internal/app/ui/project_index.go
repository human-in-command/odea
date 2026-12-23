package ui

import (
	"context"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// LoadProjectIndex loads, once, what resolves sessions to the user's projects. A failed read
// returns its error with an empty index.
func (s *Service) LoadProjectIndex(ctx context.Context, userID int64) (*domain.ProjectIndex, error) {
	if s == nil || s.stores.ProjectIndex == nil {
		return domain.NewProjectIndex(nil, nil, nil, nil), nil
	}
	return s.stores.ProjectIndex.LoadProjectIndex(ctx, userID)
}

// ListSessionProjectRows returns the project fields and machine owner of sessions.
func (s *Service) ListSessionProjectRows(ctx context.Context, sessionIDs []int64) ([]uiports.SessionProjectRow, error) {
	if s == nil || s.stores.ProjectIndex == nil {
		return nil, nil
	}
	return s.stores.ProjectIndex.ListSessionProjectRows(ctx, sessionIDs)
}
