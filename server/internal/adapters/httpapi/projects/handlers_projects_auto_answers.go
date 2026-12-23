package projects

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

// handleGetProjectAutoAnswers reads a project's automatic answer threshold and
// its figures. Owner only.
func (h *handler) handleGetProjectAutoAnswers(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	res, err := h.svc.AutoAnswerProjectSettings(r.Context(), actor, repoID)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// handleSetProjectAutoAnswers changes a project's automatic answer threshold; a
// null threshold makes the project follow the global one. Owner only.
func (h *handler) handleSetProjectAutoAnswers(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body apiv3.AutoAnswerProjectSettingsRequest
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	res, err := h.svc.SetAutoAnswerProjectThreshold(r.Context(), actor, repoID, body.Threshold)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
