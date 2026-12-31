package ui

import (
	"errors"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
)

// MessageThreadResponse is the thread that owns a message.
type MessageThreadResponse struct {
	MessageID int64 `json:"message_id"`
	ThreadID  int64 `json:"thread_id"`
}

// DeckThreadResponse is the visible thread chosen for a unified document.
type DeckThreadResponse struct {
	DeckID   int64 `json:"deck_id"`
	ThreadID int64 `json:"thread_id"`
}

// A message in a thread the caller cannot see answers exactly like a missing one: no existence
// leak.
func (h *Handler) handleUIMessageThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}
	threadID, err := h.deps.UI.ResolveUIMessageThread(r.Context(), actor, messageID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, MessageThreadResponse{MessageID: messageID, ThreadID: threadID})
}

// Prefers open threads, then those the operator participates in, then the origin, then the
// earliest attachment; a deck in invisible threads answers like a missing one (no existence
// leak).
func (h *Handler) handleUIDeckThread(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	deckID, err := httpx.ParsePositiveID(r.PathValue("deck_id"), "deck_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, errors.New("ui service not configured"))
		return
	}
	threadID, err := h.deps.UI.ResolveUIDeckThread(r.Context(), actor, deckID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, DeckThreadResponse{DeckID: deckID, ThreadID: threadID})
}
