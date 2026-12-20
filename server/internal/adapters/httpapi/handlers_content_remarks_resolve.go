package httpapi

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// resolveRemark checks the actor may act on the remark, then resolves or reopens it.
// already is true when the remark was already in the asked state.
func (rt *Router) resolveRemark(ctx context.Context, actor domain.Actor, threadID, remarkID int64, resolve bool) (domain.BlockRemark, bool, error) {
	if rt.deps.Content == nil {
		return domain.BlockRemark{}, false, fmt.Errorf("content service not configured")
	}
	if _, err := rt.loadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return domain.BlockRemark{}, false, err
	}
	actorAgentID, _, whoName, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return domain.BlockRemark{}, false, err
	}
	return rt.deps.Content.ResolveRemark(ctx, actor, actorAgentID, whoName, threadID, remarkID, resolve)
}
