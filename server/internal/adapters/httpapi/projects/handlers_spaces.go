package projects

import (
	"net/http"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (h *handler) registerSpaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v3/ui/spaces", h.handleListSpaces)
	mux.HandleFunc("POST /api/v3/ui/spaces", h.handleCreateSpace)
	mux.HandleFunc("PATCH /api/v3/ui/spaces/{key}", h.handleRenameSpace)
	mux.HandleFunc("DELETE /api/v3/ui/spaces/{key}", h.handleDeleteSpace)
}

func spaceToJSON(sp domain.Space) httpx.SpaceJSON {
	return httpx.SpaceJSON{
		Key:          sp.Key,
		Label:        sp.Label,
		IsDefault:    sp.IsDefault,
		ProjectCount: sp.ProjectCount,
	}
}

func (h *handler) handleListSpaces(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	spaces, err := h.svc.ListSpaces(r.Context(), actor)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	items := make([]httpx.SpaceJSON, 0, len(spaces))
	for _, sp := range spaces {
		items = append(items, spaceToJSON(sp))
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.SpacesListJSON{Items: items})
}

func (h *handler) handleCreateSpace(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	var body struct {
		Label string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	created, err := h.svc.CreateSpace(r.Context(), actor, body.Label)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, spaceToJSON(created))
}

func (h *handler) handleRenameSpace(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	key := r.PathValue("key")
	var body struct {
		Label string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	updated, err := h.svc.RenameSpace(r.Context(), actor, key, body.Label)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, spaceToJSON(updated))
}

func (h *handler) handleDeleteSpace(w http.ResponseWriter, r *http.Request) {
	if !h.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	key := r.PathValue("key")
	confirm := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("confirm")), "true")
	if err := h.svc.DeleteSpace(r.Context(), actor, key, confirm); err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.SpaceDeletedJSON{Deleted: key})
}
