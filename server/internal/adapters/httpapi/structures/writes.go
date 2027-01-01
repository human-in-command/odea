package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (handler *Handler) handleCreate(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body createStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	draft, refusal := body.draft()
	if refusal != nil {
		httpx.WriteError(resp, req, handler.logger, refusal)
		return
	}
	view, err := handler.svc.Create(req.Context(), actor, draft, body.Layout)
	handler.answer(resp, req, http.StatusCreated, view, err)
}

func (handler *Handler) handleSave(resp http.ResponseWriter, req *http.Request) {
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
	var body saveStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	draft, refusal := body.draft()
	if refusal != nil {
		httpx.WriteError(resp, req, handler.logger, refusal)
		return
	}
	view, err := handler.svc.Save(req.Context(), actor, structureID, body.BaseVersion, draft, body.ApplyNow)
	handler.answer(resp, req, http.StatusCreated, view, err)
}

func (handler *Handler) handleDuplicate(resp http.ResponseWriter, req *http.Request) {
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
	var body duplicateStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Duplicate(req.Context(), actor, structureID, body.Name)
	handler.answer(resp, req, http.StatusCreated, view, err)
}

func (handler *Handler) handleSaveLayout(resp http.ResponseWriter, req *http.Request) {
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
	var body domain.StructureLayout
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	if err := handler.svc.SaveLayout(req.Context(), actor, structureID, body); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	resp.WriteHeader(http.StatusNoContent)
}

func (handler *Handler) handleValidate(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	structureID, number, err := versionPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body validateStructureBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Validate(req.Context(), actor, structureID, number, body.ValidatedVersion, body.decision())
	handler.answer(resp, req, http.StatusOK, view, err)
}
