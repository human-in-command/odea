package httpapi

import (
	"net/http"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleAddDeckSection(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.Content == nil {
		WriteError(w, r, rt.deps.Logger, domain.NotFound(apiv3.CodeNotFound, "Database unavailable.", "Retry later."))
		return
	}
	threadID, err := parsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	deckID, err := parsePositiveID(r.PathValue("document_id"), "document_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Content string `json:"content"`
		After   *int64 `json:"after"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	content, ref := domain.ValidateSectionContent(body.Content)
	if ref != nil {
		WriteError(w, r, rt.deps.Logger, ref)
		return
	}
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if _, err := rt.loadThreadForDeckAction(r.Context(), actor, threadID, true); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	deck, err := rt.deps.Content.GetDeck(r.Context(), actor, threadID, deckID, false)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if deck.ArchivedAt != nil {
		WriteError(w, r, rt.deps.Logger, domain.Conflict(apiv3.CodeDocumentArchived, "This deck is archived.", "Restore the deck first."))
		return
	}
	if err := rt.deps.Content.CanEditDeckInThread(r.Context(), actor, deck); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	humanAgentID, _, _, err := rt.lookupDeckActor(r.Context(), actor)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}

	blockID, err := rt.deps.Content.AddDeckSection(r.Context(), actor, deck, threadID, humanAgentID, content, body.After)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}

	blk, err := rt.loadBlockJSON(r.Context(), actor, threadID, blockID)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusCreated, blk)
}
