package content

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
)

// resolveRemark checks the actor may act on the remark, then resolves or reopens it.
// already is true when the remark was already in the asked state.
func (h *Handler) resolveRemark(ctx context.Context, actor domain.Actor, threadID, remarkID int64, resolve bool) (domain.BlockRemark, bool, error) {
	if h.deps.Content == nil {
		return domain.BlockRemark{}, false, fmt.Errorf("content service not configured")
	}
	if _, err := h.LoadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return domain.BlockRemark{}, false, err
	}
	actorAgentID, _, whoName, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return domain.BlockRemark{}, false, err
	}
	return h.deps.Content.ResolveRemark(ctx, actor, actorAgentID, whoName, threadID, remarkID, resolve)
}
