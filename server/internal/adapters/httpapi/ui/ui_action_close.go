package ui

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
)

func (h *Handler) handleUICloseAction(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	actionID, err := httpx.ParsePositiveID(r.PathValue("action_id"), "action_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		State string `json:"state"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	res, err := h.deps.UI.CloseUIAction(r.Context(), actor, actionID, body.State)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if res.Seen {
		httpx.WriteJSON(w, http.StatusOK, CloseActionSeenResponse{
			ID:    res.ID,
			Type:  res.Type,
			State: res.State,
			Seen:  true,
		})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, CloseActionResponse{
		ID:         res.ID,
		Type:       res.Type,
		State:      res.State,
		FinishedAt: actionFinishedAt(res.FinishedAt),
	})
}
