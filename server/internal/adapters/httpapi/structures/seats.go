package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type placeSessionBody struct {
	SessionID int64 `json:"session_id" api:"required"`
}

func (handler *Handler) handlePlaceSession(resp http.ResponseWriter, req *http.Request) {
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
	var body placeSessionBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Place(req.Context(), actor, crewID, domain.SeatKey(req.PathValue("seat_key")), body.SessionID)
	handler.answer(resp, req, http.StatusCreated, view, err)
}

func (handler *Handler) handleFreeSession(resp http.ResponseWriter, req *http.Request) {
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
	sessionID, err := httpx.ParsePositiveID(req.PathValue("session_id"), "session_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Free(req.Context(), actor, crewID, domain.SeatKey(req.PathValue("seat_key")), sessionID)
	handler.answer(resp, req, http.StatusOK, view, err)
}
