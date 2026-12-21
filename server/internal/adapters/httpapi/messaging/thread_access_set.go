package messaging

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type threadAccessSetResponse = apiv3.ThreadAccessSetResponse

func (h *Handler) HandleSetThreadAccess(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() || actor.Kind == domain.ActorGateway {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	if !h.requireMessagingService(w, r) {
		return
	}
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Access string `json:"access"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	acc, err := messagingapp.NormalizeThreadAccessMode(body.Access)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	th, err := h.deps.LoadThreadForAction(r.Context(), actor, threadID, false)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.SetThreadAccessParity(r.Context(), actor, th, threadID, acc)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, threadAccessSetResponse{
		Access:  res.Access,
		Changed: res.Changed,
		ID:      threadID,
	})
}
