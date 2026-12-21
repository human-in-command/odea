package httpapi

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleArchiveBlock(w http.ResponseWriter, r *http.Request) {
	rt.handleBlockArchiveToggle(w, r, true)
}

func (rt *Router) handleRestoreBlock(w http.ResponseWriter, r *http.Request) {
	rt.handleBlockArchiveToggle(w, r, false)
}

func (rt *Router) handleBlockArchiveToggle(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !rt.deps.DBReady {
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
	var body struct {
		Version int `json:"version"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		_ = httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes)
	}
	if err := rt.toggleBlockArchive(r.Context(), actor, threadID, blockID, archive, body.Version); err != nil {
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

// toggleBlockArchive archives or restores a block through the content service.
func (rt *Router) toggleBlockArchive(ctx context.Context, actor domain.Actor, threadID, blockID int64, archive bool, version int) error {
	if _, err := rt.loadThreadForDeckAction(ctx, actor, threadID, true); err != nil {
		return err
	}
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	return rt.deps.Content.ToggleBlockArchive(ctx, actor, threadID, blockID, archive, version, actorAgentID, actorSessionID)
}
