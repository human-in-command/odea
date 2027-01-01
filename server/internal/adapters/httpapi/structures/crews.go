package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
)

func (handler *Handler) handleInstall(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body installCrewBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Install(req.Context(), actor, structuresapp.CrewSetup{
		StructureID: structureID, Version: body.Version, RepositoryID: body.RepositoryID, Name: body.Name, Mode: body.Mode, Reason: body.Reason,
	})
	handler.answer(resp, req, http.StatusCreated, view, err)
}

func (handler *Handler) handleReplace(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body replaceCrewBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Replace(req.Context(), actor, crewID, body.StructureID, body.Version, body.decision())
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleRemove(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body removeCrewBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Remove(req.Context(), actor, crewID, body.decision())
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleSwitchMode(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body switchCrewModeBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.SwitchMode(req.Context(), actor, crewID, body.Mode, body.Reason)
	handler.answer(resp, req, http.StatusOK, view, err)
}
