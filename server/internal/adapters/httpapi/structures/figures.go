package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func (handler *Handler) handleFigures(resp http.ResponseWriter, req *http.Request) {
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
	days, err := httpx.ParseOptionalInt(req.URL.Query().Get("days"), "days")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	if days == 0 {
		days = domain.FigureDaysWeek
	}
	figures, err := handler.svc.Figures(req.Context(), actor, structureID, days)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, figuresToJSON(figures))
}
