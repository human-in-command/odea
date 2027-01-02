package structures

import (
	"context"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	structuresapp "odea/server/internal/app/structures"
	"odea/server/internal/domain"
)

func (handler *Handler) handleAccept(resp http.ResponseWriter, req *http.Request) {
	actor, requestID, err := requestPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body acceptStructureRequestBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.Accept(req.Context(), actor, requestID, body.decision())
	handler.answer(resp, req, http.StatusOK, view, err)
}

func (handler *Handler) handleRefuse(resp http.ResponseWriter, req *http.Request) {
	actor, requestID, err := requestPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body refuseStructureRequestBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	handler.settled(resp, req, handler.svc.Refuse(req.Context(), actor, requestID, body.Reason))
}

func (handler *Handler) handleClose(resp http.ResponseWriter, req *http.Request) {
	actor, requestID, err := requestPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	handler.settled(resp, req, handler.svc.Close(req.Context(), actor, requestID))
}

func (handler *Handler) settled(resp http.ResponseWriter, req *http.Request, err error) {
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	resp.WriteHeader(http.StatusNoContent)
}

func requestPath(req *http.Request) (domain.Actor, int64, error) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		return actor, 0, err
	}
	requestID, err := httpx.ParsePositiveID(req.PathValue("request_id"), "request_id")
	return actor, requestID, err
}

func (handler *Handler) LoadForYouStructureRequests(ctx context.Context, ownerUserID int64) ([]httpx.ForYouStructureRequestJSON, error) {
	cards, err := handler.svc.PendingRequests(ctx, ownerUserID)
	if err != nil {
		return []httpx.ForYouStructureRequestJSON{}, err
	}
	shown := make([]httpx.ForYouStructureRequestJSON, 0, len(cards))
	for _, card := range cards {
		shown = append(shown, requestCardToJSON(card))
	}
	return shown, nil
}

func requestCardToJSON(card structuresapp.RequestCard) httpx.ForYouStructureRequestJSON {
	out := httpx.ForYouStructureRequestJSON{
		ID: card.Request.ID, Gesture: card.Request.Gesture, StructureID: card.Request.StructureID, StructureName: card.StructureName,
		Reason: card.Request.Reason, CreatedAt: card.Request.CreatedAt.UTC(), Author: httpx.StructureAuthorOf(card.Request.Author),
		Setup: httpx.StructureCrewSetupOf(card.Request.Setup), Before: versionRefToJSON(card.Before), After: versionRefToJSON(card.After),
		Comparison: httpx.StructureComparisonOf(card.Comparison), SessionsBefore: card.SessionsBefore, SessionsAfter: card.SessionsAfter,
		ModeBefore: card.ModeBefore, ModeAfter: card.ModeAfter,
		Crews: httpx.StructureCrewsOf(card.Crews, card.DocumentTitles), HeldSeats: card.HeldSeats,
		StayingThreads: card.StayingThreads,
		OpenThreads:    httpx.StructureOpenThreadsOf(card.OpenThreads, card.Documents, card.DocumentTitles),
	}
	if card.RemovalPreview != nil {
		preview := httpx.CrewRemovalPreviewOf(*card.RemovalPreview)
		out.RemovalPreview = &preview
	}
	return out
}

func versionRefToJSON(version *structuresapp.VersionRef) *httpx.StructureVersionRefJSON {
	if version == nil {
		return nil
	}
	return &httpx.StructureVersionRefJSON{StructureID: version.StructureID, Version: version.Number}
}
