package content

import (
	"context"
	"encoding/json"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// blockPatchRequest is the body of a block edit call. An empty choices array
// removes them.
type blockPatchRequest struct {
	_          struct{}           `api:"name=agora__v3__decks__EditBody,title=EditBody"`
	Version    int                `json:"version" api:"required,min=1.0"`
	Content    *string            `json:"content"`
	Caption    *string            `json:"caption"`
	Attachment *int64             `json:"attachment" api:"hidden"`
	Choices    *[]json.RawMessage `json:"choices" api:"items=@choiceBody"`
	Beside     *bool              `json:"beside"`
	// Recommended is the 1-based index of the recommended choice; null removes it, absent leaves it.
	Recommended json.RawMessage `json:"recommended" api:"hidden"`
	_           *string         `api:"unread,name=status"`
}

type agentBlockPatchRequest struct {
	_ struct{} `api:"name=agora__v3__decks__EditBody,title=EditBody"`
	blockPatchRequest
	Keep bool `json:"keep" api:"default=false"`
}

// onlyPlaces tells that the call changes nothing but the block's place.
func (b blockPatchRequest) onlyPlaces() bool {
	return b.Content == nil && b.Caption == nil && b.Attachment == nil && b.Choices == nil && b.Recommended == nil
}

func (h *Handler) HandlePatchBlock(w http.ResponseWriter, r *http.Request) {
	var body blockPatchRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.patchBlock(w, r, agentBlockPatchRequest{blockPatchRequest: body})
}

func (h *Handler) HandlePatchAgentBlock(w http.ResponseWriter, r *http.Request) {
	var body agentBlockPatchRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.patchBlock(w, r, body)
}

func (h *Handler) patchBlock(w http.ResponseWriter, r *http.Request, body agentBlockPatchRequest) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if err := h.requireDB(); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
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
	if body.onlyPlaces() && body.Beside == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"Provide 'content', 'caption', 'attachment', 'choices' or 'beside' to edit a block.",
			"Supply the updated text content, caption, attachment ID, choices or place.",
		))
		return
	}
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var writerWarnings []domain.DeckWarning
	onOtherWriter := h.collectWriterWarning(r.Context(), actor, &writerWarnings)
	if err := h.editBlock(r.Context(), actor, threadID, blockID, body, onOtherWriter); err != nil {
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
	httpx.WriteJSON(w, http.StatusOK, apiv3.BlockEditedResponse{BlockResponse: blk, HumanSeesChangeNow: seesNow, Warnings: append(warnings, writerWarnings...)})
}

// editBlock applies one block edit through the content service.
func (h *Handler) editBlock(ctx context.Context, actor domain.Actor, threadID, blockID int64, body agentBlockPatchRequest, onOtherWriter func(domain.Block)) error {
	actorAgentID, actorSessionID, _, err := h.LookupDeckActor(ctx, actor)
	if err != nil {
		return err
	}
	recommended, err := recommendedFromPatch(body.Recommended)
	if err != nil {
		return err
	}
	return h.deps.Content.EditBlock(ctx, actor, contentapp.EditBlockInput{
		ThreadID:       threadID,
		BlockID:        blockID,
		AgentID:        actorAgentID,
		SessionID:      actorSessionID,
		Version:        body.Version,
		Content:        body.Content,
		Caption:        body.Caption,
		Attachment:     body.Attachment,
		Choices:        body.Choices,
		Beside:         body.Beside,
		RecommendedSet: body.Recommended != nil,
		Recommended:    recommended,
		DecodeChoices:  checkedBlockChoices,
		Keep:           body.Keep,
		OnOtherWriter:  onOtherWriter,
	})
}

// recommendedFromPatch reads the 'recommended' field of a block edit: an integer, or
// null to remove it. nil means the field is absent or null.
func recommendedFromPatch(raw json.RawMessage) (*int, error) {
	if raw == nil {
		return nil, nil
	}
	var rec *int
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			"The recommended choice is the 1-based position of one of the panel's choices, or null to remove it.",
			"Send an integer such as 2, or null.",
			apiv3.FieldProblem{Name: "recommended", Problem: "must be an integer or null"},
		)
	}
	return rec, nil
}
