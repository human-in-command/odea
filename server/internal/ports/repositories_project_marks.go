package ports

import (
	"context"

	"odea/server/internal/domain"
)

// LoadMarkedProjects returns nil when no project of the owner carries a mark and none of their subscriptions is supervised.
type ProjectMarksRepository interface {
	LoadMarkedProjects(ctx context.Context, ownerUserID int64) (*domain.ProjectIndex, error)
	LoadSessionProjectInput(ctx context.Context, sessionID int64) (domain.SessionProjectInput, error)
}
