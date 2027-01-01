package structures

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func threadLinkPath(req *http.Request) (domain.Actor, int64, domain.PlanThreadKey, error) {
	actor, err := httpx.RequireUIOperator(req)
	if err != nil {
		return domain.Actor{}, 0, "", err
	}
	crewID, err := httpx.ParsePositiveID(req.PathValue("crew_id"), "crew_id")
	return actor, crewID, domain.PlanThreadKey(req.PathValue("thread_key")), err
}

func (handler *Handler) handleReadThreadLink(resp http.ResponseWriter, req *http.Request) {
	actor, crewID, key, err := threadLinkPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	threadID, err := httpx.ParsePositiveID(req.URL.Query().Get("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	card, err := handler.svc.ReadThreadLinkCard(req.Context(), actor, crewID, key, threadID)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, threadLinkToJSON(card))
}

func (handler *Handler) handleLinkThread(resp http.ResponseWriter, req *http.Request) {
	actor, crewID, key, err := threadLinkPath(req)
	if err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	var body linkThreadBody
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, handler.logger, err)
		return
	}
	view, err := handler.svc.LinkThread(req.Context(), actor, crewID, key, domain.ThreadLinkApproval{
		ThreadID: body.ThreadID, StructureID: body.StructureID, Version: body.Version, Readers: body.Readers, Participants: body.Participants,
		LostInvitations: body.LostInvitations,
	})
	handler.answer(resp, req, http.StatusCreated, view, err)
}
