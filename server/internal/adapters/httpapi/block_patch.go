package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// blockPatchRequest is the body of a block edit call.
type blockPatchRequest struct {
	Version    int                `json:"version"`
	Content    *string            `json:"content"`
	Caption    *string            `json:"caption"`
	Attachment *int64             `json:"attachment"`
	Choices    *[]json.RawMessage `json:"choices"` // an empty array removes them
	Beside     *bool              `json:"beside"`
}

// onlyPlaces tells that the call changes nothing but the block's place.
func (b blockPatchRequest) onlyPlaces() bool {
	return b.Content == nil && b.Caption == nil && b.Attachment == nil && b.Choices == nil
}

func (rt *Router) handlePatchBlock(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if err := rt.requireDB(); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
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
	var body blockPatchRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if body.onlyPlaces() && body.Beside == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Provide 'content', 'caption', 'attachment', 'choices' or 'beside' to edit a block.",
			"Supply the updated text content, caption, attachment ID, choices or place.",
		))
		return
	}
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if err := rt.editBlock(r.Context(), actor, threadID, blockID, body); err != nil {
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

// editBlock applies one block edit through the content service.
func (rt *Router) editBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, body blockPatchRequest) error {
	actorAgentID, actorSessionID, _, err := rt.lookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	return rt.deps.Content.EditBlock(ctx, actor, app.EditBlockInput{
		ThreadID:      threadID,
		BlockID:       blockID,
		AgentID:       actorAgentID,
		SessionID:     actorSessionID,
		Version:       body.Version,
		Content:       body.Content,
		Caption:       body.Caption,
		Attachment:    body.Attachment,
		Choices:       body.Choices,
		Beside:        body.Beside,
		DecodeChoices: checkedBlockChoices,
	})
}
