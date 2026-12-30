package orchestration

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleRequestSessionTermination(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	sessionID, err := h.ResolveSessionPathID(request.Context(), actor, request.PathValue("session_id"))
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	var body terminationRequestBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	req, created, err := h.deps.Orchestration.RequestSessionTermination(request.Context(), actor, sessionID, body.Reason)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(writer, status, apiv3.SessionTerminationRequestRecorded{
		Request: terminationRequestToJSON(req),
		Created: created,
	})
}

func (h *Handler) handleListSessionTerminationRequests(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	requests, err := h.deps.Orchestration.ListSessionTerminationRequests(request.Context(), actor)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	out := apiv3.SessionTerminationRequestList{Requests: make([]apiv3.SessionTerminationRequest, 0, len(requests))}
	for _, req := range requests {
		out.Requests = append(out.Requests, terminationRequestToJSON(req))
	}
	httpx.WriteJSON(writer, http.StatusOK, out)
}

func (h *Handler) handleApproveSessionTermination(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	requestID, err := httpx.ParsePositiveID(request.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	req, action, err := h.deps.Orchestration.ApproveSessionTermination(request.Context(), actor, requestID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusAccepted, apiv3.SessionTerminationRequestApproval{
		Request:  terminationRequestToJSON(req),
		ActionID: action.ID,
	})
}

func (h *Handler) handleRefuseSessionTermination(writer http.ResponseWriter, request *http.Request) {
	actor, _ := httpx.ActorFromContext(request.Context())
	requestID, err := httpx.ParsePositiveID(request.PathValue("request_id"), "request_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	req, err := h.deps.Orchestration.RefuseSessionTermination(request.Context(), actor, requestID)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, apiv3.SessionTerminationRequestRefusal{Request: terminationRequestToJSON(req)})
}

func terminationRequestToJSON(req domain.SessionTerminationRequest) apiv3.SessionTerminationRequest {
	return apiv3.SessionTerminationRequest{
		ID:                 req.ID,
		TargetSessionID:    req.TargetSessionID,
		RequesterSessionID: req.RequesterSessionID,
		Reason:             req.Reason,
		State:              req.State,
		CreatedAt:          req.CreatedAt,
		ClosedAt:           req.ClosedAt,
	}
}
