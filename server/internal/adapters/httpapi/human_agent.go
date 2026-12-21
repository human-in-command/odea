package httpapi

import (
	"context"
	"fmt"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/domain"
)

func (rt *Router) ensureHumanAgent(ctx context.Context, actor domain.Actor) (int64, string, error) {
	if rt.deps.UI == nil {
		return 0, "", fmt.Errorf("database pool not configured")
	}
	return rt.deps.UI.EnsureHumanAgent(ctx, actor)
}

func (rt *Router) lookupDeckActor(ctx context.Context, actor domain.Actor) (int64, *int64, string, error) {
	return contenthttp.LookupDeckActor(ctx, actor, rt.ensureHumanAgent, rt.lookupHumanDisplayName)
}

func (rt *Router) loadThreadForDeckAction(ctx context.Context, actor domain.Actor, threadID int64, requireOpen bool) (domain.ThreadSummary, error) {
	return contenthttp.LoadThreadForDeckAction(ctx, actor, threadID, requireOpen, rt.loadVisibleThreadForContent, rt.deps.Content)
}
