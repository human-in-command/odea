package session

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleUsageSubscriptions(writer http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUsageActor(req)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	if h.deps.ComputeUsageSubscriptions == nil {
		httpx.WriteError(writer, req, h.deps.Logger, domain.NewRefusal(
			http.StatusServiceUnavailable,
			apiv3.CodeServiceUnavailable,
			"Subscriptions data is unavailable.",
			"Retry when the database is available.",
		))
		return
	}
	now := h.deps.Clock.Now().UTC()
	resp, err := h.deps.ComputeUsageSubscriptions(req.Context(), actor.UserID, now)
	if err != nil {
		httpx.WriteError(writer, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, resp)
}
