package ui

import (
	"context"

	"odea/server/internal/domain"
)

// Sessions are often not linked to a repository, so a lookup on the link alone would read them
// as untagged; the same cascade as a thread participant's project.

func (h *Handler) LoadProjectIndex(ctx context.Context, userID int64) (*domain.ProjectIndex, error) {
	if h.deps.UI == nil || userID <= 0 {
		return domain.NewProjectIndex(nil, nil, nil, nil), nil
	}
	return h.deps.UI.LoadProjectIndex(ctx, userID)
}
