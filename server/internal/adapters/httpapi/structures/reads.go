package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
)

func (handler *Handler) handleList(resp http.ResponseWriter, req *http.Request) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	records, err := handler.svc.List(req.Context(), actor, httpx.QueryBool(req, "archived"))
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	attention, err := handler.svc.ListedAttention(req.Context(), actor, records)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, structuresToJSON(records, attention))
}

func (handler *Handler) handleRead(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.Read(req.Context(), actor, structureID)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleReadVersion(resp http.ResponseWriter, req *http.Request) {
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
	view, err := handler.svc.ReadVersion(req.Context(), actor, structureID, number)
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleHistory(resp http.ResponseWriter, req *http.Request) {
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
	history, err := handler.svc.History(req.Context(), actor, structureID)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, historyToJSON(history))
}
