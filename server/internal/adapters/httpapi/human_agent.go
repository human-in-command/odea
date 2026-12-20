package httpapi

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

func (rt *Router) ensureHumanAgent(ctx context.Context, actor domain.Actor) (int64, string, error) {
	if rt.deps.UI == nil {
		return 0, "", fmt.Errorf("database pool not configured")
	}
	return rt.deps.UI.EnsureHumanAgent(ctx, actor)
}
