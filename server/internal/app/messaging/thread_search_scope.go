package messaging

import (
	"context"

	"odea/server/internal/domain"
)

// ListedThreadIDs returns the threads the thread list shows actor: those a
// session takes part in, those a human sees.
func (s *Service) ListedThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error) {
	return s.ListThreadIDs(ctx, actor, ListThreadsInput{})
}

// OwnerThreadIDs returns the threads the owner of actor sees, those a session
// does not take part in included.
func (s *Service) OwnerThreadIDs(ctx context.Context, actor domain.Actor) ([]int64, error) {
	return s.ListThreadIDs(ctx, actor, ListThreadsInput{View: "owner"})
}
