package content

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleArchiveBlock(w http.ResponseWriter, r *http.Request) {
	h.handleBlockArchiveToggle(w, r, true)
}

func (h *Handler) handleRestoreBlock(w http.ResponseWriter, r *http.Request) {
	h.handleBlockArchiveToggle(w, r, false)
}

func (h *Handler) handleBlockArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !h.deps.DBReady {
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
	var body archiveBody
	if r.Body != nil && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes)
	}
	if err := h.toggleBlockArchive(r.Context(), actor, threadID, blockID, archive, body.Version); err != nil {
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

// toggleBlockArchive archives or restores a block through the content service.
func (h *Handler) toggleBlockArchive(ctx context.Context, actor domain.Actor, threadID, blockID int64, archive bool, version int) error {
	if _, err := h.LoadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return err
	}
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	return h.deps.Content.ToggleBlockArchive(ctx, actor, threadID, blockID, archive, version, actorAgentID, actorSessionID)
}
