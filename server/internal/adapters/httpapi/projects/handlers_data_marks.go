package projects

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *handler) handleSetClientZDR(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body struct {
		ClientZDR *bool `json:"client_zdr"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	if body.ClientZDR == nil {
		httpx.WriteError(w, r, h.logger, domain.InvalidInput(apiv3.CodeInvalidField, "client_zdr boolean is required.", "Send {\"client_zdr\": true} or {\"client_zdr\": false}."))
		return
	}
	view, err := h.svc.SetClientZDR(r.Context(), actor, repoID, *body.ClientZDR)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}

func (h *handler) handleSetNoSupervised(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	var body struct {
		NoSupervised *bool `json:"no_supervised"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	if body.NoSupervised == nil {
		httpx.WriteError(w, r, h.logger, domain.InvalidInput(apiv3.CodeInvalidField, "no_supervised boolean is required.", "Send {\"no_supervised\": true} or {\"no_supervised\": false}."))
		return
	}
	view, err := h.svc.SetNoSupervised(r.Context(), actor, repoID, *body.NoSupervised)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, h.enrichProjectItemJSON(r.Context(), view, true))
}
