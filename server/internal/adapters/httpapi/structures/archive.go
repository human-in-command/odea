package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
)

func (handler *Handler) handleArchive(resp http.ResponseWriter, req *http.Request) {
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
	var body archiveStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.ArchiveWithDissolve(req.Context(), actor, structureID, body.Reason, body.DissolveOnlyCrew)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleRestore(resp http.ResponseWriter, req *http.Request) {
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
	var body restoreStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Restore(req.Context(), actor, structureID, body.Reason)
	handler.answer(resp, req, http.StatusOK, view, err)
}
