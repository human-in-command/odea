package structures

import (
	"log/slog"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (handler *Handler) answerAgent(resp http.ResponseWriter, req *http.Request, status int, sheet domain.StructureSheet, err error, render func(domain.StructureSheet) string) {
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	if sheet.Unread != nil && handler.logger != nil {
		handler.logger.Warn("structure written but not read back", slog.Int64("structure_id", sheet.Record.ID), slog.Any("error", sheet.Unread))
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
	httpx.WriteJSON(resp, http.StatusOK, agentStructureListJSON{structureListJSON: structuresToJSON(records, nil), Text: domain.RenderStructureList(records)})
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

func (handler *Handler) handleAgentValidate(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, number, err := versionPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body agentReasonBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.ValidateForAgent(req.Context(), actor, structureID, number, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureAsked)
}

func (handler *Handler) handleAgentArchive(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	structureID, err := httpx.ParsePositiveID(req.PathValue("structure_id"), "structure_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body agentArchiveStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	sheet, err := handler.svc.ArchiveForAgent(req.Context(), actor, structureID, body.Reason)
	handler.answerAgent(resp, req, http.StatusCreated, sheet, err, domain.RenderStructureAsked)
}
