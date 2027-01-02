package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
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
		StructureID: structureID, Version: body.Version, RepositoryID: body.RepositoryID, Name: body.Name, Mode: body.Mode,
		Documents: body.Documents, Reason: body.Reason,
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

func (handler *Handler) handleApplyWaiting(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.ApplyWaiting(req.Context(), actor, crewID)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleCancelWaiting(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.CancelWaiting(req.Context(), actor, crewID)
	handler.answer(resp, req, http.StatusOK, view, err)
}

type crewRemovalPreviewJSON = httpx.CrewRemovalPreviewJSON

func (handler *Handler) handleRemovalPreview(resp http.ResponseWriter, req *http.Request) {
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
	preview, err := handler.svc.RemovalPreview(req.Context(), actor, crewID)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	out := crewRemovalPreviewJSON(httpx.CrewRemovalPreviewOf(preview))
	httpx.WriteJSON(resp, http.StatusOK, out)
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

func (handler *Handler) handleNameDocuments(resp http.ResponseWriter, req *http.Request) {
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
	var body nameCrewDocumentsBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	if body.Documents == nil {
		httpx.WriteError(resp, req, handler.logger, domain.InvalidInput(apiv3.CodeInvalidField, "The documents of the crew are missing.",
			"Give documents: an empty object goes back to the documents of the structure."))
		return
	}
	view, err := handler.svc.NameDocuments(req.Context(), actor, crewID, body.Documents)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handlePauseCrew(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.PauseCrew(req.Context(), actor, crewID)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleResumeCrew(resp http.ResponseWriter, req *http.Request) {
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
	var body resumeCrewBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.ResumeCrew(req.Context(), actor, crewID, body.LiftAbsence)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleFillCrew(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.FillCrew(req.Context(), actor, crewID)
	handler.answer(resp, req, http.StatusOK, view, err)
}
