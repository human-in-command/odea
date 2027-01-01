package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (handler *Handler) answerAgent(resp http.ResponseWriter, req *http.Request, status int, sheet domain.StructureSheet, err error, render func(domain.StructureSheet) string) {
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, status, sheetToJSON(sheet, render(sheet)))
}

func (handler *Handler) handleAgentList(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	records, err := handler.svc.ListForAgent(req.Context(), actor)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, agentStructureListJSON{structureListJSON: structuresToJSON(records), Text: domain.RenderStructureList(records)})
}

func (handler *Handler) handleAgentRead(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	number := 0
	if asked := req.URL.Query().Get("version"); asked != "" {
		if number, err = httpx.ParsePositiveInt(asked, "version"); err != nil {
			httpx.WriteError(resp, req, handler.logger, err)
			return
		}
	}
	sheet, err := handler.svc.Sheet(req.Context(), actor, structureID, number)
	handler.answerAgent(resp, req, http.StatusOK, sheet, err, domain.RenderStructureSheet)
}

func (handler *Handler) handleAgentCreate(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	var body agentCreateStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	text, refusal := domain.ReadStructureText(body.Structure)
	if refusal != nil {
		httpx.WriteError(resp, req, handler.logger, refusal)
		return
	}
	sheet, err := handler.svc.CreateFromText(req.Context(), actor, text, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureSaved)
}

func (handler *Handler) handleAgentSave(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body agentSaveStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	text, refusal := domain.ReadStructureText(body.Structure)
	if refusal != nil {
		httpx.WriteError(resp, req, handler.logger, refusal)
		return
	}
	sheet, err := handler.svc.SaveText(req.Context(), actor, structureID, body.BaseVersion, text, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureSaved)
}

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

func (handler *Handler) handleAgentValidate(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, number, err := versionPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body agentValidateStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.ValidateForAgent(req.Context(), actor, structureID, number, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureAsked)
}
