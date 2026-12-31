package runtime

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	runtimeapp "odea/server/internal/app/runtime"
	"odea/shared/apiv3"
)

func (h *handler) handleConnectorPending(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body pendingBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	sincePtr, err := httpx.ParseOptionalTimestamp(body.Since, "since")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var since time.Time
	if sincePtr != nil {
		since = *sincePtr
	}
	lineID, err := h.deps.Runtime.AnnounceTurnWait(r.Context(), actor, sessionID, body.MessageIDs, since)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PendingLineResponse{LineID: lineID})
}

func (h *handler) handleConnectorPendingDelivered(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	lineID, err := httpx.ParsePositiveID(r.PathValue("line_id"), "line_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	placed, err := h.deps.Runtime.MarkTurnWaitDelivered(r.Context(), actor, sessionID, lineID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.PendingDeliveredResponse{OK: true, Placed: placed})
}

func (h *handler) handlePutServedWelcome(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	sessionID, err := httpx.ParsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body servedWelcomeBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	saved, err := h.deps.Runtime.SaveServedWelcome(r.Context(), actor, sessionID, runtimeapp.ServedWelcomeInput{
		Tool:          body.Tool,
		Source:        body.Source,
		Body:          body.Body,
		Characters:    body.Characters,
		Bytes:         body.Bytes,
		MaxCharacters: body.MaxCharacters,
		MaxBytes:      body.MaxBytes,
		Short:         body.Short,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.ServedWelcomeResponse{
		SessionID:     saved.SessionID,
		Tool:          saved.Tool,
		Source:        saved.Source,
		Characters:    saved.Characters,
		Bytes:         saved.Bytes,
		MaxCharacters: saved.MaxCharacters,
		MaxBytes:      saved.MaxBytes,
		Short:         saved.IsShort,
		ServedAt:      saved.ServedAt.UTC().Format(time.RFC3339Nano),
	})
}
