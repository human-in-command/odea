package ui

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func (h *Handler) EnsureHumanAgent(ctx context.Context, actor domain.Actor) (int64, string, error) {
	if h.deps.UI == nil {
		return 0, "", fmt.Errorf("database pool not configured")
	}
	return h.deps.UI.EnsureHumanAgent(ctx, actor)
}
