package httpapi

import (
	"net/http"
)

func (rt *Router) handleUICloseAction(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	actionID, err := parsePositiveID(r.PathValue("action_id"), "action_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		State string `json:"state"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	res, err := rt.deps.UI.CloseUIAction(r.Context(), actor, actionID, body.State)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if res.Seen {
		WriteJSON(w, http.StatusOK, uiCloseActionSeenResponse{
			ID:    res.ID,
			Type:  res.Type,
			State: res.State,
			Seen:  true,
		})
		return
	}
	WriteJSON(w, http.StatusOK, uiCloseActionResponse{
		ID:         res.ID,
		Type:       res.Type,
		State:      res.State,
		FinishedAt: uiActionFinishedAt(res.FinishedAt),
	})
}
