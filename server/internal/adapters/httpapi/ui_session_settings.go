package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (rt *Router) handleUISetSessionRole(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	sessionID, err := parsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Role string `json:"role"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		WriteError(w, r, rt.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	code, role, err := rt.deps.UI.SetUISessionRole(r.Context(), actor, sessionID, body.Role)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, uiSetSessionRoleResponse{ID: sessionID, SessionID: sessionID, Code: code, Role: role})
}

func (rt *Router) handleUISetSessionEffort(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	sessionID, err := parsePositiveID(r.PathValue("session_id"), "session_id")
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Reasoning string `json:"reasoning"`
	}
	if err := DecodeJSON(w, r, &body, defaultMaxJSONBytes); err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	reasoning := strings.TrimSpace(body.Reasoning)
	if reasoning == "" || len(reasoning) > 40 {
		WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "reasoning must be between 1 and 40 characters.", "Provide a valid effort level."))
		return
	}
	if rt.deps.Orchestration == nil {
		WriteError(w, r, rt.deps.Logger, errors.New("orchestration service not configured"))
		return
	}
	act, err := rt.deps.Orchestration.SetSessionEffort(r.Context(), actor, sessionID, reasoning)
	if err != nil {
		WriteError(w, r, rt.deps.Logger, err)
		return
	}
	WriteJSON(w, http.StatusOK, uiSetSessionEffortResponse{ID: act.ID, ActionID: act.ID, State: domain.ActionState(act.State), SessionID: sessionID, Reasoning: reasoning})
}
