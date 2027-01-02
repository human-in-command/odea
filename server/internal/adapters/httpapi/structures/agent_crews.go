package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (handler *Handler) handleAgentInstall(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body agentInstallCrewBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.InstallForAgent(req.Context(), actor, structuresapp.CrewSetup{
		StructureID: structureID, Version: body.Version, RepositoryID: body.RepositoryID, Name: body.Name, Reason: body.Reason,
	})
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureInstalled)
}

func (handler *Handler) handleAgentSwitchMode(resp http.ResponseWriter, req *http.Request) {
	var body agentCrewModeBody
	actor, crewID, err := handler.agentCrew(resp, req, &body)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.SwitchModeForAgent(req.Context(), actor, crewID, body.Mode, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureInstalled)
}

func (handler *Handler) handleAgentReplace(resp http.ResponseWriter, req *http.Request) {
	var body agentReplaceCrewBody
	actor, crewID, err := handler.agentCrew(resp, req, &body)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.ReplaceForAgent(req.Context(), actor, crewID, body.StructureID, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureInstalled)
}

func (handler *Handler) handleAgentRemove(resp http.ResponseWriter, req *http.Request) {
	var body agentReasonBody
	actor, crewID, err := handler.agentCrew(resp, req, &body)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.RemoveForAgent(req.Context(), actor, crewID, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureInstalled)
}

func (handler *Handler) handleAgentReady(resp http.ResponseWriter, req *http.Request) {
	var body agentCrewReadyBody
	actor, crewID, err := handler.agentCrew(resp, req, &body)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.ReadyForAgent(req.Context(), actor, crewID, body.Seat, body.Confirm)
	handler.answerAgent(resp, req, http.StatusOK, sheet, err, domain.RenderCrewReady)
}

func (handler *Handler) handleAgentPauseCrew(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.PauseCrewForAgent(req.Context(), actor, crewID)
	handler.answerAgent(resp, req, http.StatusOK, sheet, err, domain.RenderCrewPaused)
}

func (handler *Handler) handleAgentResumeCrew(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body resumeCrewBody
	if req.Body != nil && req.ContentLength != 0 {
		if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(resp, req, handler.logger, err)
			return
		}
	}
	sheet, err := handler.svc.ResumeCrewForAgent(req.Context(), actor, crewID, body.LiftAbsence)
	handler.answerAgent(resp, req, http.StatusOK, sheet, err, domain.RenderCrewResumed)
}

func (handler *Handler) agentCrew(resp http.ResponseWriter, req *http.Request, body any) (domain.Actor, int64, error) {
	actor, _ := httpx.ActorFromContext(req.Context())
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	if err != nil {
		return actor, 0, err
	}
	return actor, crewID, httpx.DecodeJSON(resp, req, body, httpx.DefaultMaxJSONBytes)
}
