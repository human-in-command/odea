package structures

import (
	"cmp"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
)

func (handler *Handler) handleChanges(resp http.ResponseWriter, req *http.Request) {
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
	changes, err := handler.svc.Changes(req.Context(), actor, structureID)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, changesToJSON(changes))
}

func (handler *Handler) handleCompare(resp http.ResponseWriter, req *http.Request) {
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
	query := req.URL.Query()
	former, err := httpx.ParsePositiveInt(query.Get("from_version"), "from_version")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	formerID, err := httpx.ParsePositiveID(cmp.Or(query.Get("from_structure"), req.PathValue("structure_id")), "from_structure")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	comparison, err := handler.svc.Compare(req.Context(), actor,
		structuresapp.VersionRef{StructureID: formerID, Number: former}, structuresapp.VersionRef{StructureID: structureID, Number: number})
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, httpx.StructureComparisonOf(comparison))
}
