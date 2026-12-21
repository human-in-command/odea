package content

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleAddDeckSection(w http.ResponseWriter, r *http.Request) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.Content == nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Content string `json:"content"`
		After   *int64 `json:"after"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	content, ref := domain.ValidateSectionContent(body.Content)
	if ref != nil {
		httpx.WriteError(w, r, h.deps.Logger, ref)
		return
	}
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if _, err := h.LoadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deck, err := h.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if deck.ArchivedAt != nil {
		httpx.WriteError(w, r, h.deps.Logger, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first."))
		return
	}
	if err := h.deps.Content.CanEditDeckInThread(r.Context(), actor, deck); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	humanAgentID, _, _, err := h.LookupDeckActor(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	blockID, err := h.deps.Content.AddDeckSection(r.Context(), actor, deck, threadID, humanAgentID, content, body.After)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}

	blk, err := h.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, blk)
}
