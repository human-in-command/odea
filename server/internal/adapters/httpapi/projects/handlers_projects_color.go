package projects

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type projectColorBody struct {
	_     struct{}               `api:"name=ProjectColorIn"`
	Color apiv3.ProjectColorName `json:"color" api:"required"`
}

func (h *handler) handleSetProjectColor(response http.ResponseWriter, request *http.Request) {
	if !h.requireProjectsService(response, request) {
		return
	}
	actor, _ := httpx.ActorFromContext(request.Context())
	repoID, err := httpx.ParsePositiveID(request.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(response, request, h.logger, err)
		return
	}
	var body projectColorBody
	if err := httpx.DecodeJSON(response, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(response, request, h.logger, err)
		return
	}
	change, err := h.svc.SetProjectColor(request.Context(), actor, repoID, body.Color)
	if err != nil {
		httpx.WriteError(response, request, h.logger, err)
		return
	}
	h.publishProjectColor(request, change.OwnerUserID, domain.LiveProjectColorChanged{Repo: change.ColorKey, Slot: change.Slot})
	httpx.WriteJSON(response, http.StatusOK, apiv3.ProjectColorChanged{
		ProjectID: change.ProjectID, DisplayName: change.DisplayName,
		Color: change.Color, Slot: change.Slot, AlsoWornBy: change.AlsoWornBy,
	})
}

func (h *handler) publishProjectColor(request *http.Request, ownerUserID int64, live domain.LiveProjectColorChanged) {
	if h.events == nil || ownerUserID <= 0 {
		return
	}
	channel := httpx.UIUserEventChannel(ownerUserID)
	event, err := ports.NewEvent(live, channel, h.svc.Now())
	if err == nil {
		err = h.events.Publish(request.Context(), channel, event)
	}
	if err != nil && h.logger != nil {
		h.logger.WarnContext(request.Context(), "project color event unpublished", "error", err)
	}
}
