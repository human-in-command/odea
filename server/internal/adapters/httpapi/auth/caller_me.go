package auth

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *handler) handleGetMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, h.deps.Logger, domain.ErrUnauthorized)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, apiv3.CallerMeResponse{
		AgentID:   actor.AgentID,
		AgentName: actor.AgentName,
		Code:      actor.SessionCode,
		Handle:    actor.Handle(),
		Kind:      actor.Kind,
		Login:     actor.UserLogin,
		Machine:   actor.MachineName,
		MachineID: actor.MachineID,
		SessionID: actor.SessionID,
		UserID:    actor.UserID,
	})
}
