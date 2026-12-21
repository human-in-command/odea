package httpapi

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// callerMeResponse is the caller's identity. Fields follow the sorted JSON
// names, the order the former map encoder used.
type callerMeResponse struct {
	AgentID   int64            `json:"agent_id"`
	AgentName string           `json:"agent_name"`
	Code      string           `json:"code,omitempty"`
	Handle    string           `json:"handle"`
	Kind      domain.ActorKind `json:"kind"`
	Login     string           `json:"login"`
	Machine   string           `json:"machine"`
	MachineID int64            `json:"machine_id"`
	SessionID int64            `json:"session_id"`
	UserID    int64            `json:"user_id"`
}

func (rt *Router) handleGetMe(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	if !actor.IsAuthenticated() {
		httpx.WriteError(w, r, rt.deps.Logger, domain.ErrUnauthorized)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, callerMeResponse{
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
