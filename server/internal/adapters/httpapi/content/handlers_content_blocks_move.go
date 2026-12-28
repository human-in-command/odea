package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// moveBlockRequest is the body of a block move.
type moveBlockRequest struct {
	_          struct{} `api:"name=MoveBody"`
	Version    int      `json:"version" api:"required,min=1.0"`
	After      *int64   `json:"after" api:"required,nonnull,min=0.0"`
	WithBlocks bool     `json:"with_blocks" api:"default=false"`
}

func (h *Handler) handleMoveBlock(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blockID, err := httpx.ParsePositiveID(r.PathValue("block_id"), "block_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body moveBlockRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if err := h.moveBlock(r.Context(), actor, threadID, blockID, body); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	blk, err := h.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	warnings, seesNow, err := h.deckWriteFeedback(r.Context(), actor, threadID, blk.DeckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.BlockEditedResponse{BlockResponse: blk, HumanSeesChangeNow: seesNow, Warnings: warnings})
}

func (h *Handler) moveBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, body moveBlockRequest) error {
	if _, err := h.LoadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return err
	}
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	return h.deps.Content.MoveBlock(ctx, actor, threadID, blockID, actorAgentID, actorSessionID, contentapp.MoveBlockInput{
		Version:    body.Version,
		After:      body.After,
		WithBlocks: body.WithBlocks,
	})
}
