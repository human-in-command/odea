package httpapi

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// moveBlockRequest is the body of a block move.
type moveBlockRequest struct {
	Version    int    `json:"version"`
	After      *int64 `json:"after"`
	WithBlocks bool   `json:"with_blocks"`
}

func (rt *Router) handleMoveBlock(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if rt.deps.Content == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body moveBlockRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.moveBlock(r.Context(), actor, threadID, blockID, body); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	blk, err := rt.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, blk)
}

func (rt *Router) moveBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, body moveBlockRequest) error {
	if _, err := rt.loadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return err
	}
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	return rt.deps.Content.MoveBlock(ctx, actor, threadID, blockID, actorAgentID, actorSessionID, app.MoveBlockInput{
		Version:    body.Version,
		After:      body.After,
		WithBlocks: body.WithBlocks,
	})
}
